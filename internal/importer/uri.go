// Package importer converte URIs otpauth:// e otpauth-migration:// (exportação
// em lote do Google Authenticator) em entradas OTP.
package importer

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/mrdethos/WinAuthenticator/internal/otp"
)

// UnnamedLabel é usado quando a conta não tem emissor nem nome.
var UnnamedLabel = "Sem nome"

// ParseAll aceita uma URI individual ou um lote de migração.
func ParseAll(uri string) []otp.Entry {
	text := strings.TrimSpace(uri)
	if strings.HasPrefix(strings.ToLower(text), "otpauth-migration://") {
		return parseMigration(text)
	}
	if e, ok := Parse(text); ok {
		return []otp.Entry{e}
	}
	return nil
}

// Parse interpreta uma URI otpauth://totp|hotp|steam/...
func Parse(uri string) (otp.Entry, bool) {
	u, err := url.Parse(strings.TrimSpace(uri))
	if err != nil || strings.ToLower(u.Scheme) != "otpauth" {
		return otp.Entry{}, false
	}

	var typ otp.Type
	switch strings.ToLower(u.Host) {
	case "totp":
		typ = otp.TOTP
	case "hotp":
		typ = otp.HOTP
	case "steam":
		typ = otp.Steam
	default:
		return otp.Entry{}, false
	}

	params := map[string]string{}
	for k, v := range u.Query() {
		if len(v) > 0 {
			params[strings.ToLower(k)] = v[0]
		}
	}

	secret, ok := params["secret"]
	if !ok {
		return otp.Entry{}, false
	}
	if _, err := otp.Base32Decode(secret); err != nil {
		return otp.Entry{}, false
	}

	issuer, account := splitLabel(strings.TrimLeft(u.Path, "/"))
	if p := params["issuer"]; p != "" {
		issuer = p
	}
	issuer = fallbackIssuer(issuer, account)

	alg := otp.SHA1
	switch strings.ToUpper(params["algorithm"]) {
	case "SHA256":
		alg = otp.SHA256
	case "SHA512":
		alg = otp.SHA512
	}

	digits := atoiDefault(params["digits"], 6)
	period := atoiDefault(params["period"], 30)
	counter, err := strconv.ParseUint(params["counter"], 10, 64)
	if err != nil {
		counter = 0
	}
	if typ == otp.Steam {
		digits = 5
	} else if digits < 6 || digits > 10 {
		return otp.Entry{}, false
	}
	if period <= 0 {
		return otp.Entry{}, false
	}

	return otp.Entry{
		ID: NewID(), Issuer: issuer, Account: account, Secret: secret,
		Type: typ, Algorithm: alg, Digits: digits, Period: period, Counter: counter,
	}, true
}

func parseMigration(uri string) []otp.Entry {
	u, err := url.Parse(uri)
	if err != nil {
		return nil
	}
	// Parse manual da query: url.Query() troca '+' por espaço.
	var data string
	for _, part := range strings.Split(u.RawQuery, "&") {
		if k, v, ok := strings.Cut(part, "="); ok && k == "data" {
			if d, err := url.PathUnescape(v); err == nil {
				data = d
			}
		}
	}
	if data == "" {
		return nil
	}
	data = strings.NewReplacer(" ", "+", "-", "+", "_", "/").Replace(data)
	data = strings.TrimRight(data, "=")
	raw, err := base64.RawStdEncoding.DecodeString(data)
	if err != nil {
		return nil
	}

	var result []otp.Entry
	r := protoReader{b: raw}
	for !r.atEnd() {
		tag, ok := r.varint()
		if !ok {
			break
		}
		field, wire := tag>>3, tag&7
		if field == 1 && wire == 2 {
			payload, ok := r.bytes()
			if !ok {
				break
			}
			if e, ok := parseOtpParameters(payload); ok {
				result = append(result, e)
			}
		} else if !r.skip(wire) {
			break
		}
	}
	return result
}

func parseOtpParameters(b []byte) (otp.Entry, bool) {
	r := protoReader{b: b}
	var secret []byte
	var name, issuer string
	algCode, digitsCode, typeCode, counter := uint64(1), uint64(1), uint64(2), uint64(0)

	for !r.atEnd() {
		tag, ok := r.varint()
		if !ok {
			return otp.Entry{}, false
		}
		field, wire := tag>>3, tag&7
		switch {
		case wire == 2 && field >= 1 && field <= 3:
			v, ok := r.bytes()
			if !ok {
				return otp.Entry{}, false
			}
			switch field {
			case 1:
				secret = v
			case 2:
				name = string(v)
			case 3:
				issuer = string(v)
			}
		case wire == 0 && field >= 4 && field <= 7:
			v, ok := r.varint()
			if !ok {
				return otp.Entry{}, false
			}
			switch field {
			case 4:
				algCode = v
			case 5:
				digitsCode = v
			case 6:
				typeCode = v
			case 7:
				counter = v
			}
		default:
			if !r.skip(wire) {
				return otp.Entry{}, false
			}
		}
	}
	if len(secret) == 0 {
		return otp.Entry{}, false
	}

	var alg otp.Algorithm
	switch algCode {
	case 0, 1:
		alg = otp.SHA1
	case 2:
		alg = otp.SHA256
	case 3:
		alg = otp.SHA512
	default:
		return otp.Entry{}, false
	}
	typ := otp.TOTP
	if typeCode == 1 {
		typ = otp.HOTP
	}
	digits := 6
	if digitsCode == 2 {
		digits = 8
	}

	prefix, account := splitLabel(name)
	if issuer == "" {
		issuer = prefix
	}
	issuer = fallbackIssuer(issuer, account)

	return otp.Entry{
		ID: NewID(), Issuer: issuer, Account: account, Secret: otp.Base32Encode(secret),
		Type: typ, Algorithm: alg, Digits: digits, Period: 30, Counter: counter,
	}, true
}

// splitLabel separa "Emissor:conta" (com ou sem escape) em emissor e conta.
func splitLabel(label string) (issuer, account string) {
	if l, err := url.PathUnescape(label); err == nil {
		label = l
	}
	if before, after, ok := strings.Cut(label, ":"); ok {
		return strings.TrimSpace(before), strings.TrimSpace(after)
	}
	return "", label
}

func fallbackIssuer(issuer, account string) string {
	if issuer != "" {
		return issuer
	}
	if account != "" {
		return account
	}
	return UnnamedLabel
}

func atoiDefault(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}

// NewID gera um UUID v4.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0F) | 0x40
	b[8] = (b[8] & 0x3F) | 0x80
	return fmt.Sprintf("%X-%X-%X-%X-%X", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
