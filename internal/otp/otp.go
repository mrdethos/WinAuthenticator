// Package otp implementa a geração de códigos TOTP/HOTP (RFC 4226 / RFC 6238),
// Steam Guard e Battle.net.
package otp

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"hash"
	"strconv"
	"strings"
	"time"
)

// Type define o tipo do token e o formato da chave secreta.
type Type string

const (
	TOTP   Type = "totp"   // tempo, secret base32
	HOTP   Type = "hotp"   // contador, secret base32
	Hex    Type = "hex"    // tempo, secret hexadecimal
	HHex   Type = "hhex"   // contador, secret hexadecimal
	Steam  Type = "steam"  // Steam Guard (tempo, base32, 5 caracteres)
	Battle Type = "battle" // Battle.net (tempo, hexadecimal, 8 dígitos)
)

// Algorithm é a função hash usada no HMAC.
type Algorithm string

const (
	SHA1   Algorithm = "sha1"
	SHA256 Algorithm = "sha256"
	SHA512 Algorithm = "sha512"
)

// Entry é uma conta 2FA cadastrada.
type Entry struct {
	ID        string    `json:"id"`
	Issuer    string    `json:"issuer"`
	Account   string    `json:"account"`
	Secret    string    `json:"secret"`
	Type      Type      `json:"type"`
	Algorithm Algorithm `json:"algorithm"`
	Digits    int       `json:"digits"`
	Period    int       `json:"period"`
	Counter   uint64    `json:"counter"`
}

const steamAlphabet = "23456789BCDFGHJKMNPQRTVWXY"
const base32Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

var ErrInvalidEntry = errors.New("otp: entrada inválida")

// Base32Decode decodifica base32 ignorando espaços, hífens, padding e caixa.
func Base32Decode(input string) ([]byte, error) {
	var out []byte
	bits, value := 0, 0
	for _, ch := range strings.ToUpper(input) {
		if ch == ' ' || ch == '-' || ch == '=' {
			continue
		}
		idx := strings.IndexRune(base32Alphabet, ch)
		if idx < 0 {
			return nil, errors.New("otp: caractere base32 inválido")
		}
		value = (value << 5) | idx
		bits += 5
		if bits >= 8 {
			out = append(out, byte(value>>(bits-8)))
			bits -= 8
		}
	}
	return out, nil
}

// Base32Encode codifica sem padding.
func Base32Encode(data []byte) string {
	var sb strings.Builder
	buffer, bits := 0, 0
	for _, b := range data {
		buffer = (buffer << 8) | int(b)
		bits += 8
		for bits >= 5 {
			sb.WriteByte(base32Alphabet[(buffer>>(bits-5))&31])
			bits -= 5
		}
		buffer &= (1 << bits) - 1
	}
	if bits > 0 {
		sb.WriteByte(base32Alphabet[(buffer<<(5-bits))&31])
	}
	return sb.String()
}

// HexDecode decodifica hexadecimal ignorando espaços e hífens.
func HexDecode(input string) ([]byte, error) {
	clean := strings.NewReplacer(" ", "", "-", "").Replace(input)
	if len(clean)%2 != 0 {
		return nil, errors.New("otp: hex com tamanho ímpar")
	}
	out := make([]byte, 0, len(clean)/2)
	for i := 0; i < len(clean); i += 2 {
		v, err := strconv.ParseUint(clean[i:i+2], 16, 8)
		if err != nil {
			return nil, err
		}
		out = append(out, byte(v))
	}
	return out, nil
}

func hasher(a Algorithm) func() hash.Hash {
	switch a {
	case SHA256:
		return sha256.New
	case SHA512:
		return sha512.New
	default:
		return sha1.New
	}
}

// truncate aplica o Dynamic Truncation da RFC 4226.
func truncate(h []byte) uint32 {
	offset := h[len(h)-1] & 0x0F
	return binary.BigEndian.Uint32(h[offset:offset+4]) & 0x7FFFFFFF
}

func (e Entry) key() ([]byte, error) {
	switch e.Type {
	case Hex, HHex, Battle:
		return HexDecode(e.Secret)
	default:
		return Base32Decode(e.Secret)
	}
}

// IsCounterBased indica se o token é HOTP (não muda com o tempo).
func (e Entry) IsCounterBased() bool {
	return e.Type == HOTP || e.Type == HHex
}

// Generate calcula o código da entrada no instante t.
func Generate(e Entry, t time.Time) (string, error) {
	if e.Digits < 1 || e.Digits > 10 || e.Period <= 0 {
		return "", ErrInvalidEntry
	}
	key, err := e.key()
	if err != nil || len(key) == 0 {
		return "", ErrInvalidEntry
	}

	counter := e.Counter
	if !e.IsCounterBased() {
		counter = uint64(t.Unix()) / uint64(e.Period)
	}

	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(hasher(e.Algorithm), key)
	mac.Write(msg[:])
	number := truncate(mac.Sum(nil))

	switch e.Type {
	case Steam:
		code := make([]byte, 5)
		n := uint32(len(steamAlphabet))
		for i := range code {
			code[i] = steamAlphabet[number%n]
			number /= n
		}
		return string(code), nil
	case Battle:
		return pad(uint64(number)%100_000_000, 8), nil
	default:
		mod := uint64(1)
		for i := 0; i < e.Digits; i++ {
			mod *= 10
		}
		return pad(uint64(number)%mod, e.Digits), nil
	}
}

func pad(v uint64, length int) string {
	s := strconv.FormatUint(v, 10)
	if len(s) < length {
		s = strings.Repeat("0", length-len(s)) + s
	}
	return s
}

// SecondsRemaining retorna quanto falta para o código mudar; ok=false para HOTP.
func SecondsRemaining(e Entry, t time.Time) (int, bool) {
	if e.Period <= 0 || e.IsCounterBased() {
		return 0, false
	}
	return e.Period - int(t.Unix()%int64(e.Period)), true
}
