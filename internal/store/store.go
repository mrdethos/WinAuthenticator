// Package store guarda as contas num cofre protegido por duas camadas:
//
//  1. Senha mestra: Argon2id deriva uma chave de 256 bits a partir da senha,
//     e o conteúdo é criptografado com AES-256-GCM (que também detecta
//     qualquer adulteração). Sem a senha, nem um programa rodando na sua
//     conta consegue ler as chaves.
//  2. DPAPI do Windows por fora: o arquivo fica preso ao seu usuário nesta
//     máquina; copiado para outro PC, ele não abre nem com a senha.
//
// Formato do conteúdo (dentro da DPAPI):
//
//	"WAV2" | tempo u32 | memória KiB u32 | threads u8 | sal 16 B | nonce 12 B | texto cifrado
//
// O cabeçalho inteiro entra como dado autenticado do GCM.
package store

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/mrdethos/WinAuthenticator/internal/otp"
)

// Vault guarda as contas ativas e as removidas (arquivadas).
type Vault struct {
	Active  []otp.Entry `json:"active"`
	Removed []otp.Entry `json:"removed"`
}

var (
	ErrWrongPassword = errors.New("senha incorreta ou cofre corrompido")
	ErrNoVault       = errors.New("cofre ainda não foi criado")
	ErrVaultExists   = errors.New("já existe um cofre com senha")
	ErrWeakPassword  = errors.New("a senha precisa ter pelo menos 8 caracteres")
)

const (
	magic      = "WAV2"
	saltLen    = 16
	nonceLen   = 12
	headerLen  = 4 + 4 + 4 + 1 + saltLen + nonceLen
	minPassLen = 8
)

// kdfParams são os parâmetros do Argon2id; ficam gravados no arquivo para
// que possam ser aumentados no futuro sem quebrar cofres antigos.
type kdfParams struct {
	Time    uint32
	Memory  uint32 // KiB
	Threads uint8
}

// 256 MiB e 3 passes: cada tentativa de senha custa ~0,2 s e 256 MB de RAM,
// o que torna ataques de força bruta (inclusive em GPU) muito lentos.
var productionParams = kdfParams{Time: 3, Memory: 256 * 1024, Threads: 4}

// defaultParams é o que o app usa; os testes trocam por parâmetros leves.
var defaultParams = productionParams

// Store aponta para o arquivo do cofre.
type Store struct {
	Path string
}

// Default usa %APPDATA%\WinAuthenticator\vault.dat.
func Default() (*Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return &Store{Path: filepath.Join(dir, "WinAuthenticator", "vault.dat")}, nil
}

// State diz se é preciso criar a senha (cofre novo ou antigo, sem senha) ou pedir a senha.
type State int

const (
	NeedsSetup   State = iota // não existe cofre
	NeedsMigrate              // cofre antigo, protegido só pela DPAPI
	Locked                    // cofre com senha
)

func (s *Store) State() (State, error) {
	inner, err := s.readInner()
	if errors.Is(err, os.ErrNotExist) {
		return NeedsSetup, nil
	}
	if err != nil {
		return 0, err
	}
	defer wipe(inner)
	if bytes.HasPrefix(inner, []byte(magic)) {
		return Locked, nil
	}
	return NeedsMigrate, nil
}

// Session é um cofre aberto: guarda a chave derivada para salvar sem
// precisar rodar o Argon2id de novo.
type Session struct {
	store  *Store
	key    []byte
	salt   []byte
	params kdfParams
}

// Create define a senha mestra. Se houver um cofre antigo (sem senha), as
// contas dele são migradas para o novo formato.
func (s *Store) Create(password []byte) (*Session, Vault, error) {
	if len(password) < minPassLen {
		return nil, Vault{}, ErrWeakPassword
	}
	var v Vault
	switch st, err := s.State(); {
	case err != nil:
		return nil, Vault{}, err
	case st == Locked:
		return nil, Vault{}, ErrVaultExists
	case st == NeedsMigrate:
		inner, err := s.readInner()
		if err != nil {
			return nil, Vault{}, err
		}
		err = json.Unmarshal(inner, &v)
		wipe(inner)
		if err != nil {
			return nil, Vault{}, err
		}
	}

	sess, err := newSession(s, password)
	if err != nil {
		return nil, Vault{}, err
	}
	if err := sess.Save(v); err != nil {
		return nil, Vault{}, err
	}
	return sess, v, nil
}

