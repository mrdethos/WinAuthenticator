package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdethos/WinAuthenticator/internal/otp"
)

func init() {
	// Parâmetros leves só nos testes, para rodarem rápido.
	defaultParams = kdfParams{Time: 1, Memory: 8 * 1024, Threads: 1}
}

var sample = Vault{
	Active:  []otp.Entry{{ID: "1", Issuer: "GitHub", Secret: "JBSWY3DPEHPK3PXP", Type: otp.TOTP, Algorithm: otp.SHA1, Digits: 6, Period: 30}},
	Removed: []otp.Entry{{ID: "2", Issuer: "Antigo", Secret: "JBSWY3DPEHPK3PXP", Type: otp.HOTP, Algorithm: otp.SHA1, Digits: 6, Period: 30, Counter: 3}},
}

func newStore(t *testing.T) *Store {
	return &Store{Path: filepath.Join(t.TempDir(), "sub", "vault.dat")}
}

func equal(a, b Vault) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

func TestCreateOpenRoundTrip(t *testing.T) {
	s := newStore(t)
	if st, _ := s.State(); st != NeedsSetup {
		t.Fatalf("cofre novo deveria pedir configuração, veio %v", st)
	}
	sess, _, err := s.Create([]byte("senha forte 123"))
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Save(sample); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.State(); st != Locked {
		t.Fatalf("depois de criar deveria estar trancado, veio %v", st)
	}

	_, got, err := s.Open([]byte("senha forte 123"))
	if err != nil || !equal(got, sample) {
		t.Fatalf("got %+v (%v)", got, err)
	}
}

func TestWrongPassword(t *testing.T) {
	s := newStore(t)
	sess, _, _ := s.Create([]byte("senha forte 123"))
	_ = sess.Save(sample)
	if _, _, err := s.Open([]byte("senha errada 123")); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("esperava ErrWrongPassword, veio %v", err)
	}
}

func TestNoPlaintextInsideDPAPILayer(t *testing.T) {
	s := newStore(t)
	sess, _, _ := s.Create([]byte("senha forte 123"))
	_ = sess.Save(sample)

	// Mesmo removendo a DPAPI (o que um programa na sua conta conseguiria),
	// não pode aparecer nada legível.
	inner, err := s.readInner()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"JBSWY3DPEHPK3PXP", "GitHub", "Antigo", "secret"} {
		if bytes.Contains(inner, []byte(s)) {
			t.Fatalf("%q aparece sem a senha", s)
		}
	}
}

func TestTamperedFileRejected(t *testing.T) {
	s := newStore(t)
	sess, _, _ := s.Create([]byte("senha forte 123"))
	_ = sess.Save(sample)

	inner, _ := s.readInner()
	inner[len(inner)-1] ^= 0xFF // altera um byte do texto cifrado
	_ = s.writeInner(inner)
	if _, _, err := s.Open([]byte("senha forte 123")); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("arquivo adulterado deveria falhar, veio %v", err)
	}

	raw, _ := os.ReadFile(s.Path)
	raw[len(raw)-1] ^= 0xFF // altera a camada DPAPI
	_ = os.WriteFile(s.Path, raw, 0o600)
	if _, _, err := s.Open([]byte("senha forte 123")); err == nil {
		t.Fatal("DPAPI adulterada deveria falhar")
	}
}

func TestMigrateLegacyVault(t *testing.T) {
	s := newStore(t)
	legacy, _ := json.Marshal(sample)
	if err := s.writeInner(legacy); err != nil { // formato antigo: JSON só com DPAPI
		t.Fatal(err)
	}
	if st, _ := s.State(); st != NeedsMigrate {
		t.Fatalf("deveria detectar cofre antigo, veio %v", st)
	}
	_, got, err := s.Create([]byte("senha forte 123"))
	if err != nil || !equal(got, sample) {
		t.Fatalf("migração perdeu dados: %+v (%v)", got, err)
	}
	if _, got, err := s.Open([]byte("senha forte 123")); err != nil || !equal(got, sample) {
		t.Fatalf("depois da migração: %+v (%v)", got, err)
	}
}

func TestCreateRefusesExistingAndWeak(t *testing.T) {
	s := newStore(t)
	if _, _, err := s.Create([]byte("curta")); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("senha curta deveria ser recusada, veio %v", err)
	}
	_, _, _ = s.Create([]byte("senha forte 123"))
	if _, _, err := s.Create([]byte("outra senha 456")); !errors.Is(err, ErrVaultExists) {
		t.Fatalf("não pode sobrescrever cofre com senha, veio %v", err)
	}
}

func TestChangePassword(t *testing.T) {
	s := newStore(t)
	sess, _, _ := s.Create([]byte("senha forte 123"))
	_ = sess.Save(sample)
	if err := sess.ChangePassword(sample, []byte("nova senha 456")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Open([]byte("senha forte 123")); err == nil {
		t.Fatal("senha antiga não deveria abrir mais")
	}
	if _, got, err := s.Open([]byte("nova senha 456")); err != nil || !equal(got, sample) {
		t.Fatalf("got %+v (%v)", got, err)
	}
	// A sessão continua válida para salvar com a senha nova.
	if err := sess.Save(Vault{}); err != nil {
		t.Fatal(err)
	}
	if _, got, _ := s.Open([]byte("nova senha 456")); len(got.Active) != 0 {
		t.Fatal("save depois da troca não usou a senha nova")
	}
}

func TestResetKeepsBackup(t *testing.T) {
	s := newStore(t)
	sess, _, _ := s.Create([]byte("senha esquecida 1"))
	_ = sess.Save(sample)

	now := time.Date(2026, 11, 28, 14, 30, 5, 0, time.Local)
	backup, err := s.Reset(now)
	if err != nil || filepath.Base(backup) != "vault-2026-11-28-143005.bak" {
		t.Fatalf("backup %q, erro %v", backup, err)
	}
	if st, _ := s.State(); st != NeedsSetup {
		t.Fatal("depois do reset deveria pedir uma senha nova")
	}
	// O backup continua abrindo com a senha antiga.
	if _, got, err := (&Store{Path: backup}).Open([]byte("senha esquecida 1")); err != nil || !equal(got, sample) {
		t.Fatalf("backup não abre: %v", err)
	}
	// Um segundo reset no mesmo segundo não sobrescreve o primeiro backup.
	sess2, _, _ := s.Create([]byte("outra senha 22"))
	_ = sess2.Save(Vault{})
	backup2, err := s.Reset(now)
	if err != nil || backup2 == backup || filepath.Base(backup2) != "vault-2026-11-28-143005-2.bak" {
		t.Fatalf("segundo backup %q, erro %v", backup2, err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatal("o primeiro backup sumiu")
	}
	// Sem cofre, não faz nada.
	if b, err := s.Reset(now); b != "" || err != nil {
		t.Fatalf("sem cofre: %q %v", b, err)
	}
}
