// Package ui é a interface do WinAuthenticator: ícone na bandeja do sistema e
// a janela (painel) que abre colada nele, feitos direto com a API do Windows.
package ui

import (
	"time"

	"golang.org/x/sys/windows"

	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

const (
	ClassName = "WinAuthenticatorPanel"
	trayID    = 1

	msgTray = winapi.WM_APP + 1 // eventos do ícone da bandeja
	MsgShow = winapi.WM_APP + 2 // outra instância pediu para abrir o painel

	cmdOpen = 100
	cmdQuit = 101

	// Tamanho do painel em pixels "lógicos" (100% de escala).
	panelW = 320
	panelH = 200
	margin = 12
)

type App struct {
	hwnd           uintptr
	icon           uintptr
	taskbarCreated uint32
	th             theme
	dpi            uint32
	fontTitle      uintptr
	fontBody       uintptr
	lastHide       time.Time
}

// Run cria o ícone e o painel e fica processando mensagens até o usuário sair.
// Precisa rodar na thread principal travada (runtime.LockOSThread).
func Run(showAtStart bool) error {
	winapi.SetDpiAwarePerMonitorV2()

	a := &App{th: appTheme()}
	inst := winapi.ModuleHandle()
	wc := winapi.WNDCLASSEXW{
		Style:     winapi.CS_DROPSHADOW,
		WndProc:   winapi.NewCallback(a.wndProc),
		Instance:  inst,
		Cursor:    winapi.LoadArrowCursor(),
		ClassName: winapi.Str(ClassName),
	}
	if winapi.RegisterClassEx(&wc) == 0 {
		return windows.GetLastError()
	}
	a.hwnd = winapi.CreateWindowEx(winapi.WS_EX_TOOLWINDOW|winapi.WS_EX_TOPMOST,
		winapi.Str(ClassName), winapi.Str("WinAuthenticator"), winapi.WS_POPUP,
		0, 0, 0, 0, 0, 0, inst)
	if a.hwnd == 0 {
		return windows.GetLastError()
	}
	winapi.SetRoundedCorners(a.hwnd)
	a.setDPI(winapi.SystemDPI())

	// O Explorer avisa com esta mensagem quando a barra de tarefas é recriada
	// (ex.: Explorer reiniciado); aí o ícone precisa ser adicionado de novo.
	a.taskbarCreated = winapi.RegisterWindowMessage("TaskbarCreated")
	a.addTrayIcon()

	if showAtStart {
		a.show()
	}
	winapi.RunMessageLoop()
	return nil
}

func (a *App) wndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	switch msg {
	case msgTray:
		switch winapi.LoWord(lparam) {
		case winapi.NIN_SELECT, winapi.NIN_KEYSELECT: // clique esquerdo / Enter no ícone
			a.toggle()
		case winapi.WM_CONTEXTMENU: // clique direito / Shift+F10
			a.showMenu(winapi.GetXParam(wparam), winapi.GetYParam(wparam))
		}
		return 0

	case MsgShow:
		a.show()
		return 0

	case winapi.WM_ACTIVATE:
		// Fecha ao clicar fora, como o popover "transient" do macOS.
		if winapi.LoWord(wparam) == winapi.WA_INACTIVE && winapi.IsWindowVisible(hwnd) {
			a.hide()
		}
		return 0

	case winapi.WM_KEYDOWN:
		if wparam == winapi.VK_ESCAPE {
			a.hide()
		}
		return 0

	case winapi.WM_ERASEBKGND:
		return 1 // o WM_PAINT pinta tudo; evita piscar

	case winapi.WM_PAINT:
		a.paint(hwnd)
		return 0

	case winapi.WM_SETTINGCHANGE:
		if winapi.StringAt(lparam) == "ImmersiveColorSet" {
			a.th = appTheme()
			a.updateTrayIcon()
			winapi.InvalidateRect(hwnd)
		}
		return 0

	case winapi.WM_DPICHANGED:
		a.setDPI(uint32(winapi.LoWord(wparam)))
		winapi.InvalidateRect(hwnd)
		return 0

	case winapi.WM_DESTROY:
		a.removeTrayIcon()
		winapi.PostQuitMessage(0)
		return 0
	}

	if a.taskbarCreated != 0 && uint32(msg) == a.taskbarCreated {
		a.addTrayIcon()
		return 0
	}
	return winapi.DefWindowProc(hwnd, msg, wparam, lparam)
}

