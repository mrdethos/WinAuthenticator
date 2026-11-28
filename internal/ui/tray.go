// Package ui é a interface do WinAuthenticator: ícone na bandeja do sistema e
// a janela (painel) que abre colada nele, feitos direto com a API do Windows.
package ui

import (
	"time"

	"golang.org/x/sys/windows"

	"github.com/mrdethos/WinAuthenticator/internal/app"
	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

const (
	ClassName = "WinAuthenticatorPanel"
	trayID    = 1

	msgTray = winapi.WM_APP + 1 // eventos do ícone da bandeja
	MsgShow = winapi.WM_APP + 2 // outra instância pediu para abrir o painel

	cmdOpen = 100
	cmdLock = 101
	cmdQuit = 102

	editID0 = 10 // IDs dos campos de texto

	timerAutoLock   = 1
	autoLockCheckMs = 15_000
)

// Window é o painel + ícone da bandeja.
type Window struct {
	core *app.App

	hwnd           uintptr
	icon           uintptr
	taskbarCreated uint32
	th             theme
	dpi            uint32
	fontTitle      uintptr
	fontBody       uintptr
	inputBrush     uintptr
	edits          [2]uintptr

	elems    []elem
	height   int32
	errMsg   string
	busy     bool
	hover    bool
	lastHide time.Time
}

// Run cria o ícone e o painel e fica processando mensagens até o usuário sair.
// Precisa rodar na thread principal travada (runtime.LockOSThread).
func Run(core *app.App, showAtStart bool) error {
	winapi.SetDpiAwarePerMonitorV2()

	w := &Window{core: core, th: appTheme()}
	inst := winapi.ModuleHandle()
	wc := winapi.WNDCLASSEXW{
		Style:     winapi.CS_DROPSHADOW,
		WndProc:   winapi.NewCallback(w.wndProc),
		Instance:  inst,
		Cursor:    winapi.LoadArrowCursor(),
		ClassName: winapi.Str(ClassName),
	}
	if winapi.RegisterClassEx(&wc) == 0 {
		return windows.GetLastError()
	}
	w.hwnd = winapi.CreateWindowEx(winapi.WS_EX_TOOLWINDOW|winapi.WS_EX_TOPMOST,
		winapi.Str(ClassName), winapi.Str("WinAuthenticator"), winapi.WS_POPUP,
		0, 0, 0, 0, 0, 0, inst)
	if w.hwnd == 0 {
		return windows.GetLastError()
	}
	winapi.SetRoundedCorners(w.hwnd)

	for i := range w.edits {
		w.edits[i] = winapi.CreateWindowEx(0, winapi.Str("EDIT"), nil,
			winapi.WS_CHILD|winapi.WS_TABSTOP|winapi.ES_PASSWORD|winapi.ES_AUTOHSCROLL,
			0, 0, 0, 0, w.hwnd, uintptr(editID0+i), inst)
		winapi.SendMessage(w.edits[i], winapi.EM_SETPASSWORDCHAR, '●', 0)
		winapi.SendMessage(w.edits[i], winapi.EM_SETLIMITTEXT, 256, 0)
	}
	w.setDPI(winapi.SystemDPI())
	w.setTheme(appTheme())

	// O Explorer avisa com esta mensagem quando a barra de tarefas é recriada
	// (ex.: Explorer reiniciado); aí o ícone precisa ser adicionado de novo.
	w.taskbarCreated = winapi.RegisterWindowMessage("TaskbarCreated")
	w.addTrayIcon()

	winapi.RegisterSessionNotification(w.hwnd) // aviso de Win+L
	winapi.SetTimer(w.hwnd, timerAutoLock, autoLockCheckMs)

	if showAtStart {
		w.show()
	}
	winapi.RunDialogLoop(w.hwnd)
	return nil
}

func (w *Window) wndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	switch msg {
	case msgTray:
		switch winapi.LoWord(lparam) {
		case winapi.NIN_SELECT, winapi.NIN_KEYSELECT: // clique esquerdo / Enter no ícone
			w.toggle()
		case winapi.WM_CONTEXTMENU: // clique direito / Shift+F10
			w.showMenu(winapi.GetXParam(wparam), winapi.GetYParam(wparam))
		}
		return 0

	case MsgShow:
		w.show()
		return 0

	case winapi.WM_ACTIVATE:
		if winapi.LoWord(wparam) == winapi.WA_INACTIVE {
			// Fecha ao clicar fora, como o popover "transient" do macOS.
			if winapi.IsWindowVisible(hwnd) && !w.busy {
				w.hide()
			}
		} else {
			w.focusFirstEdit()
		}
		return 0

	case winapi.WM_COMMAND:
		switch id := winapi.LoWord(wparam); {
		case id == winapi.IDOK: // Enter
			w.submit()
		case id == winapi.IDCANCEL: // Esc
			w.hide()
		case id >= editID0 && id < editID0+uint16(len(w.edits)):
			w.core.Touch() // digitando
		}
		return 0

	case winapi.WM_KEYDOWN:
		if wparam == winapi.VK_ESCAPE {
			w.hide()
		}
		return 0

	case winapi.WM_MOUSEMOVE:
		w.core.Touch()
		w.hover = w.buttonAt(winapi.GetXParam(lparam), winapi.GetYParam(lparam))
		return 0

	case winapi.WM_SETCURSOR:
		if wparam == hwnd && w.hover {
			winapi.SetHandCursor()
			return 1
		}

	case winapi.WM_LBUTTONUP:
		w.core.Touch()
		if w.buttonAt(winapi.GetXParam(lparam), winapi.GetYParam(lparam)) {
			w.submit()
		}
		return 0

	case winapi.WM_CTLCOLOREDIT:
		winapi.SetTextColor(wparam, w.th.text)
		winapi.SetBkColor(wparam, w.th.inputBg)
		return w.inputBrush

	case winapi.WM_TIMER:
		if wparam == timerAutoLock && w.core.CheckAutoLock() {
			w.refresh()
		}
		return 0

	case winapi.WM_WTSSESSION_CHANGE:
		if wparam == winapi.WTS_SESSION_LOCK {
			w.lock()
		}
		return 0

	case winapi.WM_POWERBROADCAST:
		if wparam == winapi.PBT_APMSUSPEND {
			w.lock()
		}
		return 1

	case winapi.WM_ERASEBKGND:
		return 1 // o WM_PAINT pinta tudo; evita piscar

	case winapi.WM_PAINT:
		w.paint(hwnd)
		return 0

	case winapi.WM_SETTINGCHANGE:
		if winapi.StringAt(lparam) == "ImmersiveColorSet" {
			w.setTheme(appTheme())
			w.updateTrayIcon()
			winapi.InvalidateRect(hwnd)
		}
		return 0

	case winapi.WM_DPICHANGED:
		w.setDPI(uint32(winapi.LoWord(wparam)))
		w.refresh()
		return 0

	case winapi.WM_DESTROY:
		w.core.Lock()
		w.removeTrayIcon()
		winapi.PostQuitMessage(0)
		return 0
	}

	if w.taskbarCreated != 0 && uint32(msg) == w.taskbarCreated {
		w.addTrayIcon()
		return 0
	}
	return winapi.DefWindowProc(hwnd, msg, wparam, lparam)
}