// Open destrava o cofre com a senha mestra.
func (s *Store) Open(password []byte) (*Session, Vault, error) {
	inner, err := s.readInner()
	if errors.Is(err, os.ErrNotExist) {
		return nil, Vault{}, ErrNoVault
	}
	if err != nil {
		return nil, Vault{}, err
	}
	defer wipe(inner)

	if len(inner) < headerLen || !bytes.HasPrefix(inner, []byte(magic)) {
		return nil, Vault{}, ErrWrongPassword
	}
	p := kdfParams{
		Time:    binary.BigEndian.Uint32(inner[4:8]),
		Memory:  binary.BigEndian.Uint32(inner[8:12]),
		Threads: inner[12],
	}
	// Limites para um arquivo adulterado não travar a máquina.
	if p.Time == 0 || p.Time > 50 || p.Memory < 8*1024 || p.Memory > 1024*1024 || p.Threads == 0 {
		return nil, Vault{}, ErrWrongPassword
	}
	salt := append([]byte(nil), inner[13:13+saltLen]...)
	nonce := inner[13+saltLen : headerLen]

	sess := &Session{store: s, salt: salt, params: p, key: deriveKey(password, salt, p)}
	gcm, err := sess.gcm()
	if err != nil {
		return nil, Vault{}, err
	}
	plain, err := gcm.Open(nil, nonce, inner[headerLen:], inner[:headerLen])
	if err != nil {
		sess.Close()
		return nil, Vault{}, ErrWrongPassword
	}
	defer wipe(plain)

	var v Vault
	if err := json.Unmarshal(plain, &v); err != nil {
		sess.Close()
		return nil, Vault{}, err
	}
	return sess, v, nil
}

// Save criptografa e grava o cofre de forma atômica (arquivo temporário + rename).
// Cada gravação usa um nonce novo.
func (ss *Session) Save(v Vault) error {
	plain, err := json.Marshal(v)
	if err != nil {
		return err
	}
	defer wipe(plain)

	header := make([]byte, headerLen)
	copy(header, magic)
	binary.BigEndian.PutUint32(header[4:8], ss.params.Time)
	binary.BigEndian.PutUint32(header[8:12], ss.params.Memory)
	header[12] = ss.params.Threads
	copy(header[13:], ss.salt)
	nonce := header[13+saltLen:]
	if _, err := rand.Read(nonce); err != nil {
		return err
	}

	gcm, err := ss.gcm()
	if err != nil {
		return err
	}
	inner := gcm.Seal(header, nonce, plain, header)
	return ss.store.writeInner(inner)
}

// ChangePassword troca a senha (com sal novo) e regrava o cofre.
func (ss *Session) ChangePassword(v Vault, newPassword []byte) error {
	if len(newPassword) < minPassLen {
		return ErrWeakPassword
	}
	next, err := newSession(ss.store, newPassword)
	if err != nil {
		return err
	}
	if err := next.Save(v); err != nil {
		next.Close()
		return err
	}
	ss.Close()
	*ss = *next
	return nil
}

// Close apaga a chave da memória.
func (ss *Session) Close() { wipe(ss.key) }

func newSession(s *Store, password []byte) (*Session, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return &Session{store: s, salt: salt, params: defaultParams, key: deriveKey(password, salt, defaultParams)}, nil
}

func deriveKey(password, salt []byte, p kdfParams) []byte {
	key := argon2.IDKey(password, salt, p.Time, p.Memory, p.Threads, 32)
	// O Argon2id usa p.Memory de RAM só durante o cálculo. Sem isto, o Go
	// manteria esses 256 MB reservados para reaproveitar depois.
	debug.FreeOSMemory()
	return key
}

func (ss *Session) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(ss.key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// readInner lê o arquivo e remove a camada DPAPI.
func (s *Store) readInner() ([]byte, error) {
	blob, err := os.ReadFile(s.Path)
	if err != nil {
		return nil, err
	}
	return unprotect(blob)
}

// writeInner aplica a camada DPAPI e grava.
func (s *Store) writeInner(inner []byte) error {
	blob, err := protect(inner)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, blob, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// UseFastKDFForTests troca o Argon2id por parâmetros leves. Só para testes de
// outros pacotes; o app nunca chama isto.
func UseFastKDFForTests() { defaultParams = kdfParams{Time: 1, Memory: 8 * 1024, Threads: 1} }

// Reset guarda o cofre atual como backup (renomeando, nunca apagando) para
// começar um cofre novo, ex.: quando a senha mestra foi esquecida. Devolve o
// caminho do backup ("" se não havia cofre). Com a senha antiga, o backup
// continua abrindo: basta renomeá-lo de volta para vault.dat.
func (s *Store) Reset(now time.Time) (string, error) {
	if _, err := os.Stat(s.Path); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	dir := filepath.Dir(s.Path)
	base := "vault-" + now.Format("2006-01-02-150405")
	backup := filepath.Join(dir, base+".bak")
	for i := 2; ; i++ { // nunca sobrescreve um backup existente
		if _, err := os.Stat(backup); errors.Is(err, os.ErrNotExist) {
			break
		}
		backup = filepath.Join(dir, fmt.Sprintf("%s-%d.bak", base, i))
	}
	if err := os.Rename(s.Path, backup); err != nil {
		return "", err
	}
	return backup, nil
}
