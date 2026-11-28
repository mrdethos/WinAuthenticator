package ui

import (
	"errors"
	"fmt"
	"runtime/debug"
	"strings"
	"time"

	"github.com/mrdethos/WinAuthenticator/internal/app"
	"github.com/mrdethos/WinAuthenticator/internal/importer"
	"github.com/mrdethos/WinAuthenticator/internal/otp"
	"github.com/mrdethos/WinAuthenticator/internal/winapi"
)

// Telas do cofre aberto.
const (
	viewList = iota
	viewRemoved
)

const (
	rowH        = 48 // altura de uma conta na lista (px lógicos)
	removedRowH = 44
	copiedFor   = 1200 * time.Millisecond // "Copiado!" na tela, como no original
	statusFor   = 6 * time.Second
	confirmFor  = 3 * time.Second
	clearAfter  = 30 * time.Second // limpa a área de transferência, como no original
)

// IDs do menu "Adicionar conta".
const (
	addFromFile = iota + 1
	addFromPrint
	addFromLink
)

// layoutUnlocked monta a lista de códigos (ou a de Removidos).
func (w *Window) layoutUnlocked(hdc uintptr) {
	w.elems = w.elems[:0]
	w.listRect, w.listTotal = winapi.RECT{}, 0
	p, width := w.px(pad), w.px(panelW)
	inner := width - 2*p
	now := time.Now()

	old := winapi.SelectObject(hdc, w.fontBody)
	lineH := winapi.MeasureText(hdc, "Ag", inner, winapi.DT_SINGLELINE)
	add := func(e elem) { w.elems = append(w.elems, e) }

	y := w.px(10)
	if w.view == viewRemoved {
		bw := winapi.MeasureWidth(hdc, "‹ Voltar")
		add(elem{kind: elLink, text: "‹ Voltar", color: w.th.accent, rect: winapi.RECT{Left: p, Top: y, Right: p + bw, Bottom: y + lineH},
			act: func() { w.view, w.scroll = viewList, 0; w.refresh() }})
		y += lineH + w.px(6)
		winapi.SelectObject(hdc, w.fontTitle)
		th := winapi.MeasureText(hdc, "Removidos", inner, winapi.DT_SINGLELINE)
		winapi.SelectObject(hdc, w.fontBody)
		add(elem{kind: elTitle, text: "Removidos", rect: winapi.RECT{Left: p, Top: y, Right: p + inner, Bottom: y + th}})
		y += th + w.px(8)
	}

	active, removed := w.core.Active(), w.core.Removed()
	n, h := len(active), w.px(rowH)
	if w.view == viewRemoved {
		n, h = len(removed), w.px(removedRowH)
	}

	// Mensagem de status e rodapé têm altura fixa; a lista usa o que sobrar.
	statusH := int32(0)
	if w.status != "" && now.Before(w.statusUntil) {
		statusH = w.px(8) + winapi.MeasureText(hdc, w.status, inner, winapi.DT_WORDBREAK|winapi.DT_NOPREFIX)
	}
	footerH := int32(0)
	if w.view == viewList {
		footerH = w.px(10) + 1 + w.px(10) + lineH
	}

	switch {
	case n == 0 && w.view == viewList:
		y = w.px(pad)
		winapi.SelectObject(hdc, w.fontTitle)
		t := "Nenhuma conta cadastrada"
		th := winapi.MeasureText(hdc, t, inner, winapi.DT_WORDBREAK)
		winapi.SelectObject(hdc, w.fontBody)
		add(elem{kind: elTitle, text: t, rect: winapi.RECT{Left: p, Top: y, Right: p + inner, Bottom: y + th}})
		y += th + w.px(6)
		t = "Adicione o QR code que o site mostra ao ativar a verificação em duas etapas: " +
			"uma imagem, um print (Win+Shift+S) ou a exportação do Google Authenticator."
		bh := winapi.MeasureText(hdc, t, inner, winapi.DT_WORDBREAK|winapi.DT_NOPREFIX)
		add(elem{kind: elText, text: t, rect: winapi.RECT{Left: p, Top: y, Right: p + inner, Bottom: y + bh}})
		y += bh + w.px(14)
		btn := winapi.RECT{Left: p, Top: y, Right: p + inner, Bottom: y + w.px(34)}
		add(elem{kind: elButton, text: "Adicionar conta…", rect: btn, act: func() { w.showAddMenu(btn) }})
		y = btn.Bottom

	case n == 0:
		t := "Nenhuma conta removida."
		add(elem{kind: elText, text: t, rect: winapi.RECT{Left: p, Top: y, Right: p + inner, Bottom: y + lineH}})
		y += lineH + w.px(6)

	default:
		total := int32(n) * h
		avail := w.maxH - y - statusH - footerH - w.px(10)
		listH := min(total, max(avail, h))
		w.scroll = clamp(w.scroll, 0, total-listH)
		w.listRect = winapi.RECT{Left: 0, Top: y, Right: width, Bottom: y + listH}
		w.listTotal = total
		for i := 0; i < n; i++ {
			top := y + int32(i)*h - w.scroll
			if top+h <= w.listRect.Top || top >= w.listRect.Bottom {
				continue // fora da área visível
			}
			r := winapi.RECT{Left: w.px(6), Top: top, Right: width - w.px(6), Bottom: top + h}
			if w.view == viewList {
				w.addActiveRow(i, r)
			} else {
				w.addRemovedRow(hdc, i, r)
			}
		}
		y += listH
	}

	if statusH > 0 {
		y += w.px(8)
		color := w.th.danger
		if w.statusOK {
			color = w.th.success
		}
		add(elem{kind: elStatus, text: w.status, color: color, rect: winapi.RECT{Left: p, Top: y, Right: p + inner, Bottom: y + statusH - w.px(8)}})
		y += statusH - w.px(8)
	}

	if footerH > 0 {
		y += w.px(10)
		add(elem{kind: elSeparator, rect: winapi.RECT{Left: 0, Top: y, Right: width, Bottom: y + 1}})
		y += 1 + w.px(10)
		x := p
		link := func(text string, color uint32, act func()) {
			lw := winapi.MeasureWidth(hdc, text)
			add(elem{kind: elLink, text: text, color: color, act: act, rect: winapi.RECT{Left: x, Top: y, Right: x + lw, Bottom: y + lineH}})
			x += lw + w.px(18)
		}
		if n > 0 {
			addRect := winapi.RECT{Left: x, Top: y, Right: x, Bottom: y + lineH}
			link("+ Adicionar conta", w.th.accent, func() { w.showAddMenu(addRect) })
		}
		if len(removed) > 0 {
			link(fmt.Sprintf("Removidos (%d)", len(removed)), w.th.accent, func() { w.view, w.scroll = viewRemoved, 0; w.refresh() })
		}
		lw := winapi.MeasureWidth(hdc, "Bloquear")
		add(elem{kind: elLink, text: "Bloquear", color: w.th.subtle, act: w.lock,
			rect: winapi.RECT{Left: p + inner - lw, Top: y, Right: p + inner, Bottom: y + lineH}})
		y += lineH
	}

	winapi.SelectObject(hdc, old)
	w.height = y + w.px(12)
}

