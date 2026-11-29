// Package winapi expõe as funções do Windows (user32, gdi32, shell32...) que o
// app usa. São chamadas diretas às DLLs do sistema, sem bibliotecas no meio.
//
// Convenção: cada função devolve o valor de retorno cru da API (handle,
// BOOL...). Quem chama decide o que é erro.
package winapi

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")

	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pIsWindowVisible               = user32.NewProc("IsWindowVisible")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pFindWindowW                   = user32.NewProc("FindWindowW")
	pBeginPaint                    = user32.NewProc("BeginPaint")
	pEndPaint                      = user32.NewProc("EndPaint")
	pInvalidateRect                = user32.NewProc("InvalidateRect")
	pFillRect                      = user32.NewProc("FillRect")
	pDrawTextW                     = user32.NewProc("DrawTextW")
	pGetClientRect                 = user32.NewProc("GetClientRect")
	pCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	pAppendMenuW                   = user32.NewProc("AppendMenuW")
	pTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                   = user32.NewProc("DestroyMenu")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	pRegisterWindowMessageW        = user32.NewProc("RegisterWindowMessageW")
	pCreateIconIndirect            = user32.NewProc("CreateIconIndirect")
	pDestroyIcon                   = user32.NewProc("DestroyIcon")
	pGetSystemMetricsForDpi        = user32.NewProc("GetSystemMetricsForDpi")
	pGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")

	pCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	pDeleteObject     = gdi32.NewProc("DeleteObject")
	pSelectObject     = gdi32.NewProc("SelectObject")
	pSetTextColor     = gdi32.NewProc("SetTextColor")
	pSetBkMode        = gdi32.NewProc("SetBkMode")
	pCreateFontW      = gdi32.NewProc("CreateFontW")
	pCreateDIBSection = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap     = gdi32.NewProc("CreateBitmap")
	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	pShellNotifyRect  = shell32.NewProc("Shell_NotifyIconGetRect")
	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	pDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")
	pGetDpiForMonitor = shcore.NewProc("GetDpiForMonitor")
)

// Mensagens e constantes usadas pelo app.
const (
	WM_DESTROY       = 0x0002
	WM_ACTIVATE      = 0x0006
	WM_CLOSE         = 0x0010
	WM_PAINT         = 0x000F
	WM_ERASEBKGND    = 0x0014
	WM_SETTINGCHANGE = 0x001A
	WM_NULL          = 0x0000
	WM_CONTEXTMENU   = 0x007B
	WM_KEYDOWN       = 0x0100
	WM_COMMAND       = 0x0111
	WM_TIMER         = 0x0113
	WM_LBUTTONUP     = 0x0202
	WM_RBUTTONUP     = 0x0205
	WM_DPICHANGED    = 0x02E0
	WM_USER          = 0x0400
	WM_APP           = 0x8000

	WA_INACTIVE = 0
	VK_ESCAPE   = 0x1B

	NIN_SELECT    = WM_USER + 0
	NIN_KEYSELECT = WM_USER + 1

	WS_POPUP         = 0x80000000
	WS_EX_TOPMOST    = 0x00000008
	WS_EX_TOOLWINDOW = 0x00000080
	CS_DROPSHADOW    = 0x00020000

	SW_HIDE        = 0
	SW_SHOW        = 5
	SWP_SHOWWINDOW = 0x0040
	HWND_TOPMOST   = ^uintptr(0) // (HWND)-1

	MF_STRING       = 0x0000
	MF_GRAYED       = 0x0001
	MF_CHECKED      = 0x0008
	MF_SEPARATOR    = 0x0800
	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100

	NIM_ADD              = 0
	NIM_MODIFY           = 1
	NIM_DELETE           = 2
	NIM_SETVERSION       = 4
	NIF_MESSAGE          = 0x01
	NIF_ICON             = 0x02
	NIF_TIP              = 0x04
	NIF_SHOWTIP          = 0x80
	NOTIFYICON_VERSION_4 = 4

	MONITOR_DEFAULTTONEAREST = 2
	MDT_EFFECTIVE_DPI        = 0
	SM_CXSMICON              = 49

	IDC_ARROW = 32512

	DWMWA_WINDOW_CORNER_PREFERENCE = 33
	DWMWCP_ROUND                   = 2

	DT_CENTER     = 0x0001
	DT_VCENTER    = 0x0004
	DT_WORDBREAK  = 0x0010
	DT_SINGLELINE = 0x0020
	DT_NOPREFIX   = 0x0800

	TRANSPARENT       = 1
	FW_NORMAL         = 400
	FW_SEMIBOLD       = 600
	DEFAULT_CHARSET   = 1
	CLEARTYPE_QUALITY = 5
)

// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (HANDLE)-4
const dpiPerMonitorV2 = ^uintptr(3)

type POINT struct{ X, Y int32 }

type RECT struct{ Left, Top, Right, Bottom int32 }

func (r RECT) Width() int32  { return r.Right - r.Left }
func (r RECT) Height() int32 { return r.Bottom - r.Top }

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
	private uint32
}

type WNDCLASSEXW struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type PAINTSTRUCT struct {
	Hdc       uintptr
	Erase     int32
	RcPaint   RECT
	Restore   int32
	IncUpdate int32
	reserved  [32]byte
}

type MONITORINFO struct {
	Size    uint32
	Monitor RECT
	Work    RECT
	Flags   uint32
}

type NOTIFYICONDATAW struct {
	Size            uint32
	Wnd             uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GuidItem        windows.GUID
	BalloonIcon     uintptr
}

type NOTIFYICONIDENTIFIER struct {
	Size     uint32
	Wnd      uintptr
	ID       uint32
	GuidItem windows.GUID
}

type BITMAPINFOHEADER struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type ICONINFO struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

// Str converte uma string Go para UTF-16 (o formato de texto do Windows).
func Str(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func RGB(r, g, b byte) uint32 { return uint32(r) | uint32(g)<<8 | uint32(b)<<16 }

func LoWord(v uintptr) uint16 { return uint16(v) }
func HiWord(v uintptr) uint16 { return uint16(v >> 16) }

// GetXLParam/GetYLParam extraem coordenadas com sinal (multimonitor pode ser negativo).
func GetXParam(v uintptr) int32 { return int32(int16(v)) }
func GetYParam(v uintptr) int32 { return int32(int16(v >> 16)) }

// NewCallback converte uma função Go numa WndProc que o Windows consegue chamar.
func NewCallback(fn func(hwnd, msg, wparam, lparam uintptr) uintptr) uintptr {
	return syscall.NewCallback(fn)
}

func ModuleHandle() uintptr { r, _, _ := pGetModuleHandleW.Call(0); return r }

func SetDpiAwarePerMonitorV2() bool {
	if pSetProcessDpiAwarenessContext.Find() != nil {
		return false
	}
	r, _, _ := pSetProcessDpiAwarenessContext.Call(dpiPerMonitorV2)
	return r != 0
}

func RegisterClassEx(wc *WNDCLASSEXW) uint16 {
	wc.Size = uint32(unsafe.Sizeof(*wc))
	r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(wc)))
	return uint16(r)
}

func CreateWindowEx(exStyle uint32, class, title *uint16, style uint32, x, y, w, h int32, parent, menu, inst uintptr) uintptr {
	r, _, _ := pCreateWindowExW.Call(uintptr(exStyle), uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, menu, inst, 0)
	return r
}

func DestroyWindow(hwnd uintptr) { pDestroyWindow.Call(hwnd) }

func DefWindowProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

// RunMessageLoop processa mensagens até PostQuitMessage.
func RunMessageLoop() {
	var m MSG
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func PostQuitMessage(code int)                      { pPostQuitMessage.Call(uintptr(code)) }
func PostMessage(hwnd, msg, wparam, lparam uintptr) { pPostMessageW.Call(hwnd, msg, wparam, lparam) }
func ShowWindow(hwnd uintptr, cmd int)              { pShowWindow.Call(hwnd, uintptr(cmd)) }
func SetForegroundWindow(hwnd uintptr)              { pSetForegroundWindow.Call(hwnd) }

func IsWindowVisible(hwnd uintptr) bool {
	r, _, _ := pIsWindowVisible.Call(hwnd)
	return r != 0
}

func SetWindowPos(hwnd, after uintptr, x, y, w, h int32, flags uint32) {
	pSetWindowPos.Call(hwnd, after, uintptr(x), uintptr(y), uintptr(w), uintptr(h), uintptr(flags))
}

func FindWindow(class string) uintptr {
	r, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(Str(class))), 0)
	return r
}

