// Package app contém as regras do WinAuthenticator independentes da
// interface: travar/destravar o cofre, bloqueio automático e operações nas
// contas. A interface (internal/ui) e a versão de terminal só chamam isto.
package app

import (
	"errors"
	"runtime"
	"strings"
	"time"

	"github.com/mrdethos/WinAuthenticator/internal/otp"
	"github.com/mrdethos/WinAuthenticator/internal/store"
)

// AutoLockAfter é o tempo sem uso até o cofre travar sozinho.
const AutoLockAfter = 5 * time.Minute

type State int

const (
	NeedsSetup   State = iota // primeiro uso: criar senha mestra
	NeedsMigrate              // cofre antigo sem senha: criar senha mestra
	Locked                    // pedir a senha
	Unlocked
)

var (
	ErrMismatch = errors.New("as senhas não conferem")
	ErrNotOpen  = errors.New("o cofre está bloqueado")
	ErrIndex    = errors.New("conta inexistente")

	ErrAlreadyRegistered = errors.New("essas contas já estão cadastradas")
	ErrResetUnlocked     = errors.New("bloqueie o cofre antes de começar um novo")
)

type App struct {
	store        *store.Store
	sess         *store.Session
	vault        store.Vault
	state        State
	lastActivity time.Time
	now          func() time.Time // trocado nos testes
}

func New(s *store.Store) (*App, error) {
	a := &App{store: s, now: time.Now}
	return a, a.refreshState()
}

func (a *App) refreshState() error {
	st, err := a.store.State()
	if err != nil {
		return err
	}
	switch st {
	case store.NeedsSetup:
		a.state = NeedsSetup
	case store.NeedsMigrate:
		a.state = NeedsMigrate
	default:
		a.state = Locked
	}
	return nil
}

func (a *App) State() State { return a.state }

// Create define a senha mestra no primeiro uso (ou migra um cofre antigo).
func (a *App) Create(password, confirm []byte) error {
	if string(password) != string(confirm) {
		return ErrMismatch
	}
	sess, v, err := a.store.Create(password)
	if err != nil {
		return err
	}
	a.open(sess, v)
	return nil
}

// Unlock destrava com a senha mestra.
func (a *App) Unlock(password []byte) error {
	sess, v, err := a.store.Open(password)
	if err != nil {
		return err
	}
	a.open(sess, v)
	return nil
}

func (a *App) open(sess *store.Session, v store.Vault) {
	a.sess, a.vault, a.state = sess, v, Unlocked
	a.Touch()
}

// Lock apaga a chave e as contas da memória.
func (a *App) Lock() {
	if a.state != Unlocked {
		return
	}
	a.sess.Close()
	a.sess = nil
	wipeEntries(a.vault.Active)
	wipeEntries(a.vault.Removed)
	a.vault = store.Vault{}
	a.state = Locked
	runtime.GC()
}

// wipeEntries desfaz as referências aos segredos. Em Go, strings são
// imutáveis e não dá para zerar os bytes; soltando as referências, o coletor
// de lixo libera a memória.
func wipeEntries(es []otp.Entry) {
	for i := range es {
		es[i] = otp.Entry{}
	}
}

// Touch registra uso (abrir o painel, clicar, digitar) e adia o bloqueio.
func (a *App) Touch() { a.lastActivity = a.now() }

// CheckAutoLock trava se passou AutoLockAfter sem uso. Devolve true se travou.
func (a *App) CheckAutoLock() bool {
	if a.state == Unlocked && a.now().Sub(a.lastActivity) >= AutoLockAfter {
		a.Lock()
		return true
	}
	return false
}

// Active devolve as contas ativas (vazio se bloqueado).
func (a *App) Active() []otp.Entry  { return a.vault.Active }
func (a *App) Removed() []otp.Entry { return a.vault.Removed }

func (a *App) save() error {
	if a.state != Unlocked {
		return ErrNotOpen
	}
	return a.sess.Save(a.vault)
}

// Add adiciona contas e salva.
// Contas que já existem (ativas ou removidas, comparando a chave secreta) são
// ignoradas, como no original. Devolve quantas foram adicionadas.
func (a *App) Add(entries []otp.Entry) (int, error) {
	if a.state != Unlocked {
		return 0, ErrNotOpen
	}
	seen := map[string]bool{}
	for _, e := range append(append([]otp.Entry{}, a.vault.Active...), a.vault.Removed...) {
		seen[secretKey(e.Secret)] = true
	}
	added := 0
	for _, e := range entries {
		k := secretKey(e.Secret)
		if seen[k] {
			continue
		}
		seen[k] = true
		a.vault.Active = append(a.vault.Active, e)
		added++
	}
	if added == 0 {
		return 0, ErrAlreadyRegistered
	}
	return added, a.save()
}

// secretKey normaliza a chave para comparar ("jbsw y3dp" == "JBSWY3DP").
func secretKey(s string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "=", "").Replace(s))
}

// CopyableCode gera o código atual da conta ativa i.
func (a *App) CopyableCode(i int) (string, error) {
	if a.state != Unlocked {
		return "", ErrNotOpen
	}
	if i < 0 || i >= len(a.vault.Active) {
		return "", ErrIndex
	}
	a.Touch()
	return otp.Generate(a.vault.Active[i], a.now())
}

// Archive move a conta ativa i para os removidos.
func (a *App) Archive(i int) error { return a.move(&a.vault.Active, &a.vault.Removed, i) }

// Restore traz a conta removida i de volta.
func (a *App) Restore(i int) error { return a.move(&a.vault.Removed, &a.vault.Active, i) }

func (a *App) move(from, to *[]otp.Entry, i int) error {
	if a.state != Unlocked {
		return ErrNotOpen
	}
	if i < 0 || i >= len(*from) {
		return ErrIndex
	}
	e := (*from)[i]
	*from = append((*from)[:i], (*from)[i+1:]...)
	*to = append(*to, e)
	return a.save()
}

// DeleteRemoved apaga de vez a conta removida i.
func (a *App) DeleteRemoved(i int) error {
	if a.state != Unlocked {
		return ErrNotOpen
	}
	if i < 0 || i >= len(a.vault.Removed) {
		return ErrIndex
	}
	a.vault.Removed = append(a.vault.Removed[:i], a.vault.Removed[i+1:]...)
	return a.save()
}

// ChangePassword troca a senha mestra.
func (a *App) ChangePassword(password, confirm []byte) error {
	if a.state != Unlocked {
		return ErrNotOpen
	}
	if string(password) != string(confirm) {
		return ErrMismatch
	}
	return a.sess.ChangePassword(a.vault, password)
}

// ResetVault é o "Esqueci a senha": guarda o cofre atual como backup e volta
// para a tela de criar senha. Só funciona com o cofre bloqueado.
func (a *App) ResetVault() (backup string, err error) {
	if a.state == Unlocked {
		return "", ErrResetUnlocked
	}
	if backup, err = a.store.Reset(a.now()); err != nil {
		return "", err
	}
	return backup, a.refreshState()
}
