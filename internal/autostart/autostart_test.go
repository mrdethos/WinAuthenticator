package autostart

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Os testes usam uma chave temporária em HKCU\Software, nunca a chave Run
// de verdade, e apagam tudo no fim.
func useTestKeys(t *testing.T) {
	t.Helper()
	base := `Software\WinAuthenticatorTest-` + t.Name()
	oldRun, oldApproved := runKey, approvedKey
	runKey, approvedKey = base+`\Run`, base+`\Approved`
	t.Cleanup(func() {
		registry.DeleteKey(registry.CURRENT_USER, runKey)
		registry.DeleteKey(registry.CURRENT_USER, approvedKey)
		registry.DeleteKey(registry.CURRENT_USER, base)
		runKey, approvedKey = oldRun, oldApproved
	})
}

func readRun(t *testing.T) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(valueName)
	return v
}

func TestEnableDisable(t *testing.T) {
	useTestKeys(t)
	exe := `C:\Apps\WinAuthenticator.exe`
	if Enabled() {
		t.Fatal("começa desligado")
	}
	if err := Enable(exe); err != nil || !Enabled() {
		t.Fatalf("ligar: %v", err)
	}
	if got := readRun(t); got != `"C:\Apps\WinAuthenticator.exe" -bandeja` {
		t.Fatalf("comando gravado: %q", got)
	}
	if err := Disable(); err != nil || Enabled() || readRun(t) != "" {
		t.Fatalf("desligar: %v", err)
	}
	if err := Disable(); err != nil {
		t.Fatalf("desligar duas vezes não pode dar erro: %v", err)
	}
}

func TestDisabledInTaskManager(t *testing.T) {
	useTestKeys(t)
	_ = Enable(`C:\Apps\WinAuthenticator.exe`)

	// Simula o Gerenciador de Tarefas desativando o item (primeiro byte 03).
	k, _, _ := registry.CreateKey(registry.CURRENT_USER, approvedKey, registry.SET_VALUE)
	_ = k.SetBinaryValue(valueName, []byte{3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	k.Close()
	if Enabled() {
		t.Fatal("desativado no Gerenciador de Tarefas: não deveria aparecer como ligado")
	}
	// Ligar pelo app reativa.
	if err := Enable(`C:\Apps\WinAuthenticator.exe`); err != nil || !Enabled() {
		t.Fatalf("reativar: %v", err)
	}
}

func TestRepairMovedExe(t *testing.T) {
	useTestKeys(t)
	if err := Repair(`C:\Novo\WinAuthenticator.exe`); err != nil || readRun(t) != "" {
		t.Fatal("desligado: Repair não pode ligar sozinho")
	}
	_ = Enable(`C:\Antigo\WinAuthenticator.exe`)
	if err := Repair(`C:\Novo\WinAuthenticator.exe`); err != nil {
		t.Fatal(err)
	}
	if got := readRun(t); got != `"C:\Novo\WinAuthenticator.exe" -bandeja` {
		t.Fatalf("caminho não foi atualizado: %q", got)
	}
}