// --- Ícone da bandeja ---

func (a *App) makeIcon() uintptr {
	dpi := winapi.SystemDPI()
	size := winapi.SmallIconSize(dpi)
	var c byte = 0xFF // branco na barra escura (padrão do Windows 10)
	if taskbarIsLight() {
		c = 0x00
	}
	return winapi.CreateIconFromBGRA(lockIconBGRA(size, c, c, c), size)
}

func (a *App) trayData() winapi.NOTIFYICONDATAW {
	nid := winapi.NOTIFYICONDATAW{
		Wnd:             a.hwnd,
		ID:              trayID,
		Flags:           winapi.NIF_MESSAGE | winapi.NIF_ICON | winapi.NIF_TIP | winapi.NIF_SHOWTIP,
		CallbackMessage: msgTray,
		Icon:            a.icon,
	}
	tip, _ := windows.UTF16FromString("WinAuthenticator")
	copy(nid.Tip[:], tip)
	return nid
}

func (a *App) addTrayIcon() {
	if a.icon == 0 {
		a.icon = a.makeIcon()
	}
	nid := a.trayData()
	winapi.ShellNotifyIcon(winapi.NIM_DELETE, &nid) // caso já exista (TaskbarCreated)
	nid = a.trayData()
	if winapi.ShellNotifyIcon(winapi.NIM_ADD, &nid) {
		nid.Version = winapi.NOTIFYICON_VERSION_4
		winapi.ShellNotifyIcon(winapi.NIM_SETVERSION, &nid)
	}
}

func (a *App) updateTrayIcon() {
	old := a.icon
	a.icon = a.makeIcon()
	nid := a.trayData()
	nid.Flags = winapi.NIF_ICON
	winapi.ShellNotifyIcon(winapi.NIM_MODIFY, &nid)
	if old != 0 {
		winapi.DestroyIcon(old)
	}
}

func (a *App) removeTrayIcon() {
	nid := a.trayData()
	winapi.ShellNotifyIcon(winapi.NIM_DELETE, &nid)
	if a.icon != 0 {
		winapi.DestroyIcon(a.icon)
		a.icon = 0
	}
}

func (a *App) showMenu(x, y int32) {
	m := winapi.CreatePopupMenu()
	defer winapi.DestroyMenu(m)
	winapi.AppendMenu(m, winapi.MF_STRING|winapi.MF_GRAYED, 0, "WinAuthenticator")
	winapi.AppendMenu(m, winapi.MF_SEPARATOR, 0, "")
	winapi.AppendMenu(m, winapi.MF_STRING, cmdOpen, "Abrir")
	winapi.AppendMenu(m, winapi.MF_STRING, cmdQuit, "Sair do WinAuthenticator")

	// Sem isto o menu não fecha ao clicar fora (comportamento documentado do Windows).
	winapi.SetForegroundWindow(a.hwnd)
	id := winapi.TrackPopupMenu(m, x, y, a.hwnd)
	winapi.PostMessage(a.hwnd, winapi.WM_NULL, 0, 0)

	switch id {
	case cmdOpen:
		a.show()
	case cmdQuit:
		winapi.DestroyWindow(a.hwnd)
	}
}

// --- Painel ---

func (a *App) toggle() {
	if winapi.IsWindowVisible(a.hwnd) {
		a.hide()
		return
	}
	// Clicar no ícone com o painel aberto primeiro tira o foco do painel
	// (que fecha) e só depois chega o clique. Sem esta checagem ele reabriria.
	if time.Since(a.lastHide) < 300*time.Millisecond {
		return
	}
	a.show()
}

func (a *App) hide() {
	winapi.ShowWindow(a.hwnd, winapi.SW_HIDE)
	a.lastHide = time.Now()
}

