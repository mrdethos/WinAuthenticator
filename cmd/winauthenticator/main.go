// WinAuthenticator: autenticador 2FA na bandeja do sistema do Windows.
//
// Compile sem janela de console:
//
//	go build -ldflags "-H=windowsgui" -o WinAuthenticator.exe ./cmd/winauthenticator
package main

import (
	"flag"
	"os"
	"runtime"

	"golang.org/x/sys/windows"

	"github.com/mrdethos/WinAuthenticator/internal/app"
	"github.com/mrdethos/WinAuthenticator/internal/autostart"
	"github.com/mrdethos/WinAuthenticator/internal/store"
	"github.com/mrdethos/WinAuthenticator/internal/ui"
	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

func init() {
	// A API de janelas do Windows exige que todas as chamadas venham da mesma thread.
	runtime.LockOSThread()
}

func main() {
	tray := flag.Bool("bandeja", false, "inicia só com o ícone na bandeja, sem abrir o painel (usado no início automático)")
	vaultPath := flag.String("cofre", "", `caminho do cofre (padrão: %APPDATA%\WinAuthenticator\vault.dat)`)
	picker := flag.Bool(ui.PickerFlag[1:], false, "uso interno: só mostra a janela para escolher a imagem do QR code")
	flag.Parse()

	// Modo da cópia temporária que mostra a janela "Abrir arquivo" (vem antes
	// da checagem de instância única, que barraria esta cópia).
	if *picker {
		ui.RunImagePicker()
		return
	}

	// Só uma cópia por vez: se já houver uma rodando, pede para ela abrir o painel.
	_, err := windows.CreateMutex(nil, false, winapi.Str(`Local\WinAuthenticator.SingleInstance`))
	if err == windows.ERROR_ALREADY_EXISTS {
		if hwnd := winapi.FindWindow(ui.ClassName); hwnd != 0 {
			winapi.AllowSetForegroundWindow()
			winapi.PostMessage(hwnd, ui.MsgShow, 0, 0)
		}
		return
	}

	if exe, err := os.Executable(); err == nil {
		_ = autostart.Repair(exe)
	}

	s, err := store.Default()
	if err != nil {
		fatal(err)
	}
	if *vaultPath != "" {
		s.Path = *vaultPath
	}
	core, err := app.New(s)
	if err != nil {
		fatal(err)
	}
	if err := ui.Run(core, !*tray); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	winapi.ShowError("WinAuthenticator", "Não foi possível iniciar: "+err.Error())
	os.Exit(1)
}