func (w *Window) lock() {
	w.core.Lock()
	w.errMsg = ""
	w.refresh()
}

// --- Ícone da bandeja ---

func (w *Window) makeIcon() uintptr {
	dpi := winapi.SystemDPI()
	size := winapi.SmallIconSize(dpi)
	var c byte = 0xFF // branco na barra escura (padrão do Windows 10)
	if taskbarIsLight() {
		c = 0x00
	}
	return winapi.CreateIconFromBGRA(lockIconBGRA(size, c, c, c), size)
}

func (w *Window) trayData() winapi.NOTIFYICONDATAW {
	nid := winapi.NOTIFYICONDATAW{
		Wnd:             w.hwnd,
		ID:              trayID,
		Flags:           winapi.NIF_MESSAGE | winapi.NIF_ICON | winapi.NIF_TIP | winapi.NIF_SHOWTIP,
		CallbackMessage: msgTray,
		Icon:            w.icon,
	}
	tip, _ := windows.UTF16FromString("WinAuthenticator")
	copy(nid.Tip[:], tip)
	return nid
}

func (w *Window) addTrayIcon() {
	if w.icon == 0 {
		w.icon = w.makeIcon()
	}
	nid := w.trayData()
	winapi.ShellNotifyIcon(winapi.NIM_DELETE, &nid) // caso já exista (TaskbarCreated)
	nid = w.trayData()
	if winapi.ShellNotifyIcon(winapi.NIM_ADD, &nid) {
		nid.Version = winapi.NOTIFYICON_VERSION_4
		winapi.ShellNotifyIcon(winapi.NIM_SETVERSION, &nid)
	}
}

func (w *Window) updateTrayIcon() {
	old := w.icon
	w.icon = w.makeIcon()
	nid := w.trayData()
	nid.Flags = winapi.NIF_ICON
	winapi.ShellNotifyIcon(winapi.NIM_MODIFY, &nid)
	if old != 0 {
		winapi.DestroyIcon(old)
	}
}

func (w *Window) removeTrayIcon() {
	nid := w.trayData()
	winapi.ShellNotifyIcon(winapi.NIM_DELETE, &nid)
	if w.icon != 0 {
		winapi.DestroyIcon(w.icon)
		w.icon = 0
	}
}

