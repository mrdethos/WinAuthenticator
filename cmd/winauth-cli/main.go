// winauth-cli é uma interface de linha de comando para testar o núcleo do
// WinAuthenticator (OTP, importação e cofre) enquanto a interface gráfica
// não existe.
//
// Três jeitos de usar:
//   - dois cliques no .exe: abre o modo interativo (menu de comandos);
//   - arrastar uma imagem de QR code para cima do .exe: importa e mostra os códigos;
//   - pelo terminal: winauth-cli <comando> [argumentos].
//
// Em todos eles a senha mestra é pedida antes de qualquer coisa.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"golang.org/x/term"

	"github.com/mrdethos/WinAuthenticator/internal/importer"
	"github.com/mrdethos/WinAuthenticator/internal/otp"
	"github.com/mrdethos/WinAuthenticator/internal/store"
)

const help = `Comandos:
  list               mostra os códigos atualizando a cada segundo
  list -uma          mostra os códigos uma vez só
  add <uri>          adiciona uma conta a partir de uma URI otpauth:// ou otpauth-migration://
  import <imagem>    importa as contas de um QR code (PNG, JPG, GIF, BMP, WebP)
  remove <n>         move a conta n (número do list) para os removidos
  removed            lista as contas removidas
  restore <n>        traz a conta removida n de volta
  senha              troca a senha mestra
  qr <uri> <saida.png>   gera um QR code (pra testar o import)
  path               mostra onde o cofre está salvo
`

// cliError é um erro "esperado" (entrada inválida, arquivo não encontrado...).
type cliError struct{ msg string }

// app é o cofre destravado durante a execução.
type app struct {
	store       *store.Store
	sess        *store.Session
	vault       store.Vault
	in          *bufio.Reader
	interactive bool
}

func main() {
	vaultPath := flag.String("cofre", "", "caminho do cofre (padrão: %APPDATA%\\WinAuthenticator\\vault.dat)")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, "Uso: winauth-cli [-cofre arquivo] <comando> [argumentos]\n\n"+help)
	}
	flag.Parse()

	s, err := store.Default()
	exitOn(err)
	if *vaultPath != "" {
		s.Path = *vaultPath
	}

	args := flag.Args()
	a := &app{store: s, in: bufio.NewReader(os.Stdin), interactive: len(args) == 0 || (len(args) == 1 && isFile(args[0]))}

	if a.interactive {
		fmt.Println("WinAuthenticator (versão de teste no terminal)")
		fmt.Println("Cofre:", s.Path)
		fmt.Println()
	}
	if err := a.unlock(); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		a.pause()
		os.Exit(1)
	}
	defer a.sess.Close()

	switch {
	case len(args) == 0:
		a.repl(nil)
	case a.interactive:
		a.repl([]string{"import", args[0]}) // imagem arrastada para cima do .exe
	default:
		exitOn(a.run(args))
	}
}

// unlock cria a senha mestra (primeiro uso ou cofre antigo) ou pede a senha.
func (a *app) unlock() error {
	st, err := a.store.State()
	if err != nil {
		return err
	}
	if st == store.Locked {
		for try := 1; ; try++ {
			pw, err := a.readPassword("Senha mestra: ")
			if err != nil {
				return err
			}
			a.sess, a.vault, err = a.store.Open(pw)
			wipe(pw)
			if err == nil {
				return nil
			}
			if !errors.Is(err, store.ErrWrongPassword) || try == 3 {
				return err
			}
			fmt.Fprintln(os.Stderr, "Senha incorreta.")
		}
	}

	if st == store.NeedsMigrate {
		fmt.Println("Seu cofre ainda não tem senha mestra. Crie uma para protegê-lo; as contas serão mantidas.")
	} else {
		fmt.Println("Primeiro uso: crie uma senha mestra (mínimo de 8 caracteres).")
	}
	fmt.Println("Atenção: se esquecer a senha, não tem como recuperar as contas.")
	pw, err := a.newPassword()
	if err != nil {
		return err
	}
	defer wipe(pw)
	a.sess, a.vault, err = a.store.Create(pw)
	if err == nil {
		fmt.Println("Cofre protegido com a senha.")
	}
	return err
}

