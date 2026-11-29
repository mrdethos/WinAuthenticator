package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdethos/WinAuthenticator/internal/otp"
	"github.com/mrdethos/WinAuthenticator/internal/store"
)

var pw = []byte("senha forte 123")

func entry(name string) otp.Entry {
	secret := otp.Base32Encode([]byte("segredo de " + name)) // cada conta com a sua chave
	return otp.Entry{ID: name, Issuer: name, Secret: secret, Type: otp.TOTP, Algorithm: otp.SHA1, Digits: 6, Period: 30}
}

func TestAddSkipsDuplicates(t *testing.T) {
	a, _ := newApp(t)
	_ = a.Create(pw, pw)

	if n, err := a.Add([]otp.Entry{entry("A"), entry("B")}); n != 2 || err != nil {
		t.Fatalf("got %d %v", n, err)
	}
	// Mesma chave escrita de outro jeito (minúsculas, espaços) conta como repetida.
	dup := entry("A")
	dup.Issuer = "Outro nome"
	dup.Secret = strings.ToLower(dup.Secret[:4]) + " " + dup.Secret[4:]
	if n, err := a.Add([]otp.Entry{dup, entry("C")}); n != 1 || err != nil {
		t.Fatalf("deveria adicionar só a C: %d %v", n, err)
	}
	if names(a.Active()) != "ABC" {
		t.Fatalf("got %s", names(a.Active()))
	}
	// Contas em Removidos também contam (para não duplicar ao restaurar).
	_ = a.Archive(1)
	if _, err := a.Add([]otp.Entry{entry("B")}); !errors.Is(err, ErrAlreadyRegistered) {
		t.Fatalf("B está em Removidos, deveria recusar: %v", err)
	}
}

func TestCopyableCode(t *testing.T) {
	a, clock := newApp(t)
	_ = a.Create(pw, pw)
	_, _ = a.Add([]otp.Entry{entry("A")})
	code, err := a.CopyableCode(0)
	want, _ := otp.Generate(entry("A"), *clock)
	if err != nil || code != want || len(code) != 6 {
		t.Fatalf("got %q (%v), want %q", code, err, want)
	}
	if _, err := a.CopyableCode(5); !errors.Is(err, ErrIndex) {
		t.Fatal("índice inválido deveria falhar")
	}
}

// newApp cria um app com cofre temporário e relógio controlado.
func newApp(t *testing.T) (*App, *time.Time) {
	t.Helper()
	store.UseFastKDFForTests()
	a, err := New(&store.Store{Path: filepath.Join(t.TempDir(), "vault.dat")})
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Unix(1_700_000_000, 0)
	a.now = func() time.Time { return clock }
	return a, &clock
}

func TestFirstUseFlow(t *testing.T) {
	a, _ := newApp(t)
	if a.State() != NeedsSetup {
		t.Fatalf("primeiro uso deveria pedir senha nova, veio %v", a.State())
	}
	if err := a.Create(pw, []byte("outra coisa 1")); !errors.Is(err, ErrMismatch) {
		t.Fatalf("confirmação diferente deveria falhar: %v", err)
	}
	if err := a.Create([]byte("curta"), []byte("curta")); !errors.Is(err, store.ErrWeakPassword) {
		t.Fatalf("senha curta deveria falhar: %v", err)
	}
	if err := a.Create(pw, pw); err != nil || a.State() != Unlocked {
		t.Fatalf("criar: %v, estado %v", err, a.State())
	}
	if _, err := a.Add([]otp.Entry{entry("GitHub")}); err != nil {
		t.Fatal(err)
	}

	a.Lock()
	if a.State() != Locked || len(a.Active()) != 0 {
		t.Fatal("bloquear deveria esconder as contas")
	}
	if _, err := a.Add([]otp.Entry{entry("X")}); !errors.Is(err, ErrNotOpen) {
		t.Fatal("não pode alterar o cofre bloqueado")
	}
	if err := a.Unlock([]byte("senha errada 1")); !errors.Is(err, store.ErrWrongPassword) || a.State() != Locked {
		t.Fatalf("senha errada: %v, estado %v", err, a.State())
	}
	if err := a.Unlock(pw); err != nil || len(a.Active()) != 1 || a.Active()[0].Issuer != "GitHub" {
		t.Fatalf("destravar: %v, %+v", err, a.Active())
	}
}