func GetCursorPos() POINT {
	var p POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

func GetClientRect(hwnd uintptr) RECT {
	var r RECT
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func BeginPaint(hwnd uintptr, ps *PAINTSTRUCT) uintptr {
	r, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(ps)))
	return r
}

func EndPaint(hwnd uintptr, ps *PAINTSTRUCT) { pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(ps))) }

func InvalidateRect(hwnd uintptr) { pInvalidateRect.Call(hwnd, 0, 1) }

func FillRect(hdc uintptr, r *RECT, brush uintptr) {
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(r)), brush)
}

func DrawText(hdc uintptr, text string, r *RECT, format uint32) {
	s, _ := windows.UTF16FromString(text)
	pDrawTextW.Call(hdc, uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)-1), uintptr(unsafe.Pointer(r)), uintptr(format))
}

func CreatePopupMenu() uintptr { r, _, _ := pCreatePopupMenu.Call(); return r }

func AppendMenu(menu uintptr, flags uint32, id uintptr, text string) {
	var t uintptr
	if text != "" {
		t = uintptr(unsafe.Pointer(Str(text)))
	}
	pAppendMenuW.Call(menu, uintptr(flags), id, t)
}

// TrackPopupMenu mostra o menu e devolve o ID escolhido (0 se cancelado).
func TrackPopupMenu(menu uintptr, x, y int32, hwnd uintptr) uintptr {
	r, _, _ := pTrackPopupMenu.Call(menu, TPM_RIGHTBUTTON|TPM_RETURNCMD, uintptr(x), uintptr(y), 0, hwnd, 0)
	return r
}

func DestroyMenu(menu uintptr) { pDestroyMenu.Call(menu) }

func LoadArrowCursor() uintptr { r, _, _ := pLoadCursorW.Call(0, IDC_ARROW); return r }

func MonitorFromPoint(p POINT) uintptr {
	r, _, _ := pMonitorFromPoint.Call(uintptr(uint32(p.X))|uintptr(uint32(p.Y))<<32, MONITOR_DEFAULTTONEAREST)
	return r
}

func GetMonitorInfo(mon uintptr) MONITORINFO {
	mi := MONITORINFO{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	return mi
}

// MonitorDPI devolve o DPI efetivo do monitor (96 = 100% de escala).
func MonitorDPI(mon uintptr) uint32 {
	var x, y uint32
	if pGetDpiForMonitor.Find() == nil {
		if r, _, _ := pGetDpiForMonitor.Call(mon, MDT_EFFECTIVE_DPI, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y))); r == 0 && x != 0 {
			return x
		}
	}
	return SystemDPI()
}

func SystemDPI() uint32 {
	if pGetDpiForSystem.Find() == nil {
		if r, _, _ := pGetDpiForSystem.Call(); r != 0 {
			return uint32(r)
		}
	}
	return 96
}

func SmallIconSize(dpi uint32) int {
	if pGetSystemMetricsForDpi.Find() == nil {
		if r, _, _ := pGetSystemMetricsForDpi.Call(SM_CXSMICON, uintptr(dpi)); r != 0 {
			return int(r)
		}
	}
	return 16 * int(dpi) / 96
}

func RegisterWindowMessage(name string) uint32 {
	r, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(Str(name))))
	return uint32(r)
}

// SetRoundedCorners pede cantos arredondados (só tem efeito no Windows 11).
func SetRoundedCorners(hwnd uintptr) {
	if pDwmSetWindowAttr.Find() != nil {
		return
	}
	v := uint32(DWMWCP_ROUND)
	pDwmSetWindowAttr.Call(hwnd, DWMWA_WINDOW_CORNER_PREFERENCE, uintptr(unsafe.Pointer(&v)), 4)
}