func (w *Window) showMenu(x, y int32) {
	m := winapi.CreatePopupMenu()
	defer winapi.DestroyMenu(m)
	winapi.AppendMenu(m, winapi.MF_STRING|winapi.MF_GRAYED, 0, "WinAuthenticator")
	winapi.AppendMenu(m, winapi.MF_SEPARATOR, 0, "")
	winapi.AppendMenu(m, winapi.MF_STRING, cmdOpen, "Abrir")
	if w.core.State() == app.Unlocked {
		winapi.AppendMenu(m, winapi.MF_STRING, cmdLock, "Bloquear agora")
	}
	winapi.AppendMenu(m, winapi.MF_SEPARATOR, 0, "")
	winapi.AppendMenu(m, winapi.MF_STRING, cmdQuit, "Sair do WinAuthenticator")

	// Sem isto o menu não fecha ao clicar fora (comportamento documentado do Windows).
	winapi.SetForegroundWindow(w.hwnd)
	id := winapi.TrackPopupMenu(m, x, y, w.hwnd)
	winapi.PostMessage(w.hwnd, winapi.WM_NULL, 0, 0)

	switch id {
	case cmdOpen:
		w.show()
	case cmdLock:
		w.lock()
	case cmdQuit:
		winapi.DestroyWindow(w.hwnd)
	}
}

// --- Posição do painel ---

func (w *Window) toggle() {
	if winapi.IsWindowVisible(w.hwnd) {
		w.hide()
		return
	}
	// Clicar no ícone com o painel aberto primeiro tira o foco do painel
	// (que fecha) e só depois chega o clique. Sem esta checagem ele reabriria.
	if time.Since(w.lastHide) < 300*time.Millisecond {
		return
	}
	w.show()
}

func (w *Window) hide() {
	winapi.ShowWindow(w.hwnd, winapi.SW_HIDE)
	w.clearEdits()
	w.errMsg = ""
	w.lastHide = time.Now()
}

// refresh refaz o layout se o painel estiver aberto (ex.: mudou de tela).
func (w *Window) refresh() {
	if winapi.IsWindowVisible(w.hwnd) {
		w.show()
	}
}

func (w *Window) show() {
	w.core.Touch()
	anchor, ok := winapi.NotifyIconRect(w.hwnd, trayID)
	if !ok {
		p := winapi.GetCursorPos()
		anchor = winapi.RECT{Left: p.X, Top: p.Y, Right: p.X + 1, Bottom: p.Y + 1}
	}
	center := winapi.POINT{X: (anchor.Left + anchor.Right) / 2, Y: (anchor.Top + anchor.Bottom) / 2}
	mon := winapi.MonitorFromPoint(center)
	mi := winapi.GetMonitorInfo(mon)
	if dpi := winapi.MonitorDPI(mon); dpi != w.dpi {
		w.setDPI(dpi)
	}

	hdc := winapi.GetDC(w.hwnd)
	w.layout(hdc)
	winapi.ReleaseDC(w.hwnd, hdc)

	width, height, m := w.px(panelW), w.height, w.px(margin)
	x, y := placePanel(anchor, center, mi.Work, mi.Monitor, width, height, m)

	winapi.SetWindowPos(w.hwnd, winapi.HWND_TOPMOST, x, y, width, height, winapi.SWP_SHOWWINDOW)
	winapi.SetForegroundWindow(w.hwnd)
	winapi.InvalidateRect(w.hwnd)
	w.focusFirstEdit()
}

// placePanel posiciona o painel colado na barra de tarefas, perto do ícone,
// em qualquer lado da tela em que a barra estiver.
func placePanel(anchor winapi.RECT, c winapi.POINT, work, full winapi.RECT, w, h, m int32) (x, y int32) {
	switch {
	case work.Bottom < full.Bottom: // barra embaixo (padrão)
		x, y = c.X-w/2, work.Bottom-h-m
	case work.Top > full.Top: // barra em cima
		x, y = c.X-w/2, work.Top+m
	case work.Left > full.Left: // barra à esquerda
		x, y = work.Left+m, c.Y-h/2
	case work.Right < full.Right: // barra à direita
		x, y = work.Right-w-m, c.Y-h/2
	default: // barra que se oculta automaticamente: acima do ícone
		x, y = c.X-w/2, anchor.Top-h-m
	}
	x = clamp(x, work.Left+m, work.Right-w-m)
	y = clamp(y, work.Top+m, work.Bottom-h-m)
	return x, y
}

func clamp(v, lo, hi int32) int32 {
	if hi < lo {
		return lo
	}
	return max(lo, min(v, hi))
}