func (w *Window) addActiveRow(i int, r winapi.RECT) {
	cy := (r.Top + r.Bottom) / 2
	hit := w.px(12) // área clicável do "−" maior que o desenho
	minus := winapi.RECT{Left: r.Left + w.px(14) - hit, Top: cy - hit, Right: r.Left + w.px(14) + hit, Bottom: cy + hit}
	w.elems = append(w.elems, elem{kind: elRow, idx: i, rect: r, aux: minus, inList: true,
		act: func() { w.copyCode(i) }, auxAct: func() { w.archive(i) }})
}

func (w *Window) addRemovedRow(hdc uintptr, i int, r winapi.RECT) {
	e := w.core.Removed()[i]
	w.elems = append(w.elems, elem{kind: elRemovedRow, idx: i, rect: r, inList: true})

	del := "Excluir"
	if w.confirmID == e.ID && time.Now().Before(w.confirmUntil) {
		del = "Confirmar exclusão"
	}
	right := r.Right - w.px(10)
	dw := winapi.MeasureWidth(hdc, del)
	rw := winapi.MeasureWidth(hdc, "Restaurar")
	cy := (r.Top + r.Bottom) / 2
	lh := winapi.MeasureText(hdc, "Ag", 1000, winapi.DT_SINGLELINE)
	delR := winapi.RECT{Left: right - dw, Top: cy - lh/2, Right: right, Bottom: cy + lh/2 + 1}
	resR := winapi.RECT{Left: delR.Left - w.px(14) - rw, Top: delR.Top, Right: delR.Left - w.px(14), Bottom: delR.Bottom}
	w.elems = append(w.elems,
		elem{kind: elLink, text: "Restaurar", color: w.th.accent, rect: resR, inList: true, act: func() { w.restore(i) }},
		elem{kind: elLink, text: del, color: w.th.danger, rect: delR, inList: true, act: func() { w.deleteRemoved(i) }},
	)
	w.elems[len(w.elems)-3].aux = resR // a linha usa isto para saber até onde vai o nome
}

