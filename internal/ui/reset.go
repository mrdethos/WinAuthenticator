package ui

import (
	"path/filepath"

	"github.com/mrdethos/WinAuthenticator/internal/app"
)

// "Esqueci a senha": sem a senha mestra não há como abrir o cofre (é o que o
// protege), então a saída é começar um cofre novo. O antigo nunca é apagado:
// vira um backup na mesma pasta, que volta a abrir se a senha for lembrada.

func (w *Window) resetElems() []elem {
	return []elem{
		{kind: elTitle, text: "Começar um cofre novo?"},
		{kind: elText, text: "Sem a senha mestra não há como abrir o cofre atual: é isso que protege as suas contas, " +
			"e não existe senha mestra reserva."},
		{kind: elText, text: "Se continuar, o cofre atual será guardado como backup na mesma pasta, e um cofre novo " +
			"e vazio será criado. Se lembrar a senha depois, dá para voltar ao backup (veja o README)."},
		{kind: elNote, text: "Para recuperar o acesso às contas, use os códigos de recuperação de cada serviço " +
			"e cadastre o 2FA de novo no cofre novo."},
		{kind: elError, text: w.errMsg},
		{kind: elButton, text: "Começar cofre novo", color: w.th.danger, act: w.doReset},
		{kind: elLink, text: "Cancelar", color: w.th.accent, act: w.cancelReset},
	}
}

func (w *Window) askReset() {
	w.resetConfirm, w.errMsg = true, ""
	w.clearEdits()
	w.refresh()
}

func (w *Window) cancelReset() {
	w.resetConfirm, w.errMsg = false, ""
	w.refresh()
}

func (w *Window) doReset() {
	backup, err := w.core.ResetVault()
	if err != nil {
		w.errMsg = "Não foi possível guardar o cofre atual: " + err.Error()
		w.refresh()
		return
	}
	w.resetConfirm, w.errMsg = false, ""
	msg := "Cofre novo pronto. Crie a senha mestra dele."
	if backup != "" {
		msg = "O cofre antigo foi guardado como " + filepath.Base(backup) + ". Crie a senha mestra do cofre novo."
	}
	w.setStatus(msg, true)
}

// resetAvailable diz se o link "Esqueci a senha" faz sentido na tela atual.
func (w *Window) resetAvailable() bool { return w.core.State() == app.Locked }
