package app

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/mrdethos/WinAuthenticator/internal/otp"
	"github.com/mrdethos/WinAuthenticator/internal/store"
)

var pw = []byte("senha forte 123")

func entry(name string) otp.Entry {
	return otp.Entry{ID: name, Issuer: name, Secret: "JBSWY3DPEHPK3PXP", Type: otp.TOTP, Algorithm: otp.SHA1, Digits: 6, Period: 30}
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
	if err := a.Add([]otp.Entry{entry("GitHub")}); err != nil {
		t.Fatal(err)
	}

	a.Lock()
	if a.State() != Locked || len(a.Active()) != 0 {
		t.Fatal("bloquear deveria esconder as contas")
	}
	if err := a.Add([]otp.Entry{entry("X")}); !errors.Is(err, ErrNotOpen) {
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
	_ = a.Add([]otp.Entry{entry("A"), entry("B")})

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
	_ = a.Add([]otp.Entry{entry("A"), entry("B"), entry("C")})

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