// --- Desenho ---

func (w *Window) drawActiveRow(hdc uintptr, e elem, hovered, auxHover bool, now time.Time) {
	acc := w.core.Active()[e.idx]
	if hovered || auxHover {
		winapi.RoundRect(hdc, e.rect, w.px(8), w.th.hoverBg)
	}

	// Botão "−" (mover para Removidos), à esquerda como no original.
	cx, cy := e.rect.Left+w.px(14), (e.rect.Top+e.rect.Bottom)/2
	rad := w.px(7)
	color := w.th.subtle
	if auxHover {
		color = w.th.danger
	}
	thick := max(1, w.px(1))
	winapi.CircleOutline(hdc, winapi.RECT{Left: cx - rad, Top: cy - rad, Right: cx + rad + 1, Bottom: cy + rad + 1}, color, thick)
	fill(hdc, winapi.RECT{Left: cx - w.px(3), Top: cy - thick/2, Right: cx + w.px(3) + 1, Bottom: cy - thick/2 + thick}, color)

	// Código à direita.
	code, err := otp.Generate(acc, now)
	text := formatCode(code)
	if err != nil {
		text = "INVÁLIDO"
	}
	sec, timed := otp.SecondsRemaining(acc, now)
	codeColor := w.th.text
	if timed && sec <= 5 {
		codeColor = w.th.danger // vermelho nos últimos 5 s, como no original
	}
	right := e.rect.Right - w.px(12)
	winapi.SelectObject(hdc, w.fontCode)
	codeW := winapi.MeasureWidth(hdc, text)
	codeLeft := right - codeW
	if until, ok := w.copied[acc.ID]; ok && now.Before(until) {
		winapi.SelectObject(hdc, w.fontRow)
		winapi.SetTextColor(hdc, w.th.success)
		r := winapi.RECT{Left: right - winapi.MeasureWidth(hdc, "Copiado!"), Top: e.rect.Top, Right: right, Bottom: e.rect.Bottom}
		winapi.DrawText(hdc, "Copiado!", &r, winapi.DT_SINGLELINE|winapi.DT_VCENTER|winapi.DT_RIGHT|winapi.DT_NOPREFIX)
	} else {
		winapi.SetTextColor(hdc, codeColor)
		r := winapi.RECT{Left: codeLeft, Top: e.rect.Top, Right: right, Bottom: e.rect.Bottom - w.px(3)}
		winapi.DrawText(hdc, text, &r, winapi.DT_SINGLELINE|winapi.DT_VCENTER|winapi.DT_RIGHT|winapi.DT_NOPREFIX)
		if timed && acc.Period > 0 {
			// Barrinha com o tempo restante.
			barW := codeW * int32(sec) / int32(acc.Period)
			barColor := w.th.border
			if sec <= 5 {
				barColor = w.th.danger
			}
			by := e.rect.Bottom - w.px(7)
			fill(hdc, winapi.RECT{Left: right - barW, Top: by, Right: right, Bottom: by + max(2, w.px(2))}, barColor)
		}
	}

	// Nome e conta à esquerda, cortados com "…" se não couberem.
	left := e.rect.Left + w.px(30)
	limit := codeLeft - w.px(12)
	w.drawNames(hdc, acc, winapi.RECT{Left: left, Top: e.rect.Top, Right: limit, Bottom: e.rect.Bottom})
}

func (w *Window) drawRemovedRow(hdc uintptr, e elem) {
	acc := w.core.Removed()[e.idx]
	w.drawNames(hdc, acc, winapi.RECT{Left: e.rect.Left + w.px(10), Top: e.rect.Top, Right: e.aux.Left - w.px(12), Bottom: e.rect.Bottom})
}