// newPassword pede a senha duas vezes e valida o tamanho.
func (a *app) newPassword() ([]byte, error) {
	for {
		pw, err := a.readPassword("Nova senha: ")
		if err != nil {
			return nil, err
		}
		if len(pw) < 8 {
			fmt.Fprintln(os.Stderr, "A senha precisa ter pelo menos 8 caracteres.")
			continue
		}
		again, err := a.readPassword("Repita a senha: ")
		if err != nil {
			return nil, err
		}
		same := string(pw) == string(again)
		wipe(again)
		if same {
			return pw, nil
		}
		wipe(pw)
		fmt.Fprintln(os.Stderr, "As senhas não conferem.")
	}
}

// readPassword lê sem mostrar o que é digitado (num terminal de verdade).
func (a *app) readPassword(prompt string) ([]byte, error) {
	fmt.Fprint(os.Stderr, prompt)
	fd := int(os.Stdin.Fd())
	if term.IsTerminal(fd) {
		pw, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return pw, err
	}
	line, ok := a.readLine()
	if !ok {
		return nil, errors.New("entrada encerrada")
	}
	return []byte(line), nil
}

// readLine lê uma linha da entrada sem a quebra de linha e sem o BOM do UTF-8
// (caractere invisível que o PowerShell e outros programas mandam no início).
func (a *app) readLine() (string, bool) {
	line, err := a.in.ReadString('\n')
	if err != nil && line == "" {
		return "", false
	}
	line = strings.TrimPrefix(line, string(rune(0xFEFF)))
	return strings.TrimRight(line, "\r\n"), true
}

// repl mantém a janela aberta e lê comandos até o usuário digitar "sair".
func (a *app) repl(first []string) {
	fmt.Println()
	fmt.Print(help)
	fmt.Println("  sair               fecha o programa")
	fmt.Println()
	fmt.Println("Dica: arraste uma imagem para esta janela para colar o caminho dela.")

	if first != nil {
		fmt.Println()
		a.runPrint(first)
		a.runPrint([]string{"list"})
	}
	for {
		fmt.Print("\n> ")
		line, ok := a.readLine()
		if !ok {
			return
		}
		args := splitArgs(strings.TrimSpace(line))
		if len(args) == 0 {
			continue
		}
		if args[0] == "sair" || args[0] == "exit" {
			return
		}
		a.runPrint(args)
	}
}

func (a *app) runPrint(args []string) {
	if err := a.run(args); err != nil {
		fmt.Println("erro:", err)
	}
}

func (a *app) run(args []string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			ce, ok := r.(cliError)
			if !ok {
				panic(r)
			}
			err = errors.New(ce.msg)
		}
	}()

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "list":
		a.list(len(rest) > 0 && rest[0] == "-uma")
	case "add":
		need(rest, 1, "add <uri>")
		a.add(importer.ParseAll(strings.Join(rest, " ")))
	case "import":
		need(rest, 1, "import <imagem>")
		entries, err := importer.ImportFile(strings.Join(rest, " "))
		if err != nil {
			fail("não consegui ler o QR code: " + err.Error())
		}
		a.add(entries)
	case "remove":
		need(rest, 1, "remove <n>")
		a.move(rest[0], true)
	case "restore":
		need(rest, 1, "restore <n>")
		a.move(rest[0], false)
	case "removed":
		if len(a.vault.Removed) == 0 {
			fmt.Println("Nenhuma conta removida.")
		}
		for i, e := range a.vault.Removed {
			fmt.Printf("%2d. %s\n", i+1, label(e))
		}
	case "senha":
		pw, err := a.newPassword()
		check(err)
		err = a.sess.ChangePassword(a.vault, pw)
		wipe(pw)
		check(err)
		fmt.Println("Senha trocada.")
	case "qr":
		need(rest, 2, "qr <uri> <saida.png>")
		cmdQR(rest[0], rest[1])
	case "path":
		fmt.Println(a.store.Path)
	default:
		fail("comando desconhecido: " + cmd)
	}
	return nil
}

