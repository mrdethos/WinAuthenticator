package winapi

import (
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pOpenClipboard              = user32.NewProc("OpenClipboard")
	pCloseClipboard             = user32.NewProc("CloseClipboard")
	pEmptyClipboard             = user32.NewProc("EmptyClipboard")
	pSetClipboardData           = user32.NewProc("SetClipboardData")
	pGetClipboardData           = user32.NewProc("GetClipboardData")
	pIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	pRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	pGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	pGlobalAlloc                = kernel32.NewProc("GlobalAlloc")
	pGlobalLock                 = kernel32.NewProc("GlobalLock")
	pGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	pGlobalSize                 = kernel32.NewProc("GlobalSize")
	pGlobalFree                 = kernel32.NewProc("GlobalFree")
)

const (
	CF_DIB         = 8
	CF_UNICODETEXT = 13
	gmemMoveable   = 0x0002
)

// openClipboard tenta algumas vezes: outro programa pode estar com ela aberta.
func openClipboard(hwnd uintptr) bool {
	for i := 0; i < 10; i++ {
		if r, _, _ := pOpenClipboard.Call(hwnd); r != 0 {
			return true
		}
		time.Sleep(15 * time.Millisecond)
	}
	return false
}

func closeClipboard() { pCloseClipboard.Call() }

func globalFrom(data []byte) uintptr {
	h, _, _ := pGlobalAlloc.Call(gmemMoveable, uintptr(max(len(data), 1)))
	if h == 0 {
		return 0
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		pGlobalFree.Call(h)
		return 0
	}
	copy(unsafe.Slice((*byte)(addr(p)), len(data)), data)
	pGlobalUnlock.Call(h)
	return h
}

func registerFormat(name string) uintptr {
	r, _, _ := pRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(Str(name))))
	return r
}

// CopySecret copia o texto marcando-o como sigiloso: o Windows não o guarda
// no histórico da área de transferência (Win+V) nem o envia para a nuvem, e
// gerenciadores de histórico que respeitam o padrão o ignoram. Equivale aos
// tipos ConcealedType/TransientType que o original usa no macOS.
// Devolve o número de sequência da área de transferência depois da cópia.
func CopySecret(hwnd uintptr, text string) (uint32, bool) {
	if !openClipboard(hwnd) {
		return 0, false
	}
	ok := setSecret(text)
	closeClipboard()
	if !ok {
		return 0, false
	}
	// O número de sequência também muda ao fechar a área de transferência:
	// precisa ser lido depois do closeClipboard, senão nunca bate e a limpeza
	// após 30 s não acontece.
	return ClipboardSequence(), true
}

func setSecret(text string) bool {
	pEmptyClipboard.Call()

	u := utf16.Encode([]rune(text + "\x00"))
	b := unsafe.Slice((*byte)(unsafe.Pointer(&u[0])), len(u)*2)
	h := globalFrom(b)
	if h == 0 {
		return false
	}
	if r, _, _ := pSetClipboardData.Call(CF_UNICODETEXT, h); r == 0 {
		pGlobalFree.Call(h)
		return false
	}
	zero := []byte{0, 0, 0, 0} // DWORD 0 = "não"
	for _, f := range []string{"CanIncludeInClipboardHistory", "CanUploadToCloudClipboard", "ExcludeClipboardContentFromMonitorProcessing"} {
		if hd := globalFrom(zero); hd != 0 {
			if r, _, _ := pSetClipboardData.Call(registerFormat(f), hd); r == 0 {
				pGlobalFree.Call(hd)
			}
		}
	}
	return true
}

func ClipboardSequence() uint32 {
	r, _, _ := pGetClipboardSequenceNumber.Call()
	return uint32(r)
}

// ClearClipboardIf apaga a área de transferência se ela ainda tiver o que o
// app copiou (ninguém copiou outra coisa depois).
func ClearClipboardIf(hwnd uintptr, seq uint32) bool {
	if seq == 0 || ClipboardSequence() != seq {
		return false
	}
	if !openClipboard(hwnd) {
		return false
	}
	pEmptyClipboard.Call()
	closeClipboard()
	return true
}

// ClearClipboard apaga a área de transferência (ex.: depois de importar um
// link otpauth:// colado, que contém a chave secreta).
func ClearClipboard(hwnd uintptr) {
	if openClipboard(hwnd) {
		pEmptyClipboard.Call()
		closeClipboard()
	}
}

func ClipboardHas(format uintptr) bool {
	r, _, _ := pIsClipboardFormatAvailable.Call(format)
	return r != 0
}

func clipboardBytes(hwnd, format uintptr) ([]byte, bool) {
	if !openClipboard(hwnd) {
		return nil, false
	}
	defer closeClipboard()
	h, _, _ := pGetClipboardData.Call(format)
	if h == 0 {
		return nil, false
	}
	size, _, _ := pGlobalSize.Call(h)
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return nil, false
	}
	defer pGlobalUnlock.Call(h)
	return append([]byte(nil), unsafe.Slice((*byte)(addr(p)), size)...), true
}

// ClipboardDIB devolve a imagem da área de transferência (CF_DIB).
func ClipboardDIB(hwnd uintptr) ([]byte, bool) { return clipboardBytes(hwnd, CF_DIB) }

// ClipboardText devolve o texto da área de transferência.
func ClipboardText(hwnd uintptr) (string, bool) {
	b, ok := clipboardBytes(hwnd, CF_UNICODETEXT)
	if !ok || len(b) < 2 {
		return "", false
	}
	u := unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)
	return windows.UTF16ToString(u), true
}

// addr converte um endereço devolvido pelo Windows (ex.: GlobalLock) num
// ponteiro. O bloco pertence ao Windows e fica válido enquanto travado.
func addr(a uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&a)) }
