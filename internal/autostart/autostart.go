// Package autostart liga e desliga a inicialização do app junto com o
// Windows, pela chave Run do usuário (sem precisar de administrador).
// Equivale ao SMAppService ("Itens de Início") que o original usa no macOS.
package autostart

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const valueName = "WinAuthenticator"

// Caminhos das chaves; os testes trocam por uma chave temporária.
var (
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

// Command é o que o Windows executa ao iniciar: o app direto na bandeja.
func Command(exe string) string { return `"` + exe + `" -bandeja` }

// Enabled diz se o app vai iniciar com o Windows. Considera também a
// desativação feita pelo usuário em Gerenciador de Tarefas > Inicializar.
func Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	if _, _, err := k.GetStringValue(valueName); err != nil {
		return false
	}
	return !disabledByUser()
}

// disabledByUser lê a marca que o Gerenciador de Tarefas grava ao desativar
// um item de inicialização (o primeiro byte ímpar significa desativado).
func disabledByUser() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, approvedKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	b, _, err := k.GetBinaryValue(valueName)
	return err == nil && len(b) > 0 && b[0]&1 == 1
}

// Enable faz o app iniciar com o Windows.
func Enable(exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetStringValue(valueName, Command(exe)); err != nil {
		return err
	}
	// Se o usuário tinha desativado no Gerenciador de Tarefas, reativa.
	return deleteValue(approvedKey)
}

// Disable faz o app não iniciar mais com o Windows.
func Disable() error {
	if err := deleteValue(runKey); err != nil {
		return err
	}
	return deleteValue(approvedKey)
}

// Repair atualiza o caminho se o início automático estiver ligado mas
// apontando para outro lugar (ex.: o .exe foi movido de pasta).
func Repair(exe string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	cur, _, err := k.GetStringValue(valueName)
	if err != nil || strings.EqualFold(cur, Command(exe)) {
		return nil
	}
	return k.SetStringValue(valueName, Command(exe))
}

func deleteValue(path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(valueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
