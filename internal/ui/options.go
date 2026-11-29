package ui

import (
	"os"

	"github.com/mrdethos/WinAuthenticator/internal/app"
	"github.com/mrdethos/WinAuthenticator/internal/autostart"
	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

// IDs do menu "Opções".
const (
	optAutostart = iota + 1
	optLock
	optQuit
)

// showOptionsMenu abre, no ponto do clique, o menu com iniciar com o
// Windows, bloquear e sair. Fica no painel porque, no Windows 10, o ícone
// da bandeja (que tem o mesmo menu no clique direito) costuma ficar escondido.
func (w *Window) showOptionsMenu() {
	m := winapi.CreatePopupMenu()
	defer winapi.DestroyMenu(m)

	flags := uint32(winapi.MF_STRING)
	if autostart.Enabled() {
		flags |= winapi.MF_CHECKED
	}
	winapi.AppendMenu(m, flags, optAutostart, "&Iniciar com o Windows")
	winapi.AppendMenu(m, winapi.MF_SEPARATOR, 0, "")
	if w.core.State() == app.Unlocked {
		winapi.AppendMenu(m, winapi.MF_STRING, optLock, "&Bloquear agora")
	}
	winapi.AppendMenu(m, winapi.MF_STRING, optQuit, "&Sair do WinAuthenticator")

	pt := winapi.GetCursorPos()
	switch winapi.TrackPopupMenu(m, pt.X, pt.Y, w.hwnd) {
	case optAutostart:
		w.toggleAutostart()
	case optLock:
		w.lock()
	case optQuit:
		w.quit()
	}
}

func (w *Window) toggleAutostart() {
	var err error
	msg := "O WinAuthenticator não vai mais iniciar com o Windows."
	if autostart.Enabled() {
		err = autostart.Disable()
	} else {
		var exe string
		if exe, err = os.Executable(); err == nil {
			err = autostart.Enable(exe)
		}
		msg = "O WinAuthenticator vai iniciar com o Windows, direto na bandeja."
	}
	if err != nil {
		msg = "Não foi possível alterar a inicialização: " + err.Error()
	}
	w.setStatus(msg, err == nil)
}

// quit encerra o app (o WM_DESTROY bloqueia o cofre, limpa a área de
// transferência se ainda tiver um código e tira o ícone da bandeja).
func (w *Window) quit() { winapi.DestroyWindow(w.hwnd) }
