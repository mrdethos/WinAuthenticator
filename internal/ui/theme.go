package ui

import (
	"golang.org/x/sys/windows/registry"

	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

// theme reúne as cores da janela, seguindo o modo claro/escuro do Windows.
type theme struct {
	dark       bool
	background uint32
	text       uint32
	subtle     uint32
	accent     uint32
	danger     uint32
	buttonText uint32
	inputBg    uint32
	border     uint32
	frame      uint32
	hoverBg    uint32
	success    uint32
}

var (
	darkTheme = theme{
		dark:       true,
		background: winapi.RGB(0x20, 0x20, 0x20),
		text:       winapi.RGB(0xFF, 0xFF, 0xFF),
		subtle:     winapi.RGB(0xA0, 0xA0, 0xA0),
		accent:     winapi.RGB(0x60, 0xCD, 0xFF),
		danger:     winapi.RGB(0xFF, 0x6B, 0x6B),
		buttonText: winapi.RGB(0x00, 0x00, 0x00),
		inputBg:    winapi.RGB(0x2D, 0x2D, 0x2D),
		border:     winapi.RGB(0x55, 0x55, 0x55),
		frame:      winapi.RGB(0x3A, 0x3A, 0x3A),
		hoverBg:    winapi.RGB(0x2E, 0x2E, 0x2E),
		success:    winapi.RGB(0x6C, 0xCB, 0x5F),
	}
	lightTheme = theme{
		background: winapi.RGB(0xF3, 0xF3, 0xF3),
		text:       winapi.RGB(0x1A, 0x1A, 0x1A),
		subtle:     winapi.RGB(0x60, 0x60, 0x60),
		accent:     winapi.RGB(0x00, 0x5F, 0xB8),
		danger:     winapi.RGB(0xC4, 0x2B, 0x1C),
		buttonText: winapi.RGB(0xFF, 0xFF, 0xFF),
		inputBg:    winapi.RGB(0xFF, 0xFF, 0xFF),
		border:     winapi.RGB(0xC0, 0xC0, 0xC0),
		frame:      winapi.RGB(0xD0, 0xD0, 0xD0),
		hoverBg:    winapi.RGB(0xE5, 0xE5, 0xE5),
		success:    winapi.RGB(0x10, 0x7C, 0x10),
	}
)

const personalizeKey = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`

// readBool lê um valor DWORD da chave de personalização; def se não existir.
func readBool(name string, def bool) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, personalizeKey, registry.QUERY_VALUE)
	if err != nil {
		return def
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		return def
	}
	return v != 0
}

// appTheme segue "Modo de aplicativo padrão" (Configurações > Cores).
func appTheme() theme {
	if readBool("AppsUseLightTheme", true) {
		return lightTheme
	}
	return darkTheme
}

// taskbarIsLight segue "Modo do Windows padrão": define a cor do ícone na bandeja.
func taskbarIsLight() bool { return readBool("SystemUsesLightTheme", false) }
