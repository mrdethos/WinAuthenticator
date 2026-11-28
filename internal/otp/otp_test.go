package otp

import (
	"testing"
	"time"
)

// Vetores de teste do Apêndice B da RFC 6238.
func TestTOTPRFC6238(t *testing.T) {
	seeds := map[Algorithm]string{
		SHA1:   Base32Encode([]byte("12345678901234567890")),
		SHA256: Base32Encode([]byte("12345678901234567890123456789012")),
		SHA512: Base32Encode([]byte("1234567890123456789012345678901234567890123456789012345678901234")),
	}
	cases := []struct {
		unix int64
		alg  Algorithm
		want string
	}{
		{59, SHA1, "94287082"}, {59, SHA256, "46119246"}, {59, SHA512, "90693936"},
		{1111111109, SHA1, "07081804"}, {1111111109, SHA256, "68084774"}, {1111111109, SHA512, "25091201"},
		{1234567890, SHA1, "89005924"}, {1234567890, SHA256, "91819424"}, {1234567890, SHA512, "93441116"},
		{20000000000, SHA1, "65353130"}, {20000000000, SHA256, "77737706"}, {20000000000, SHA512, "47863826"},
	}
	for _, c := range cases {
		e := Entry{Secret: seeds[c.alg], Type: TOTP, Algorithm: c.alg, Digits: 8, Period: 30}
		got, err := Generate(e, time.Unix(c.unix, 0))
		if err != nil || got != c.want {
			t.Errorf("%s @%d: got %q (%v), want %q", c.alg, c.unix, got, err, c.want)
		}
	}
}

// Vetores de teste do Apêndice D da RFC 4226.
func TestHOTPRFC4226(t *testing.T) {
	want := []string{"755224", "287082", "359152", "969429", "338314", "254676", "287922", "162583", "399871", "520489"}
	secret := Base32Encode([]byte("12345678901234567890"))
	for i, w := range want {
		e := Entry{Secret: secret, Type: HOTP, Algorithm: SHA1, Digits: 6, Period: 30, Counter: uint64(i)}
		got, err := Generate(e, time.Now())
		if err != nil || got != w {
			t.Errorf("counter %d: got %q (%v), want %q", i, got, err, w)
		}
	}
}

func TestHexSecretMatchesBase32(t *testing.T) {
	raw := []byte("12345678901234567890")
	b32 := Entry{Secret: Base32Encode(raw), Type: TOTP, Algorithm: SHA1, Digits: 6, Period: 30}
	hex := Entry{Secret: "3132333435363738393031323334353637383930", Type: Hex, Algorithm: SHA1, Digits: 6, Period: 30}
	now := time.Unix(1234567890, 0)
	a, _ := Generate(b32, now)
	b, _ := Generate(hex, now)
	if a != b {
		t.Fatalf("base32 %q != hex %q", a, b)
	}
}

func TestSteamFormat(t *testing.T) {
	e := Entry{Secret: Base32Encode([]byte("12345678901234567890")), Type: Steam, Algorithm: SHA1, Digits: 5, Period: 30}
	got, err := Generate(e, time.Unix(1234567890, 0))
	if err != nil || len(got) != 5 {
		t.Fatalf("got %q (%v)", got, err)
	}
	for _, ch := range got {
		if !containsRune(steamAlphabet, ch) {
			t.Fatalf("caractere fora do alfabeto Steam: %q", ch)
		}
	}
}

func TestBase32RoundTrip(t *testing.T) {
	for _, s := range []string{"", "f", "fo", "foo", "foob", "fooba", "foobar"} {
		dec, err := Base32Decode(Base32Encode([]byte(s)))
		if err != nil || string(dec) != s {
			t.Errorf("%q: got %q (%v)", s, dec, err)
		}
	}
	if dec, _ := Base32Decode("mzxw 6ytb-oi=="); string(dec) != "foobar" {
		t.Errorf("deveria ignorar espaços, hífens, padding e caixa: %q", dec)
	}
}

func TestSecondsRemaining(t *testing.T) {
	e := Entry{Type: TOTP, Period: 30}
	if s, ok := SecondsRemaining(e, time.Unix(65, 0)); !ok || s != 25 {
		t.Errorf("got %d %v", s, ok)
	}
	if _, ok := SecondsRemaining(Entry{Type: HOTP, Period: 30}, time.Now()); ok {
		t.Error("HOTP não tem contagem regressiva")
	}
}

func containsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}
	return false
}