func (a *app) list(once bool) {
	if len(a.vault.Active) == 0 {
		fmt.Println("Nenhuma conta. Use add ou import.")
		return
	}
	var stop chan struct{}
	if !once {
		if a.interactive {
			fmt.Println("(aperte Enter para parar)")
			stop = make(chan struct{})
			go func() { // espera um Enter
				_, _ = a.in.ReadString('\n')
				close(stop)
			}()
		} else {
			fmt.Println("(Ctrl+C para sair)")
		}
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for first := true; ; first = false {
		if !first {
			fmt.Printf("\033[%dA", len(a.vault.Active)) // volta o cursor e reescreve as linhas
		}
		printCodes(a.vault.Active, time.Now())
		if once {
			return
		}
		select {
		case <-tick.C:
		case <-stop: // nil fora do modo interativo: nunca dispara
			return
		}
	}
}

func printCodes(entries []otp.Entry, now time.Time) {
	for i, e := range entries {
		code, err := otp.Generate(e, now)
		if err != nil {
			code = "erro"
		}
		timer := "HOTP"
		if sec, ok := otp.SecondsRemaining(e, now); ok {
			timer = fmt.Sprintf("%2ds", sec)
			if sec <= 5 {
				timer = "\033[31m" + timer + "\033[0m" // vermelho nos últimos 5 s, como no original
			}
		}
		fmt.Printf("%2d. %-12s %s  %s\033[K\n", i+1, code, timer, label(e))
	}
}

func (a *app) add(entries []otp.Entry) {
	if len(entries) == 0 {
		fail("nenhuma conta válida encontrada")
	}
	a.vault.Active = append(a.vault.Active, entries...)
	a.save()
	for _, e := range entries {
		fmt.Println("Adicionada:", label(e))
	}
}

func (a *app) move(arg string, remove bool) {
	from, to := &a.vault.Active, &a.vault.Removed
	if !remove {
		from, to = to, from
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 1 || n > len(*from) {
		fail("número inválido: " + arg)
	}
	e := (*from)[n-1]
	*from = append((*from)[:n-1], (*from)[n:]...)
	*to = append(*to, e)
	a.save()
	fmt.Println("Movida:", label(e))
}

func (a *app) save() { check(a.sess.Save(a.vault)) }

// pause segura a janela aberta quando o programa foi aberto com dois cliques.
func (a *app) pause() {
	if a.interactive {
		fmt.Fprint(os.Stderr, "Aperte Enter para fechar.")
		_, _ = io.ReadAll(io.LimitReader(a.in, 1))
	}
}

func cmdQR(uri, out string) {
	m, err := qrcode.NewQRCodeWriter().Encode(uri, gozxing.BarcodeFormat_QR_CODE, 400, 400, nil)
	check(err)
	f, err := os.Create(out)
	check(err)
	defer f.Close()
	check(png.Encode(f, m))
	fmt.Println("QR salvo em", out)
}

func label(e otp.Entry) string {
	if e.Account != "" && e.Account != e.Issuer {
		return e.Issuer + " (" + e.Account + ")"
	}
	return e.Issuer
}

// splitArgs separa por espaços respeitando aspas (caminhos arrastados vêm entre aspas).
func splitArgs(line string) []string {
	var out []string
	var cur strings.Builder
	inQuote, has := false, false
	for _, r := range line {
		switch {
		case r == '"':
			inQuote, has = !inQuote, true
		case (r == ' ' || r == '\t') && !inQuote:
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

func need(args []string, n int, usage string) {
	if len(args) < n {
		fail("uso: " + usage)
	}
}

func check(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func fail(msg string) { panic(cliError{strings.TrimSpace(msg)}) }

func exitOn(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}
