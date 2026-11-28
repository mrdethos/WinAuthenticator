package main

import (
	"errors"
	"os"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

// O console clássico do Windows só entende códigos de cor/cursor ANSI
// se o modo "virtual terminal" for ligado.
func init() {
	h := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) == nil {
		_ = windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	}
}

var procReadConsoleW = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleW")

var errInterrupted = errors.New("cancelado")

// isConsole diz se a entrada padrão é um console de verdade (e não um pipe).
func isConsole() bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode) == nil
}

// readConsolePassword lê uma senha do console sem mostrar o que é digitado.
//
// Substitui o term.ReadPassword do golang.org/x/term, cujo Backspace apaga um
// byte em vez de uma letra: corrigir um "ç" (2 bytes em UTF-8) deixava meio
// caractere invisível dentro da senha.
func readConsolePassword() ([]byte, error) {
	h := windows.Handle(os.Stdin.Fd())
	var old uint32
	if err := windows.GetConsoleMode(h, &old); err != nil {
		return nil, err
	}
	mode := old &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT)
	if err := windows.SetConsoleMode(h, mode); err != nil {
		return nil, err
	}
	defer windows.SetConsoleMode(h, old)

	var ed lineEditor
	defer ed.wipe()
	var buf [1]uint16
	for {
		var n uint32
		r, _, err := procReadConsoleW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), 1, uintptr(unsafe.Pointer(&n)), 0)
		if r == 0 {
			return nil, err
		}
		if n == 0 {
			continue
		}
		done, err := ed.feed(buf[0])
		buf[0] = 0
		if err != nil {
			return nil, err
		}
		if done {
			return ed.bytes(), nil
		}
	}
}

// lineEditor monta a senha a partir das teclas (unidades UTF-16) e trata a
// edição letra por letra. Separado da leitura para poder ser testado.
type lineEditor struct {
	runes []rune
	high  uint16 // primeira metade de um par substituto UTF-16 (ex.: emoji)
}

// feed processa uma unidade UTF-16. done=true no Enter.
func (e *lineEditor) feed(u uint16) (done bool, err error) {
	switch {
	case u == '\r':
		return true, nil
	case u == '\n':
		return false, nil
	case u == 0x03: // Ctrl+C
		return false, errInterrupted
	case u == '\b' || u == 0x7F: // Backspace / Ctrl+Backspace: apaga uma letra inteira
		if len(e.runes) > 0 {
			e.runes[len(e.runes)-1] = 0
			e.runes = e.runes[:len(e.runes)-1]
		}
		e.high = 0
	case utf16.IsSurrogate(rune(u)) && u < 0xDC00:
		e.high = u
	case utf16.IsSurrogate(rune(u)):
		if e.high != 0 {
			e.runes = append(e.runes, utf16.DecodeRune(rune(e.high), rune(u)))
		}
		e.high = 0
	case u < 0x20: // outras teclas de controle não entram na senha
	default:
		e.runes = append(e.runes, rune(u))
	}
	return false, nil
}

func (e *lineEditor) bytes() []byte {
	out := make([]byte, 0, len(e.runes)*2)
	for _, r := range e.runes {
		out = utf8.AppendRune(out, r)
	}
	return out
}

func (e *lineEditor) wipe() {
	for i := range e.runes {
		e.runes[i] = 0
	}
	e.runes = e.runes[:0]
}