func TestReopenFromDisk(t *testing.T) {
	a, _ := newApp(t)
	_ = a.Create(pw, pw)
	_, _ = a.Add([]otp.Entry{entry("A"), entry("B")})

	b, err := New(a.store) // como se o app tivesse sido reiniciado
	if err != nil || b.State() != Locked {
		t.Fatalf("app reaberto deveria pedir a senha: %v %v", b.State(), err)
	}
	if err := b.Unlock(pw); err != nil || len(b.Active()) != 2 {
		t.Fatalf("%v %+v", err, b.Active())
	}
}

func TestAutoLock(t *testing.T) {
	a, clock := newApp(t)
	_ = a.Create(pw, pw)

	*clock = clock.Add(4 * time.Minute)
	if a.CheckAutoLock() {
		t.Fatal("travou antes dos 5 minutos")
	}
	a.Touch() // usou o app aos 4 min: conta de novo a partir daqui
	*clock = clock.Add(4 * time.Minute)
	if a.CheckAutoLock() {
		t.Fatal("o uso deveria adiar o bloqueio")
	}
	*clock = clock.Add(time.Minute)
	if !a.CheckAutoLock() || a.State() != Locked {
		t.Fatal("deveria travar 5 minutos depois do último uso")
	}
}

func TestArchiveRestoreDelete(t *testing.T) {
	a, _ := newApp(t)
	_ = a.Create(pw, pw)
	_, _ = a.Add([]otp.Entry{entry("A"), entry("B"), entry("C")})

	if err := a.Archive(1); err != nil {
		t.Fatal(err)
	}
	if names(a.Active()) != "AC" || names(a.Removed()) != "B" {
		t.Fatalf("arquivar: %s / %s", names(a.Active()), names(a.Removed()))
	}
	if err := a.Restore(0); err != nil || names(a.Active()) != "ACB" || len(a.Removed()) != 0 {
		t.Fatalf("restaurar: %v %s", err, names(a.Active()))
	}
	_ = a.Archive(0)
	if err := a.DeleteRemoved(0); err != nil || len(a.Removed()) != 0 {
		t.Fatalf("excluir: %v", err)
	}
	if err := a.Archive(9); !errors.Is(err, ErrIndex) {
		t.Fatal("índice inválido deveria falhar")
	}

	// Tudo foi salvo: reabrindo do disco, o estado é o mesmo.
	a.Lock()
	_ = a.Unlock(pw)
	if names(a.Active()) != "CB" {
		t.Fatalf("depois de reabrir: %s", names(a.Active()))
	}
}

func TestChangePassword(t *testing.T) {
	a, _ := newApp(t)
	_ = a.Create(pw, pw)
	novo := []byte("nova senha 456")
	if err := a.ChangePassword(novo, []byte("diferente 456")); !errors.Is(err, ErrMismatch) {
		t.Fatal("confirmação diferente deveria falhar")
	}
	if err := a.ChangePassword(novo, novo); err != nil {
		t.Fatal(err)
	}
	a.Lock()
	if a.Unlock(pw) == nil {
		t.Fatal("senha antiga não deveria abrir")
	}
	if err := a.Unlock(novo); err != nil {
		t.Fatal(err)
	}
}

func names(es []otp.Entry) string {
	s := ""
	for _, e := range es {
		s += e.Issuer
	}
	return s
}

func TestResetVault(t *testing.T) {
	a, _ := newApp(t)
	_ = a.Create(pw, pw)
	_, _ = a.Add([]otp.Entry{entry("A")})
	if _, err := a.ResetVault(); !errors.Is(err, ErrResetUnlocked) {
		t.Fatal("não pode resetar com o cofre aberto")
	}
	a.Lock()
	backup, err := a.ResetVault()
	if err != nil || backup == "" || a.State() != NeedsSetup {
		t.Fatalf("reset: %q %v estado %v", backup, err, a.State())
	}
	nova := []byte("senha nova 789")
	if err := a.Create(nova, nova); err != nil || len(a.Active()) != 0 {
		t.Fatalf("cofre novo deveria começar vazio: %v", err)
	}
}
