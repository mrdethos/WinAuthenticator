package ui

import (
	"errors"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/mrdethos/WinAuthenticator/internal/app"
	"github.com/mrdethos/WinAuthenticator/internal/store"
	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

// Tamanhos em pixels "lógicos" (100% de escala).
const (
	panelW = 360
	margin = 12
	pad    = 16
)

type elemKind int

const (
	elTitle      elemKind = iota
	elText                // texto explicativo (cor suave)
	elLabel               // rótulo de campo
	elEdit                // campo de senha
	elError               // mensagem de erro (sempre reserva uma linha)
	elButton              // botão principal
	elNote                // aviso pequeno no rodapé
	elRow                 // conta na lista de códigos
	elRemovedRow          // conta na lista de Removidos
	elLink                // texto clicável
	elStatus              // mensagem depois de uma ação
	elSeparator           // linha divisória
)

type elem struct {
	kind   elemKind
	text   string
	edit   int // índice do campo, para elEdit
	idx    int // índice da conta, para as linhas
	rect   winapi.RECT
	aux    winapi.RECT // área secundária (ex.: o botão "−" da linha)
	color  uint32
	inList bool // dentro da área rolável
	act    func()
	auxAct func()
}

func inside(r winapi.RECT, x, y int32) bool {
	return x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom
}

// formScreen descreve as telas de senha conforme o estado do cofre.
func (w *Window) formScreen() []elem {
	if w.resetConfirm && w.resetAvailable() {
		return w.resetElems()
	}
	es := w.formElems()
	if w.status != "" && time.Now().Before(w.statusUntil) {
		color := w.th.danger
		if w.statusOK {
			color = w.th.success
		}
		es = append(es, elem{kind: elStatus, text: w.status, color: color})
	}
	return append(es, elem{kind: elLink, text: "Opções", color: w.th.subtle, act: w.showOptionsMenu})
}

func (w *Window) formElems() []elem {
	switch w.core.State() {
	case app.NeedsSetup, app.NeedsMigrate:
		intro := "Crie uma senha mestra para proteger suas contas. Ela será pedida ao abrir o app e depois de 5 minutos sem uso."
		if w.core.State() == app.NeedsMigrate {
			intro = "Seu cofre ainda não tem senha mestra. Crie uma agora; suas contas serão mantidas."
		}
		return []elem{
			{kind: elTitle, text: "Criar senha mestra"},
			{kind: elText, text: intro},
			{kind: elLabel, text: "Senha (mínimo de 8 caracteres)"},
			{kind: elEdit, edit: 0},
			{kind: elLabel, text: "Repita a senha"},
			{kind: elEdit, edit: 1},
			{kind: elError, text: w.errMsg},
			{kind: elButton, text: "Criar cofre", act: w.submit},
			{kind: elNote, text: "Se esquecer a senha, não há como recuperar as contas. Guarde os códigos de recuperação de cada serviço."},
		}
	default:
		return []elem{
			{kind: elTitle, text: "Cofre bloqueado"},
			{kind: elText, text: "Digite a senha mestra para ver seus códigos."},
			{kind: elEdit, edit: 0},
			{kind: elError, text: w.errMsg},
			{kind: elButton, text: "Desbloquear", act: w.submit},
			{kind: elLink, text: "Esqueci a senha", color: w.th.accent, act: w.askReset},
		}
	}
}

// layout calcula a posição de cada elemento, posiciona os campos de texto
// e define a altura do painel.
func (w *Window) layout(hdc uintptr) {
	if w.core.State() == app.Unlocked {
		w.hideEdits()
		w.layoutUnlocked(hdc)
		return
	}
	w.listRect = winapi.RECT{}
	w.elems = w.formScreen()
	p, width := w.px(pad), w.px(panelW)-2*w.px(pad)

	old := winapi.SelectObject(hdc, w.fontBody)
	lineH := winapi.MeasureText(hdc, "Ag", width, winapi.DT_SINGLELINE)

	y := p
	used := map[int]bool{}
	for i := range w.elems {
		e := &w.elems[i]
		if i > 0 {
			y += w.gapBefore(e.kind, w.elems[i-1].kind)
		}
		var h int32
		switch e.kind {
		case elTitle:
			winapi.SelectObject(hdc, w.fontTitle)
			h = winapi.MeasureText(hdc, e.text, width, winapi.DT_WORDBREAK|winapi.DT_NOPREFIX)
			winapi.SelectObject(hdc, w.fontBody)
		case elText, elLabel, elNote, elStatus:
			h = winapi.MeasureText(hdc, e.text, width, winapi.DT_WORDBREAK|winapi.DT_NOPREFIX)
		case elLink:
			h = lineH
		case elError:
			h = lineH
			if e.text != "" {
				h = max(lineH, winapi.MeasureText(hdc, e.text, width, winapi.DT_WORDBREAK|winapi.DT_NOPREFIX))
			}
		case elEdit:
			h = w.px(32)
		case elButton:
			h = w.px(34)
		}
		e.rect = winapi.RECT{Left: p, Top: y, Right: p + width, Bottom: y + h}
		if e.kind == elLink { // link pequeno alinhado à direita
			e.rect.Left = e.rect.Right - winapi.MeasureWidth(hdc, e.text)
		}
		y += h

		if e.kind == elEdit {
			// O campo nativo fica dentro da caixa desenhada, centralizado na vertical.
			inset := w.px(10)
			ey := e.rect.Top + (h-lineH)/2
			winapi.MoveWindow(w.edits[e.edit], e.rect.Left+inset, ey, width-2*inset, lineH)
			winapi.ShowWindow(w.edits[e.edit], winapi.SW_SHOW)
			used[e.edit] = true
		}
	}
	winapi.SelectObject(hdc, old)

	for i, h := range w.edits {
		if !used[i] {
			winapi.ShowWindow(h, winapi.SW_HIDE)
		}
	}
	w.height = y + p
}

func (w *Window) hideEdits() {
	for _, h := range w.edits {
		winapi.ShowWindow(h, winapi.SW_HIDE)
	}
}

func (w *Window) gapBefore(cur, prev elemKind) int32 {
	switch {
	case prev == elTitle:
		return w.px(6)
	case cur == elEdit && prev == elLabel:
		return w.px(4)
	case cur == elLabel || prev == elText:
		return w.px(14)
	case cur == elError:
		return w.px(6)
	default:
		return w.px(10)
	}
}

func (w *Window) paint(hwnd uintptr) {
	var ps winapi.PAINTSTRUCT
	hdc := winapi.BeginPaint(hwnd, &ps)
	defer winapi.EndPaint(hwnd, &ps)
	rc := winapi.GetClientRect(hwnd)
	winapi.BufferedPaint(hdc, rc.Right, rc.Bottom, func(mem uintptr) { w.draw(mem, rc) })
}

func (w *Window) draw(hdc uintptr, rc winapi.RECT) {
	fill(hdc, rc, w.th.background)
	// Borda de 1 px: no Windows 10 não há cantos arredondados nem borda do sistema.
	fill(hdc, winapi.RECT{Right: rc.Right, Bottom: 1}, w.th.frame)
	fill(hdc, winapi.RECT{Top: rc.Bottom - 1, Right: rc.Right, Bottom: rc.Bottom}, w.th.frame)
	fill(hdc, winapi.RECT{Right: 1, Bottom: rc.Bottom}, w.th.frame)
	fill(hdc, winapi.RECT{Left: rc.Right - 1, Right: rc.Right, Bottom: rc.Bottom}, w.th.frame)

	winapi.SetBkModeTransparent(hdc)
	old := winapi.SelectObject(hdc, w.fontBody)
	defer winapi.SelectObject(hdc, old)

	now := time.Now()
	defer w.drawScrollbar(hdc)
	for i, e := range w.elems {
		hovered := w.hoverIdx == i && !w.hoverAux
		auxHover := w.hoverIdx == i && w.hoverAux
		if e.inList {
			winapi.WithClip(hdc, w.listRect, func() { w.drawElem(hdc, e, hovered, auxHover, now) })
		} else {
			w.drawElem(hdc, e, hovered, auxHover, now)
		}
	}
}

func (w *Window) drawElem(hdc uintptr, e elem, hovered, auxHover bool, now time.Time) {
	text := func(font uintptr, color uint32, format uint32) {
		winapi.SelectObject(hdc, font)
		winapi.SetTextColor(hdc, color)
		r := e.rect
		winapi.DrawText(hdc, e.text, &r, format|winapi.DT_NOPREFIX)
	}
	switch e.kind {
	case elTitle:
		text(w.fontTitle, w.th.text, winapi.DT_WORDBREAK)
	case elText, elNote:
		text(w.fontBody, w.th.subtle, winapi.DT_WORDBREAK)
	case elLabel:
		text(w.fontBody, w.th.text, winapi.DT_WORDBREAK)
	case elError:
		text(w.fontBody, w.th.danger, winapi.DT_WORDBREAK)
	case elStatus:
		text(w.fontBody, e.color, winapi.DT_WORDBREAK)
	case elEdit:
		winapi.RoundRect(hdc, e.rect, w.px(8), w.th.border)
		inner := winapi.RECT{Left: e.rect.Left + 1, Top: e.rect.Top + 1, Right: e.rect.Right - 1, Bottom: e.rect.Bottom - 1}
		winapi.RoundRect(hdc, inner, w.px(8), w.th.inputBg)
	case elButton:
		bg := w.th.accent
		if e.color != 0 {
			bg = e.color
		}
		winapi.RoundRect(hdc, e.rect, w.px(8), bg)
		label := e.text
		if w.busy {
			label = "Verificando…"
		}
		winapi.SelectObject(hdc, w.fontBody)
		winapi.SetTextColor(hdc, w.th.buttonText)
		r := e.rect
		winapi.DrawText(hdc, label, &r, winapi.DT_CENTER|winapi.DT_VCENTER|winapi.DT_SINGLELINE|winapi.DT_NOPREFIX)
	case elLink:
		if hovered {
			bg := winapi.RECT{Left: e.rect.Left - w.px(6), Top: e.rect.Top - w.px(3), Right: e.rect.Right + w.px(6), Bottom: e.rect.Bottom + w.px(3)}
			winapi.RoundRect(hdc, bg, w.px(6), w.th.hoverBg)
		}
		text(w.fontBody, e.color, winapi.DT_SINGLELINE)
	case elSeparator:
		fill(hdc, e.rect, w.th.frame)
	case elRow:
		w.drawActiveRow(hdc, e, hovered, auxHover, now)
	case elRemovedRow:
		w.drawRemovedRow(hdc, e)
	}
}

// hit devolve o elemento clicável sob o mouse (-1 se nenhum) e se o ponto
// está na área secundária dele.
func (w *Window) hit(x, y int32) (int, bool) {
	for i := len(w.elems) - 1; i >= 0; i-- {
		e := w.elems[i]
		if e.inList && !inside(w.listRect, x, y) {
			continue
		}
		if e.auxAct != nil && inside(e.aux, x, y) {
			return i, true
		}
		if e.act != nil && inside(e.rect, x, y) {
			return i, false
		}
	}
	return -1, false
}

func (w *Window) click(x, y int32) {
	i, aux := w.hit(x, y)
	if i < 0 {
		return
	}
	if aux {
		w.elems[i].auxAct()
	} else {
		w.elems[i].act()
	}
}

func (w *Window) focusFirstEdit() {
	for _, e := range w.elems {
		if e.kind == elEdit {
			winapi.SetFocus(w.edits[e.edit])
			return
		}
	}
	winapi.SetFocus(w.hwnd)
}

// submit executa a ação das telas de senha (botão ou Enter).
func (w *Window) submit() {
	if w.busy {
		return
	}
	w.core.Touch()

	var err error
	switch w.core.State() {
	case app.NeedsSetup, app.NeedsMigrate:
		p1, p2 := w.readEdit(0), w.readEdit(1)
		w.setBusy(true)
		err = w.core.Create(p1, p2)
		wipe(p1)
		wipe(p2)
	case app.Locked:
		if w.resetConfirm {
			return
		}
		p := w.readEdit(0)
		if len(p) == 0 {
			err = errEmpty
			break
		}
		w.setBusy(true)
		err = w.core.Unlock(p)
		wipe(p)
	default:
		return // Enter na lista de códigos não faz nada
	}
	w.setBusy(false)
	w.clearEdits()
	w.errMsg = errorText(err)
	if err == nil {
		w.view, w.scroll = viewList, 0
	}
	w.show() // refaz o layout para a nova tela (ou mostra o erro)
}

var errEmpty = errors.New("digite a senha")

func errorText(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, store.ErrWrongPassword):
		return "Senha incorreta."
	case errors.Is(err, store.ErrWeakPassword):
		return "A senha precisa ter pelo menos 8 caracteres."
	case errors.Is(err, app.ErrMismatch):
		return "As senhas não conferem."
	case errors.Is(err, errEmpty):
		return "Digite a senha."
	default:
		return "Erro: " + err.Error()
	}
}