func (w *Window) drawNames(hdc uintptr, acc otp.Entry, r winapi.RECT) {
	const flags = winapi.DT_SINGLELINE | winapi.DT_NOPREFIX | winapi.DT_END_ELLIPSIS
	winapi.SelectObject(hdc, w.fontRow)
	winapi.SetTextColor(hdc, w.th.text)
	if acc.Account == "" || acc.Account == acc.Issuer {
		winapi.DrawText(hdc, acc.Issuer, &r, flags|winapi.DT_VCENTER)
		return
	}
	h1 := winapi.MeasureText(hdc, "Ag", 1000, winapi.DT_SINGLELINE)
	winapi.SelectObject(hdc, w.fontSmall)
	h2 := winapi.MeasureText(hdc, "Ag", 1000, winapi.DT_SINGLELINE)
	top := (r.Top+r.Bottom)/2 - (h1+h2)/2
	winapi.SelectObject(hdc, w.fontRow)
	r1 := winapi.RECT{Left: r.Left, Top: top, Right: r.Right, Bottom: top + h1}
	winapi.DrawText(hdc, acc.Issuer, &r1, flags)
	winapi.SelectObject(hdc, w.fontSmall)
	winapi.SetTextColor(hdc, w.th.subtle)
	r2 := winapi.RECT{Left: r.Left, Top: top + h1, Right: r.Right, Bottom: top + h1 + h2}
	winapi.DrawText(hdc, acc.Account, &r2, flags)
}

// formatCode agrupa os dígitos como o original: "123 456", "1234 5678".
func formatCode(code string) string {
	for _, c := range code {
		if c < '0' || c > '9' {
			return code
		}
	}
	switch len(code) {
	case 6:
		return code[:3] + " " + code[3:]
	case 8:
		return code[:4] + " " + code[4:]
	}
	return code
}

// --- Ações ---

func (w *Window) copyCode(i int) {
	code, err := w.core.CopyableCode(i)
	if err != nil {
		w.setStatus("Não foi possível gerar o código: "+err.Error(), false)
		return
	}
	seq, ok := winapi.CopySecret(w.hwnd, code)
	if !ok {
		w.setStatus("Não foi possível usar a área de transferência. Tente de novo.", false)
		return
	}
	w.clipSeq = seq
	winapi.SetTimer(w.hwnd, timerClipboard, uint32(clearAfter.Milliseconds()))
	w.copied[w.core.Active()[i].ID] = time.Now().Add(copiedFor)
	winapi.SetTimer(w.hwnd, timerCopied, uint32((copiedFor + 50*time.Millisecond).Milliseconds()))
	winapi.InvalidateRect(w.hwnd)
}

func (w *Window) archive(i int) {
	name := w.core.Active()[i].Issuer
	if err := w.core.Archive(i); err != nil {
		w.setStatus("Erro ao salvar: "+err.Error(), false)
		return
	}
	w.setStatus(name+" foi para Removidos.", true)
}

func (w *Window) restore(i int) {
	name := w.core.Removed()[i].Issuer
	if err := w.core.Restore(i); err != nil {
		w.setStatus("Erro ao salvar: "+err.Error(), false)
		return
	}
	if len(w.core.Removed()) == 0 {
		w.view = viewList
	}
	w.setStatus(name+" foi restaurada.", true)
}

// deleteRemoved pede um segundo clique para confirmar (sem caixa de diálogo,
// que tiraria o foco e fecharia o painel).
func (w *Window) deleteRemoved(i int) {
	e := w.core.Removed()[i]
	if w.confirmID != e.ID || time.Now().After(w.confirmUntil) {
		w.confirmID, w.confirmUntil = e.ID, time.Now().Add(confirmFor)
		w.refresh()
		return
	}
	w.confirmID = ""
	if err := w.core.DeleteRemoved(i); err != nil {
		w.setStatus("Erro ao salvar: "+err.Error(), false)
		return
	}
	if len(w.core.Removed()) == 0 {
		w.view = viewList
	}
	w.setStatus(e.Issuer+" foi excluída de vez.", true)
}

func (w *Window) showAddMenu(anchor winapi.RECT) {
	m := winapi.CreatePopupMenu()
	defer winapi.DestroyMenu(m)

	printFlags, linkFlags := uint32(winapi.MF_STRING), uint32(winapi.MF_STRING)
	if !winapi.ClipboardHas(winapi.CF_DIB) {
		printFlags |= winapi.MF_GRAYED
	}
	if t, ok := winapi.ClipboardText(w.hwnd); !ok || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(t)), "otpauth") {
		linkFlags |= winapi.MF_GRAYED
	}
	winapi.AppendMenu(m, winapi.MF_STRING, addFromFile, "&Imagem com QR code…")
	winapi.AppendMenu(m, printFlags, addFromPrint, "Colar &print do QR code (Win+Shift+S)")
	winapi.AppendMenu(m, linkFlags, addFromLink, "Colar &link otpauth://")

	pt := winapi.ClientToScreen(w.hwnd, winapi.POINT{X: anchor.Left, Y: anchor.Bottom})
	switch winapi.TrackPopupMenu(m, pt.X, pt.Y, w.hwnd) {
	case addFromFile:
		w.importFile()
	case addFromPrint:
		w.importPrint()
	case addFromLink:
		w.importLink()
	}
}

