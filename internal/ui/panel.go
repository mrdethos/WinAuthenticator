package ui

import (
	"errors"
	"fmt"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/mrdethos/WinAuthenticator/internal/app"
	"github.com/mrdethos/WinAuthenticator/internal/store"
	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

// Tamanhos em pixels "lógicos" (100% de escala).
const (
	panelW = 320
	margin = 12
	pad    = 16
)

type elemKind int

const (
	elTitle  elemKind = iota
	elText            // texto explicativo (cor suave)
	elLabel           // rótulo de campo
	elEdit            // campo de senha
	elError           // mensagem de erro (sempre reserva uma linha)
	elButton          // botão principal
	elNote            // aviso pequeno no rodapé
)

type elem struct {
	kind elemKind
	text string
	edit int // índice do campo, para elEdit
	rect winapi.RECT
}

// screen descreve a tela atual conforme o estado do cofre.
func (w *Window) screen() []elem {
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
			{kind: elButton, text: "Criar cofre"},
			{kind: elNote, text: "Se esquecer a senha, não há como recuperar as contas. Guarde os códigos de recuperação de cada serviço."},
		}
	case app.Locked:
		return []elem{
			{kind: elTitle, text: "Cofre bloqueado"},
			{kind: elText, text: "Digite a senha mestra para ver seus códigos."},
			{kind: elEdit, edit: 0},
			{kind: elError, text: w.errMsg},
			{kind: elButton, text: "Desbloquear"},
		}
	default:
		n := len(w.core.Active())
		contas := fmt.Sprintf("%d contas", n)
		if n == 1 {
			contas = "1 conta"
		}
		return []elem{
			{kind: elTitle, text: "WinAuthenticator"},
			{kind: elText, text: "Cofre aberto com " + contas + ". Os códigos aparecem aqui na próxima fase.\n\n" +
				"O cofre bloqueia sozinho após 5 minutos sem uso ou quando você bloqueia o Windows (Win+L)."},
			{kind: elButton, text: "Bloquear agora"},
		}
	}
}

// layout calcula a posição de cada elemento, posiciona os campos de texto
// e define a altura do painel.
func (w *Window) layout(hdc uintptr) {
	w.elems = w.screen()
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
		case elText, elLabel, elNote:
			h = winapi.MeasureText(hdc, e.text, width, winapi.DT_WORDBREAK|winapi.DT_NOPREFIX)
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
	fill(hdc, rc, w.th.background)
	// Borda de 1 px: no Windows 10 não há cantos arredondados nem borda do sistema.
	fill(hdc, winapi.RECT{Right: rc.Right, Bottom: 1}, w.th.frame)
	fill(hdc, winapi.RECT{Top: rc.Bottom - 1, Right: rc.Right, Bottom: rc.Bottom}, w.th.frame)
	fill(hdc, winapi.RECT{Right: 1, Bottom: rc.Bottom}, w.th.frame)
	fill(hdc, winapi.RECT{Left: rc.Right - 1, Right: rc.Right, Bottom: rc.Bottom}, w.th.frame)

	winapi.SetBkModeTransparent(hdc)
	old := winapi.SelectObject(hdc, w.fontBody)
	text := func(e elem, font uintptr, color uint32, format uint32) {
		winapi.SelectObject(hdc, font)
		winapi.SetTextColor(hdc, color)
		r := e.rect
		winapi.DrawText(hdc, e.text, &r, format|winapi.DT_NOPREFIX)
	}
	for _, e := range w.elems {
		switch e.kind {
		case elTitle:
			text(e, w.fontTitle, w.th.text, winapi.DT_WORDBREAK)
		case elText, elNote:
			text(e, w.fontBody, w.th.subtle, winapi.DT_WORDBREAK)
		case elLabel:
			text(e, w.fontBody, w.th.text, winapi.DT_WORDBREAK)
		case elError:
			text(e, w.fontBody, w.th.danger, winapi.DT_WORDBREAK)
		case elEdit:
			winapi.RoundRect(hdc, e.rect, w.px(8), w.th.border)
			inner := winapi.RECT{Left: e.rect.Left + 1, Top: e.rect.Top + 1, Right: e.rect.Right - 1, Bottom: e.rect.Bottom - 1}
			winapi.RoundRect(hdc, inner, w.px(8), w.th.inputBg)
		case elButton:
			winapi.RoundRect(hdc, e.rect, w.px(8), w.th.accent)
			label := e
			if w.busy {
				label.text = "Verificando…"
			}
			text(label, w.fontBody, w.th.buttonText, winapi.DT_CENTER|winapi.DT_VCENTER|winapi.DT_SINGLELINE)
		}
	}
	winapi.SelectObject(hdc, old)
}

func (w *Window) buttonAt(x, y int32) bool {
	for _, e := range w.elems {
		if e.kind == elButton && x >= e.rect.Left && x < e.rect.Right && y >= e.rect.Top && y < e.rect.Bottom {
			return true
		}
	}
	return false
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

// submit executa a ação do botão principal da tela atual.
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
		p := w.readEdit(0)
		if len(p) == 0 {
			err = errEmpty
			break
		}
		w.setBusy(true)
		err = w.core.Unlock(p)
		wipe(p)
	case app.Unlocked:
		w.core.Lock()
	}
	w.setBusy(false)
	w.clearEdits()
	w.errMsg = errorText(err)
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
	for _, f := range []uintptr{w.fontTitle, w.fontBody} {
		if f != 0 {
			winapi.DeleteObject(f)
		}
	}
	w.fontTitle = winapi.CreateFont(w.px(18), winapi.FW_SEMIBOLD, "Segoe UI")
	w.fontBody = winapi.CreateFont(w.px(14), winapi.FW_NORMAL, "Segoe UI")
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