// setBusy mostra "Verificando…" no botão e pinta na hora, antes do Argon2id
// (que leva ~0,2 s e bloqueia a thread da interface).
func (w *Window) setBusy(b bool) {
	w.busy = b
	winapi.InvalidateRect(w.hwnd)
	winapi.UpdateWindow(w.hwnd)
}

// readEdit lê a senha do campo i em bytes UTF-8 e zera o buffer intermediário.
func (w *Window) readEdit(i int) []byte {
	u := winapi.GetTextUTF16(w.edits[i])
	runes := utf16.Decode(u)
	out := make([]byte, 0, len(runes)*2)
	for _, r := range runes {
		out = utf8.AppendRune(out, r)
	}
	for j := range u {
		u[j] = 0
	}
	for j := range runes {
		runes[j] = 0
	}
	return out
}

func (w *Window) clearEdits() {
	for _, h := range w.edits {
		winapi.ClearText(h)
	}
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// px converte pixels lógicos (100%) para a escala do monitor atual.
func (w *Window) px(v int32) int32 { return v * int32(w.dpi) / 96 }

func (w *Window) setDPI(dpi uint32) {
	w.dpi = dpi
	for _, f := range []uintptr{w.fontTitle, w.fontBody, w.fontRow, w.fontSmall, w.fontCode} {
		if f != 0 {
			winapi.DeleteObject(f)
		}
	}
	w.fontTitle = winapi.CreateFont(w.px(18), winapi.FW_SEMIBOLD, "Segoe UI")
	w.fontBody = winapi.CreateFont(w.px(14), winapi.FW_NORMAL, "Segoe UI")
	w.fontRow = winapi.CreateFont(w.px(14), winapi.FW_SEMIBOLD, "Segoe UI")
	w.fontSmall = winapi.CreateFont(w.px(12), winapi.FW_NORMAL, "Segoe UI")
	w.fontCode = winapi.CreateFont(w.px(22), winapi.FW_SEMIBOLD, "Segoe UI")
	for _, e := range w.edits {
		winapi.SendMessage(e, winapi.WM_SETFONT, w.fontBody, 1)
	}
}

func (w *Window) setTheme(t theme) {
	w.th = t
	if w.inputBrush != 0 {
		winapi.DeleteObject(w.inputBrush)
	}
	w.inputBrush = winapi.CreateSolidBrush(t.inputBg)
}

func fill(hdc uintptr, r winapi.RECT, color uint32) {
	b := winapi.CreateSolidBrush(color)
	winapi.FillRect(hdc, &r, b)
	winapi.DeleteObject(b)
}

// drawScrollbar mostra uma barra fina quando há mais contas do que cabem.
func (w *Window) drawScrollbar(hdc uintptr) {
	view := w.listRect.Height()
	if w.listTotal <= view || view <= 0 {
		return
	}
	thumb := max(w.px(24), view*view/w.listTotal)
	top := w.listRect.Top + (view-thumb)*w.scroll/(w.listTotal-view)
	right := w.listRect.Right - w.px(3)
	winapi.RoundRect(hdc, winapi.RECT{Left: right - w.px(3), Top: top, Right: right, Bottom: top + thumb}, w.px(3), w.th.border)
}