func (w *Window) importFile() {
	w.modal = true // o diálogo tira o foco do painel; não fechar por isso
	path, ok := winapi.OpenFileDialog(w.hwnd, "Selecione a imagem do QR code",
		[]string{"Imagens (PNG, JPG, GIF, BMP, WebP)", "*.png;*.jpg;*.jpeg;*.gif;*.bmp;*.webp", "Todos os arquivos", "*.*"})
	w.modal = false
	if !ok {
		w.show()
		return
	}
	entries, err := importer.ImportFile(path)
	w.finishImport(entries, err, "")
}

func (w *Window) importPrint() {
	data, ok := winapi.ClipboardDIB(w.hwnd)
	if !ok {
		w.setStatus("A área de transferência não tem uma imagem. Use Win+Shift+S e selecione o QR code.", false)
		return
	}
	img, err := importer.DecodeDIB(data)
	var entries []otp.Entry
	if err == nil {
		entries, err = importer.ImportImage(img)
	}
	w.finishImport(entries, err, "")
}

func (w *Window) importLink() {
	text, _ := winapi.ClipboardText(w.hwnd)
	entries, err := importer.ImportText(strings.TrimSpace(text))
	note := ""
	if err == nil {
		// O link contém a chave secreta: não deixar na área de transferência.
		winapi.ClearClipboard(w.hwnd)
		note = " O link foi apagado da área de transferência."
	}
	w.finishImport(entries, err, note)
}

func (w *Window) finishImport(entries []otp.Entry, err error, note string) {
	// A imagem decodificada (um print de tela cheia são ~8 MB, mais as
	// estruturas do leitor de QR) virou lixo: devolve essa memória ao Windows
	// agora, em vez de esperar o coletor do Go fazer isso aos poucos.
	defer releaseMemory()
	if err == nil {
		var n int
		n, err = w.core.Add(entries)
		if err == nil {
			msg := "1 conta adicionada."
			if n > 1 {
				msg = fmt.Sprintf("%d contas adicionadas.", n)
			}
			if skipped := len(entries) - n; skipped > 0 {
				msg += fmt.Sprintf(" %d já estava(m) cadastrada(s).", skipped)
			}
			w.view, w.scroll = viewList, 1<<30 // rola até o fim para mostrar a nova conta
			w.setStatus(msg+note, true)
			return
		}
	}
	w.setStatus(importError(err)+note, false)
}

func importError(err error) string {
	switch {
	case errors.Is(err, importer.ErrNoQR):
		return "Nenhum QR code foi detectado na imagem."
	case errors.Is(err, importer.ErrUnsupported):
		return "O QR code não contém contas 2FA suportadas."
	case errors.Is(err, importer.ErrBadImage):
		return "Não foi possível abrir a imagem."
	case errors.Is(err, importer.ErrUnsupportedDIB):
		return "Formato de imagem não suportado. Salve o print como PNG e use “Imagem com QR code…”."
	case errors.Is(err, app.ErrAlreadyRegistered):
		return "Essas contas já estão cadastradas (verifique também em Removidos)."
	default:
		return "Erro: " + err.Error()
	}
}

func (w *Window) setStatus(text string, ok bool) {
	w.status, w.statusOK, w.statusUntil = text, ok, time.Now().Add(statusFor)
	w.show()
}

// tick roda a cada segundo com o painel aberto: atualiza os códigos e
// expira mensagens e confirmações.
func (w *Window) tick() {
	now := time.Now()
	relayout := false
	if w.status != "" && now.After(w.statusUntil) {
		w.status = ""
		relayout = true
	}
	if w.confirmID != "" && now.After(w.confirmUntil) {
		w.confirmID = ""
		relayout = true
	}
	if relayout {
		w.refresh()
		return
	}
	winapi.InvalidateRect(w.hwnd)
}

// releaseMemory devolve ao Windows a memória que o Go não está mais usando.
func releaseMemory() { debug.FreeOSMemory() }
