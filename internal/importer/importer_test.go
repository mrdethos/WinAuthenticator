package importer

import (
	"encoding/base64"
	"net/url"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"github.com/mrdethos/WinAuthenticator/internal/otp"
)

func TestParseTOTP(t *testing.T) {
	e, ok := Parse("otpauth://totp/ACME%20Co:john@example.com?secret=JBSWY3DPEHPK3PXP&issuer=ACME%20Co&algorithm=SHA256&digits=8&period=60")
	if !ok {
		t.Fatal("deveria aceitar")
	}
	if e.Issuer != "ACME Co" || e.Account != "john@example.com" || e.Algorithm != otp.SHA256 ||
		e.Digits != 8 || e.Period != 60 || e.Type != otp.TOTP {
		t.Fatalf("parse errado: %+v", e)
	}
}

func TestParseDefaultsAndFallback(t *testing.T) {
	e, ok := Parse("otpauth://hotp/conta?secret=JBSWY3DPEHPK3PXP&counter=7")
	if !ok || e.Type != otp.HOTP || e.Counter != 7 || e.Digits != 6 || e.Algorithm != otp.SHA1 {
		t.Fatalf("got %+v ok=%v", e, ok)
	}
	if e.Issuer != "conta" {
		t.Errorf("sem emissor deveria usar a conta: %q", e.Issuer)
	}
}

func TestParseRejects(t *testing.T) {
	for _, s := range []string{
		"https://example.com",
		"otpauth://totp/x",                          // sem secret
		"otpauth://totp/x?secret=1111",              // base32 inválido
		"otpauth://totp/x?secret=JBSWY3DP&digits=4", // digits fora do intervalo
		"otpauth://foo/x?secret=JBSWY3DP",
	} {
		if _, ok := Parse(s); ok {
			t.Errorf("deveria rejeitar %q", s)
		}
	}
}

// Monta um payload de migração do Google Authenticator à mão.
func buildMigration(params ...[]byte) string {
	var payload []byte
	for _, p := range params {
		payload = append(payload, 0x0A, byte(len(p)))
		payload = append(payload, p...)
	}
	payload = append(payload, 0x10, 0x01) // version = 1 (campo ignorado)
	return "otpauth-migration://offline?data=" + url.QueryEscape(base64.StdEncoding.EncodeToString(payload))
}

func otpParams(secret []byte, name, issuer string, alg, digits, typ byte) []byte {
	b := []byte{0x0A, byte(len(secret))}
	b = append(b, secret...)
	b = append(b, 0x12, byte(len(name)))
	b = append(b, name...)
	if issuer != "" {
		b = append(b, 0x1A, byte(len(issuer)))
		b = append(b, issuer...)
	}
	return append(b, 0x20, alg, 0x28, digits, 0x30, typ)
}

func TestParseMigration(t *testing.T) {
	secret := []byte("12345678901234567890")
	uri := buildMigration(
		otpParams(secret, "GitHub:user", "", 1, 1, 2),
		otpParams(secret, "conta", "Empresa", 2, 2, 1),
	)
	got := ParseAll(uri)
	if len(got) != 2 {
		t.Fatalf("esperava 2 contas, veio %d", len(got))
	}
	if got[0].Issuer != "GitHub" || got[0].Account != "user" || got[0].Type != otp.TOTP ||
		got[0].Secret != otp.Base32Encode(secret) {
		t.Errorf("conta 1 errada: %+v", got[0])
	}
	if got[1].Issuer != "Empresa" || got[1].Algorithm != otp.SHA256 || got[1].Digits != 8 || got[1].Type != otp.HOTP {
		t.Errorf("conta 2 errada: %+v", got[1])
	}
}

func TestDecodeImageRoundTrip(t *testing.T) {
	const uri = "otpauth://totp/Teste:eu?secret=JBSWY3DPEHPK3PXP&issuer=Teste"
	matrix, err := qrcode.NewQRCodeWriter().Encode(uri, gozxing.BarcodeFormat_QR_CODE, 300, 300, nil)
	if err != nil {
		t.Fatal(err)
	}
	texts, err := DecodeImage(matrix)
	if err != nil || len(texts) != 1 || texts[0] != uri {
		t.Fatalf("got %v (%v)", texts, err)
	}
}
