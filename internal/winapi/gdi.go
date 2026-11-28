package winapi

import (
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	comdlg32 = windows.NewLazySystemDLL("comdlg32.dll")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pSaveDC                 = gdi32.NewProc("SaveDC")
	pRestoreDC              = gdi32.NewProc("RestoreDC")
	pIntersectClipRect      = gdi32.NewProc("IntersectClipRect")
	pEllipse                = gdi32.NewProc("Ellipse")
	pGetStockObject         = gdi32.NewProc("GetStockObject")
	pClientToScreen         = user32.NewProc("ClientToScreen")
	pTrackMouseEvent        = user32.NewProc("TrackMouseEvent")
	pGetOpenFileNameW       = comdlg32.NewProc("GetOpenFileNameW")
)

const (
	WS_CLIPCHILDREN = 0x02000000
	WM_MOUSEWHEEL   = 0x020A
	WM_MOUSELEAVE   = 0x02A3

	DT_RIGHT        = 0x0002
	DT_END_ELLIPSIS = 0x8000

	srcCopy   = 0x00CC0020
	nullBrush = 5
	tmeLeave  = 0x0002
)

// BufferedPaint desenha numa imagem em memória e copia para a tela de uma
// vez, para o painel não piscar ao atualizar os códigos a cada segundo.
func BufferedPaint(hdc uintptr, w, h int32, draw func(mem uintptr)) {
	mem, _, _ := pCreateCompatibleDC.Call(hdc)
	bmp, _, _ := pCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	old := SelectObject(mem, bmp)
	draw(mem)
	pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, srcCopy)
	SelectObject(mem, old)
	DeleteObject(bmp)
	pDeleteDC.Call(mem)
}

// WithClip limita o desenho a um retângulo (a área rolável da lista).
func WithClip(hdc uintptr, r RECT, draw func()) {
	saved, _, _ := pSaveDC.Call(hdc)
	pIntersectClipRect.Call(hdc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom))
	draw()
	pRestoreDC.Call(hdc, saved)
}

// CircleOutline desenha só o contorno de um círculo.
func CircleOutline(hdc uintptr, r RECT, color uint32, width int32) {
	pen, _, _ := pCreatePen.Call(PS_SOLID, uintptr(width), uintptr(color))
	brush, _, _ := pGetStockObject.Call(nullBrush)
	oldP := SelectObject(hdc, pen)
	oldB := SelectObject(hdc, brush)
	pEllipse.Call(hdc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom))
	SelectObject(hdc, oldP)
	SelectObject(hdc, oldB)
	DeleteObject(pen)
}

// MeasureWidth devolve a largura de um texto de uma linha.
func MeasureWidth(hdc uintptr, text string) int32 {
	r := RECT{Right: 10000}
	DrawText(hdc, text, &r, DT_SINGLELINE|DT_NOPREFIX|DT_CALCRECT)
	return r.Width()
}

func ClientToScreen(hwnd uintptr, p POINT) POINT {
	pClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&p)))
	return p
}

// TrackMouseLeave pede um WM_MOUSELEAVE quando o mouse sair da janela.
func TrackMouseLeave(hwnd uintptr) {
	tme := struct {
		Size      uint32
		Flags     uint32
		Track     uintptr
		HoverTime uint32
	}{Flags: tmeLeave, Track: hwnd}
	tme.Size = uint32(unsafe.Sizeof(tme))
	pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
}

type OPENFILENAMEW struct {
	StructSize    uint32
	Owner         uintptr
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	FnHook        uintptr
	TemplateName  *uint16
	reserved      uintptr
	reserved2     uint32
	FlagsEx       uint32
}

// OpenFileDialog mostra o "Abrir arquivo" do Windows. filters alterna nome e
// padrão, ex.: {"Imagens", "*.png;*.jpg", "Todos", "*.*"}.
func OpenFileDialog(owner uintptr, title string, filters []string) (string, bool) {
	var f []uint16
	for _, s := range filters {
		f = append(f, utf16.Encode([]rune(s))...)
		f = append(f, 0)
	}
	f = append(f, 0)
	file := make([]uint16, 1024)

	ofn := OPENFILENAMEW{
		Owner:   owner,
		Filter:  &f[0],
		File:    &file[0],
		MaxFile: uint32(len(file)),
		Title:   Str(title),
		// OFN_HIDEREADONLY | OFN_NOCHANGEDIR | OFN_PATHMUSTEXIST | OFN_FILEMUSTEXIST | OFN_EXPLORER
		Flags: 0x4 | 0x8 | 0x800 | 0x1000 | 0x80000,
	}
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	if r, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
		return "", false
	}
	return windows.UTF16ToString(file), true
}
