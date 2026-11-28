package ui

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/mrdethos/WinAuthenticator/internal/app"
	"github.com/mrdethos/WinAuthenticator/internal/importer"
	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

// A janela "Abrir arquivo" do Windows carrega no processo bibliotecas do
// shell (as mesmas do Explorer: pastas, ícones, miniaturas) que ocupam ~28 MB
// e só saem quando o processo termina. Por isso ela é aberta numa cópia
// temporária do app (WinAuthenticator.exe -escolher-imagem), que devolve o
// caminho escolhido e se encerra, levando essa memória junto.

// PickerFlag é o argumento que faz o executável só mostrar a janela de arquivo.
const PickerFlag = "-escolher-imagem"

const msgPicked = winapi.WM_APP + 3 // a cópia temporária terminou

type pickResult struct {
	path      string
	cancelled bool
	err       error
}

// RunImagePicker é o modo da cópia temporária: mostra a janela, escreve o
// caminho na saída padrão e termina (código 1 se o usuário cancelar).
func RunImagePicker() {
	winapi.SetDpiAwarePerMonitorV2()
	path, ok := winapi.OpenFileDialog(0, "Selecione a imagem do QR code",
		[]string{"Imagens (PNG, JPG, GIF, BMP, WebP)", "*.png;*.jpg;*.jpeg;*.gif;*.bmp;*.webp", "Todos os arquivos", "*.*"})
	if !ok {
		os.Exit(1)
	}
	fmt.Print(path)
}

// importFile fecha o painel (como o original faz no macOS), abre a cópia
// temporária e espera em paralelo, para a interface continuar respondendo.
func (w *Window) importFile() {
	if w.picking {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		w.setStatus("Não foi possível abrir a janela de arquivos: "+err.Error(), false)
		return
	}
	w.picking = true
	winapi.AllowSetForegroundWindow() // deixa a janela da cópia vir para a frente
	w.hide()

	go func() {
		out, err := exec.Command(exe, PickerFlag).Output()
		r := pickResult{path: strings.TrimSpace(string(out)), err: err}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			r.cancelled, r.err = true, nil
		}
		w.pickCh <- r
		winapi.PostMessage(w.hwnd, msgPicked, 0, 0)
	}()
}

// pickDone roda na thread da interface quando a cópia temporária termina.
func (w *Window) pickDone() {
	r := <-w.pickCh
	w.picking = false
	if w.core.State() != app.Unlocked {
		return // o cofre bloqueou enquanto a janela estava aberta
	}
	switch {
	case r.cancelled:
		w.show()
	case r.err != nil:
		w.setStatus("Não foi possível abrir a janela de arquivos: "+r.err.Error(), false)
	default:
		entries, err := importer.ImportFile(r.path)
		w.finishImport(entries, err, "")
	}
}