func (a *App) show() {
	anchor, ok := winapi.NotifyIconRect(a.hwnd, trayID)
	if !ok {
		p := winapi.GetCursorPos()
		anchor = winapi.RECT{Left: p.X, Top: p.Y, Right: p.X + 1, Bottom: p.Y + 1}
	}
	center := winapi.POINT{X: (anchor.Left + anchor.Right) / 2, Y: (anchor.Top + anchor.Bottom) / 2}
	mon := winapi.MonitorFromPoint(center)
	mi := winapi.GetMonitorInfo(mon)
	if dpi := winapi.MonitorDPI(mon); dpi != a.dpi {
		a.setDPI(dpi)
	}

	w, h, m := a.px(panelW), a.px(panelH), a.px(margin)
	x, y := placePanel(anchor, center, mi.Work, mi.Monitor, w, h, m)

	winapi.SetWindowPos(a.hwnd, winapi.HWND_TOPMOST, x, y, w, h, winapi.SWP_SHOWWINDOW)
	winapi.SetForegroundWindow(a.hwnd)
	winapi.InvalidateRect(a.hwnd)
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

// px converte pixels lógicos (100%) para a escala do monitor atual.
func (a *App) px(v int32) int32 { return v * int32(a.dpi) / 96 }

func (a *App) setDPI(dpi uint32) {
	a.dpi = dpi
	for _, f := range []uintptr{a.fontTitle, a.fontBody} {
		if f != 0 {
			winapi.DeleteObject(f)
		}
	}
	a.fontTitle = winapi.CreateFont(a.px(16), winapi.FW_SEMIBOLD, "Segoe UI")
	a.fontBody = winapi.CreateFont(a.px(13), winapi.FW_NORMAL, "Segoe UI")
}

func (a *App) paint(hwnd uintptr) {
	var ps winapi.PAINTSTRUCT
	hdc := winapi.BeginPaint(hwnd, &ps)
	defer winapi.EndPaint(hwnd, &ps)

	rc := winapi.GetClientRect(hwnd)
	fill(hdc, rc, a.th.background)
	// Borda de 1 px: no Windows 10 não há cantos arredondados nem borda do sistema.
	border := winapi.RGB(0x3A, 0x3A, 0x3A)
	if !a.th.dark {
		border = winapi.RGB(0xD0, 0xD0, 0xD0)
	}
	fill(hdc, winapi.RECT{Left: 0, Top: 0, Right: rc.Right, Bottom: 1}, border)
	fill(hdc, winapi.RECT{Left: 0, Top: rc.Bottom - 1, Right: rc.Right, Bottom: rc.Bottom}, border)
	fill(hdc, winapi.RECT{Left: 0, Top: 0, Right: 1, Bottom: rc.Bottom}, border)
	fill(hdc, winapi.RECT{Left: rc.Right - 1, Top: 0, Right: rc.Right, Bottom: rc.Bottom}, border)

	winapi.SetBkModeTransparent(hdc)
	pad := a.px(16)

	old := winapi.SelectObject(hdc, a.fontTitle)
	winapi.SetTextColor(hdc, a.th.text)
	title := winapi.RECT{Left: pad, Top: pad, Right: rc.Right - pad, Bottom: pad + a.px(24)}
	winapi.DrawText(hdc, "WinAuthenticator", &title, winapi.DT_SINGLELINE|winapi.DT_NOPREFIX)

	winapi.SelectObject(hdc, a.fontBody)
	winapi.SetTextColor(hdc, a.th.subtle)
	body := winapi.RECT{Left: pad, Top: title.Bottom + a.px(12), Right: rc.Right - pad, Bottom: rc.Bottom - pad}
	winapi.DrawText(hdc, "Os seus códigos vão aparecer aqui.\n\nFase 1: ícone na bandeja e painel. "+
		"Clique fora ou aperte Esc para fechar; botão direito no ícone abre o menu.",
		&body, winapi.DT_WORDBREAK|winapi.DT_NOPREFIX)
	winapi.SelectObject(hdc, old)
}

func fill(hdc uintptr, r winapi.RECT, color uint32) {
	b := winapi.CreateSolidBrush(color)
	winapi.FillRect(hdc, &r, b)
	winapi.DeleteObject(b)
}
