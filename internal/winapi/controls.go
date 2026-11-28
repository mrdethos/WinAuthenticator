package winapi

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	wtsapi32 = windows.NewLazySystemDLL("wtsapi32.dll")

	pSendMessageW         = user32.NewProc("SendMessageW")
	pSetFocus             = user32.NewProc("SetFocus")
	pGetFocus             = user32.NewProc("GetFocus")
	pMoveWindow           = user32.NewProc("MoveWindow")
	pIsDialogMessageW     = user32.NewProc("IsDialogMessageW")
	pUpdateWindow         = user32.NewProc("UpdateWindow")
	pSetTimer             = user32.NewProc("SetTimer")
	pKillTimer            = user32.NewProc("KillTimer")
	pSetCursor            = user32.NewProc("SetCursor")
	pGetDC                = user32.NewProc("GetDC")
	pReleaseDC            = user32.NewProc("ReleaseDC")
	pSetBkColor           = gdi32.NewProc("SetBkColor")
	pRoundRect            = gdi32.NewProc("RoundRect")
	pCreatePen            = gdi32.NewProc("CreatePen")
	pWTSRegisterSessionNf = wtsapi32.NewProc("WTSRegisterSessionNotification")
)

const (
	WS_CHILD       = 0x40000000
	WS_VISIBLE     = 0x10000000
	WS_TABSTOP     = 0x00010000
	ES_PASSWORD    = 0x0020
	ES_AUTOHSCROLL = 0x0080

	WM_SETTEXT           = 0x000C
	WM_GETTEXT           = 0x000D
	WM_GETTEXTLENGTH     = 0x000E
	WM_SETFONT           = 0x0030
	WM_SETCURSOR         = 0x0020
	WM_MOUSEMOVE         = 0x0200
	WM_CTLCOLOREDIT      = 0x0133
	WM_POWERBROADCAST    = 0x0218
	WM_WTSSESSION_CHANGE = 0x02B1
	EM_SETPASSWORDCHAR   = 0x00CC
	EM_SETLIMITTEXT      = 0x00C5

	IDOK     = 1
	IDCANCEL = 2

	WTS_SESSION_LOCK = 7
	PBT_APMSUSPEND   = 4

	IDC_HAND    = 32649
	PS_SOLID    = 0
	DT_CALCRECT = 0x0400
)

// go:uintptrescapes: se um argumento for um ponteiro convertido, o Go o mantém
// no heap (sem mover) até a chamada terminar.
//
//go:uintptrescapes
func SendMessage(hwnd, msg, wparam, lparam uintptr) uintptr {
	r, _, _ := pSendMessageW.Call(hwnd, msg, wparam, lparam)
	return r
}

func SetFocus(hwnd uintptr) { pSetFocus.Call(hwnd) }

func GetFocus() uintptr { r, _, _ := pGetFocus.Call(); return r }

func MoveWindow(hwnd uintptr, x, y, w, h int32) {
	pMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
}

// UpdateWindow pinta a janela agora (antes de uma operação demorada).
func UpdateWindow(hwnd uintptr) { pUpdateWindow.Call(hwnd) }

func SetTimer(hwnd, id uintptr, ms uint32) { pSetTimer.Call(hwnd, id, uintptr(ms), 0) }
func KillTimer(hwnd, id uintptr)           { pKillTimer.Call(hwnd, id) }

func SetHandCursor() {
	c, _, _ := pLoadCursorW.Call(0, IDC_HAND)
	pSetCursor.Call(c)
}

func GetDC(hwnd uintptr) uintptr       { r, _, _ := pGetDC.Call(hwnd); return r }
func ReleaseDC(hwnd, hdc uintptr)      { pReleaseDC.Call(hwnd, hdc) }
func SetBkColor(hdc uintptr, c uint32) { pSetBkColor.Call(hdc, uintptr(c)) }

// RoundRect desenha um retângulo arredondado preenchido com uma cor só.
func RoundRect(hdc uintptr, r RECT, radius int32, color uint32) {
	brush := CreateSolidBrush(color)
	pen, _, _ := pCreatePen.Call(PS_SOLID, 1, uintptr(color))
	oldB := SelectObject(hdc, brush)
	oldP := SelectObject(hdc, pen)
	pRoundRect.Call(hdc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), uintptr(radius), uintptr(radius))
	SelectObject(hdc, oldB)
	SelectObject(hdc, oldP)
	DeleteObject(brush)
	DeleteObject(pen)
}

// MeasureText devolve a altura do texto quebrado na largura dada.
func MeasureText(hdc uintptr, text string, width int32, format uint32) int32 {
	r := RECT{Right: width}
	DrawText(hdc, text, &r, format|DT_CALCRECT)
	return r.Height()
}

// GetTextUTF16 lê o texto de um controle. Devolve os caracteres em UTF-16
// para que quem chama possa zerar o buffer depois (é uma senha).
func GetTextUTF16(hwnd uintptr) []uint16 {
	n := SendMessage(hwnd, WM_GETTEXTLENGTH, 0, 0)
	buf := make([]uint16, n+1)
	SendMessage(hwnd, WM_GETTEXT, n+1, uintptr(unsafe.Pointer(&buf[0])))
	return buf[:n]
}

func ClearText(hwnd uintptr) {
	empty := []uint16{0}
	SendMessage(hwnd, WM_SETTEXT, 0, uintptr(unsafe.Pointer(&empty[0])))
}

// RegisterSessionNotification pede o aviso de WM_WTSSESSION_CHANGE
// (ex.: quando o usuário bloqueia o Windows com Win+L).
func RegisterSessionNotification(hwnd uintptr) {
	if pWTSRegisterSessionNf.Find() == nil {
		pWTSRegisterSessionNf.Call(hwnd, 0) // NOTIFY_FOR_THIS_SESSION
	}
}

// RunDialogLoop é o laço de mensagens com navegação de "caixa de diálogo"
// para a janela dada: Tab entre campos, Enter vira IDOK e Esc vira IDCANCEL.
func RunDialogLoop(dialog uintptr) {
	var m MSG
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		// Ctrl+Backspace chega ao campo de texto clássico como o caractere
		// 0x7F, que ele insere (invisível numa senha) em vez de apagar. Aqui
		// ele apaga tudo antes do cursor, como nos campos de senha do Windows.
		if m.Message == WM_CHAR && m.WParam == 0x7F && GetParent(m.Hwnd) == dialog {
			sel := SendMessage(m.Hwnd, EM_GETSEL, 0, 0)
			SendMessage(m.Hwnd, EM_SETSEL, 0, uintptr(HiWord(sel)))
			SendMessage(m.Hwnd, WM_CLEAR, 0, 0)
			continue
		}
		if d, _, _ := pIsDialogMessageW.Call(dialog, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

const (
	WM_CHAR   = 0x0102
	WM_CLEAR  = 0x0303
	EM_GETSEL = 0x00B0
	EM_SETSEL = 0x00B1
)

var pGetParent = user32.NewProc("GetParent")

func GetParent(hwnd uintptr) uintptr { r, _, _ := pGetParent.Call(hwnd); return r }
