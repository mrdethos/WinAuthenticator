// WinAuthenticator: autenticador 2FA na bandeja do sistema do Windows.
//
// Compile sem janela de console:
//
//	go build -ldflags "-H=windowsgui" -o WinAuthenticator.exe ./cmd/winauthenticator
package main

import (
	"flag"
	"runtime"

	"golang.org/x/sys/windows"

	"github.com/mrdethos/WinAuthenticator/internal/ui"
	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

func init() {
	// A API de janelas do Windows exige que todas as chamadas venham da mesma thread.
	runtime.LockOSThread()
}

func main() {
	tray := flag.Bool("bandeja", false, "inicia só com o ícone na bandeja, sem abrir o painel (usado no início automático)")
	flag.Parse()

	// Só uma cópia por vez: se já houver uma rodando, pede para ela abrir o painel.
	_, err := windows.CreateMutex(nil, false, winapi.Str("Local\\WinAuthenticator.SingleInstance"))
	if err == windows.ERROR_ALREADY_EXISTS {
		if hwnd := winapi.FindWindow(ui.ClassName); hwnd != 0 {
			winapi.AllowSetForegroundWindow()
			winapi.PostMessage(hwnd, ui.MsgShow, 0, 0)
		}
		return
	}

	if err := ui.Run(!*tray); err != nil {
		winapi.ShowError("WinAuthenticator", "Não foi possível iniciar: "+err.Error())
	}
}