func CreateSolidBrush(color uint32) uintptr {
	r, _, _ := pCreateSolidBrush.Call(uintptr(color))
	return r
}
func DeleteObject(obj uintptr)              { pDeleteObject.Call(obj) }
func SelectObject(hdc, obj uintptr) uintptr { r, _, _ := pSelectObject.Call(hdc, obj); return r }
func SetTextColor(hdc uintptr, c uint32)    { pSetTextColor.Call(hdc, uintptr(c)) }
func SetBkModeTransparent(hdc uintptr)      { pSetBkMode.Call(hdc, TRANSPARENT) }

// CreateFont cria uma fonte com altura em pixels.
func CreateFont(heightPx int32, weight int32, face string) uintptr {
	r, _, _ := pCreateFontW.Call(uintptr(-heightPx), 0, 0, 0, uintptr(weight), 0, 0, 0,
		DEFAULT_CHARSET, 0, 0, CLEARTYPE_QUALITY, 0, uintptr(unsafe.Pointer(Str(face))))
	return r
}

// CreateIconFromBGRA cria um HICON a partir de pixels BGRA (alfa não pré-multiplicado).
func CreateIconFromBGRA(pixels []byte, size int) uintptr {
	bih := BITMAPINFOHEADER{
		Width: int32(size), Height: -int32(size), // negativo = linhas de cima para baixo
		Planes: 1, BitCount: 32,
	}
	bih.Size = uint32(unsafe.Sizeof(bih))
	var bits unsafe.Pointer
	color, _, _ := pCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bih)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if color == 0 {
		return 0
	}
	copy(unsafe.Slice((*byte)(bits), len(pixels)), pixels)

	maskBits := make([]byte, ((size+15)/16)*2*size)
	mask, _, _ := pCreateBitmap.Call(uintptr(size), uintptr(size), 1, 1, uintptr(unsafe.Pointer(&maskBits[0])))

	ii := ICONINFO{FIcon: 1, HbmMask: mask, HbmColor: color}
	icon, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	DeleteObject(color)
	DeleteObject(mask)
	return icon
}

func DestroyIcon(icon uintptr) { pDestroyIcon.Call(icon) }

func ShellNotifyIcon(msg uint32, nid *NOTIFYICONDATAW) bool {
	nid.Size = uint32(unsafe.Sizeof(*nid))
	r, _, _ := pShellNotifyIconW.Call(uintptr(msg), uintptr(unsafe.Pointer(nid)))
	return r != 0
}

// NotifyIconRect devolve onde o ícone está na tela.
func NotifyIconRect(hwnd uintptr, id uint32) (RECT, bool) {
	nii := NOTIFYICONIDENTIFIER{Wnd: hwnd, ID: id}
	nii.Size = uint32(unsafe.Sizeof(nii))
	var r RECT
	res, _, _ := pShellNotifyRect.Call(uintptr(unsafe.Pointer(&nii)), uintptr(unsafe.Pointer(&r)))
	// S_OK (0) ou S_FALSE (1, ícone escondido no overflow "^": o retângulo é o da setinha).
	return r, int32(res) >= 0 && r.Right > r.Left
}

var (
	pAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	pMessageBoxW              = user32.NewProc("MessageBoxW")
)

// AllowSetForegroundWindow deixa outro processo (a instância já aberta)
// trazer a janela dele para a frente.
func AllowSetForegroundWindow() { pAllowSetForegroundWindow.Call(^uintptr(0)) } // ASFW_ANY

// ShowError mostra uma caixa de erro (o app não tem console para imprimir).
func ShowError(title, text string) {
	const mbIconError = 0x10
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(Str(text))), uintptr(unsafe.Pointer(Str(title))), mbIconError)
}

// StringAt lê uma string UTF-16 cujo endereço veio num parâmetro de mensagem
// (ex.: o lParam do WM_SETTINGCHANGE). O endereço pertence ao Windows e é
// válido durante o tratamento da mensagem.
func StringAt(addr uintptr) string {
	if addr == 0 {
		return ""
	}
	p := *(**uint16)(unsafe.Pointer(&addr))
	return windows.UTF16PtrToString(p)
}
