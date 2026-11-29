# WinAuthenticator

Autenticador 2FA minimalista para a bandeja do sistema do Windows, escrito em **Go**.

Port para Windows do [MacAuthenticator](https://github.com/wassupandre/MacAuthenticator), de [@wassupandre](https://github.com/wassupandre), que é escrito em Swift para a barra de menus do macOS.

> 🚧 Em desenvolvimento: o núcleo (OTP, importação e cofre com senha mestra) já funciona e tem testes; a interface na bandeja está sendo construída em fases (veja o [Roadmap](#roadmap)). Enquanto isso, dá para usar tudo pela versão de terminal.

## Funcionalidades

- **TOTP** e **HOTP** (RFC 6238 / RFC 4226) com `SHA-1`, `SHA-256` e `SHA-512`
- Chaves em **Base32** e **Hexadecimal**
- **Steam Guard** (5 caracteres) e **Battle.net** (8 dígitos)
- Adicionar contas por **imagem com QR code** (PNG, JPG, GIF, BMP, WebP), **print colado** (Win+Shift+S) ou **link `otpauth://` colado**
- Contas repetidas são recusadas (inclusive as que estão em Removidos)
- Clique no código para copiar; o código fica **vermelho nos últimos 5 s** e uma barrinha mostra o tempo restante
- **Removidos**: o botão `−` arquiva a conta sem perder a chave; dá para restaurar ou excluir de vez
- URIs `otpauth://` e **exportação em lote do Google Authenticator** (`otpauth-migration://`), com parser Protobuf próprio
- Cofre protegido por **senha mestra** (Argon2id + AES-256-GCM) e pela **DPAPI** do Windows

## Do macOS para o Windows

| MacAuthenticator (macOS) | WinAuthenticator (Windows) |
| :--- | :--- |
| `CryptoKit` (HMAC) | `crypto/hmac`, `crypto/sha1`, `crypto/sha256`, `crypto/sha512` |
| `CoreImage` (`CIDetector`) | [`gozxing`](https://github.com/makiuchi-d/gozxing) |
| Keychain (`SecItemAdd`, `WhenUnlockedThisDeviceOnly`) | Senha mestra (Argon2id + AES-256-GCM) + DPAPI (`CryptProtectData`) em `%APPDATA%\WinAuthenticator\vault.dat` |
| Carbon `RegisterEventHotKey` | Win32 `RegisterHotKey` *(em breve)* |
| `NSStatusItem` + `NSPopover` | `Shell_NotifyIcon` + janela `WS_POPUP` que fecha ao perder o foco |
| `NSBezierPath` (ícone vetorial) | Ícone do cadeado desenhado em código, nítido em qualquer escala |
| `sharingType = .none` | `SetWindowDisplayAffinity(WDA_EXCLUDEFROMCAPTURE)` *(em breve)* |
| `org.nspasteboard.ConcealedType` / `TransientType` | Formatos `CanIncludeInClipboardHistory`, `CanUploadToCloudClipboard` e `ExcludeClipboardContentFromMonitorProcessing` |
| `NSOpenPanel` | `GetOpenFileNameW`, mais colar print (`CF_DIB`) da área de transferência |
| `SMAppService` (início automático) | Chave `HKCU\...\Run`, respeitando a desativação feita no Gerenciador de Tarefas |

## Segurança

- **100% offline**: sem nenhum código de rede.
- **Senha mestra**: o Argon2id (256 MiB, 3 passes) transforma a senha numa chave de 256 bits, e o cofre é criptografado com AES-256-GCM. Sem a senha, nem um programa rodando na sua conta lê as chaves. Cada tentativa de senha custa ~0,2 s e 256 MB de RAM, o que deixa a força bruta muito lenta.
- **DPAPI por fora**: o arquivo também fica preso ao seu usuário do Windows. Copiado para outro PC, ele não abre nem com a senha.
- **Detecção de adulteração**: o GCM recusa qualquer byte alterado no arquivo.
- **Área de transferência**: o código copiado não entra no histórico do Win+V nem na nuvem e é apagado após **30 s** (só se você não tiver copiado outra coisa depois). Um link `otpauth://` colado é apagado logo após a importação, porque contém a chave secreta.
- A gravação é atômica e os buffers com segredos são zerados depois do uso.
- **Limite**: enquanto o cofre está aberto, um malware com acesso à sua conta (keylogger, leitura de memória) ainda pode capturar os dados. Isso vale para qualquer gerenciador de senhas.

## Compilando

Requer Go 1.27+. Sem cgo e sem dependências fora do Go: a interface chama a API do Windows (`user32`, `gdi32`, `shell32`) diretamente.

```powershell
go test ./...

# App de bandeja (sem janela de console)
go build -ldflags "-H=windowsgui" -o WinAuthenticator.exe ./cmd/winauthenticator

# Versão de terminal
go build -o winauth-cli.exe ./cmd/winauth-cli
```

## Usando

**App de bandeja:** abra o `WinAuthenticator.exe`. O cadeado aparece na bandeja (no Windows 10, novos ícones ficam escondidos na setinha `^`: arraste-o para a barra uma vez). Clique esquerdo abre o painel; clique direito abre o menu. Em **Opções**, no rodapé do painel, ficam **Iniciar com o Windows**, **Bloquear agora** e **Sair**. Use `-bandeja` para iniciar sem abrir o painel.

Para adicionar uma conta, use **+ Adicionar conta** no painel. O jeito mais rápido: com o QR code na tela, aperte **Win+Shift+S**, selecione o QR e escolha **Colar print do QR code**.

**Versão de terminal:** dê dois cliques no `winauth-cli.exe` (modo interativo) ou arraste uma imagem de QR code para cima dele. Pelo terminal:

```powershell
.\winauth-cli.exe import qrcode.png   # importa contas de um QR code
.\winauth-cli.exe list                # códigos atualizando a cada segundo
.\winauth-cli.exe                     # modo interativo (lista todos os comandos)
```

## Esqueci a senha mestra

Sem a senha mestra não há como abrir o cofre: não existe senha reserva nem porta dos fundos, e é isso que protege as contas.

Na tela de bloqueio, **Esqueci a senha** → **Começar cofre novo** guarda o cofre atual como backup (`%APPDATA%\WinAuthenticator\vault-AAAA-MM-DD-HHMMSS.bak`) e cria um cofre vazio. Nada é apagado. Para recuperar as contas, use os códigos de recuperação de cada serviço e cadastre o 2FA de novo.

Se lembrar a senha antiga depois: feche o app, renomeie o `vault.dat` atual (se quiser guardá-lo) e renomeie o backup para `vault.dat`.

## Desempenho

Memória em uso medida no Windows 10, `go1.27`:

| Situação | RAM |
| :--- | :--- |
| Só o ícone na bandeja (bloqueado) | ~12 MB |
| Desbloqueado, 22 contas (painel aberto ou fechado) | ~16–18 MB |
| Depois de adicionar conta por arquivo de imagem | ~17 MB |
| Depois de colar um print (uma vez; não cresce com novos prints) | +~9 MB |
| Pico ao digitar a senha (Argon2id) | ~265 MB por ~0,2 s, devolvidos em seguida |

- A janela "Abrir arquivo" do Windows carrega no processo bibliotecas do shell (~28 MB) que só saem quando ele termina. Por isso ela roda numa cópia temporária do app (`-escolher-imagem`), que se encerra logo após a escolha.
- Depois de importar uma imagem, a memória dela é devolvida ao Windows na hora.
- Com o painel fechado, nada é redesenhado: os códigos só são atualizados com o painel aberto.
- Testes automáticos garantem que a memória do Argon2id é devolvida e que gerar códigos não acumula memória.

## Estrutura

| Pacote | O que faz |
| :--- | :--- |
| `internal/otp` | Base32/Hex, HMAC, Dynamic Truncation, TOTP/HOTP/Steam/Battle.net |
| `internal/importer` | Leitura de QR code, URIs `otpauth://` e migração do Google Authenticator |
| `internal/store` | Cofre com senha mestra (Argon2id + AES-GCM) e DPAPI |
| `internal/winapi` | Chamadas diretas às DLLs do Windows (janelas, desenho, bandeja) |
| `internal/ui` | Ícone na bandeja, painel e tema claro/escuro |
| `cmd/winauthenticator` | App de bandeja |
| `cmd/winauth-cli` | Versão de terminal |

## Roadmap

- [x] Geração de códigos (validada com os vetores de teste das RFCs)
- [x] Importação por QR code e Google Authenticator
- [x] Armazenamento criptografado com senha mestra
- [x] Versão de terminal
- [x] Ícone na bandeja e painel (tema claro/escuro, multimonitor, DPI, instância única)
- [x] Tela de senha e bloqueio automático após 5 minutos ou ao bloquear o Windows
- [x] Códigos no painel com contagem regressiva e rolagem
- [x] Copiar código com proteção do histórico da área de transferência e limpeza após 30 s
- [x] Adicionar por imagem, print colado ou link; recusa de duplicadas
- [x] Arquivo de removidos (restaurar / excluir com confirmação)
- [ ] Atalho global configurável
- [ ] Reordenação por arrastar
- [x] Início automático com o Windows (liga/desliga em Opções ou no menu do ícone)
- [x] Esqueci a senha: cofre novo guardando o antigo como backup
- [ ] Multi-idiomas
- [x] Ler QR code da tela (via print com Win+Shift+S)

## Licença

[MIT](LICENSE). Baseado na ideia e na lógica do [MacAuthenticator](https://github.com/wassupandre/MacAuthenticator), de [@wassupandre](https://github.com/wassupandre); todo o código deste repositório é novo, escrito em Go.
