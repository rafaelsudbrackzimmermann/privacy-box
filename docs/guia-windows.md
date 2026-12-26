# Guia técnico e de compilação — Privacy Box para Windows (x64)

Este guia explica por baixo do capô como funciona o isolamento, o diagnóstico, a verificação criptográfica e a compilação da edição nativa **Windows 10 e 11 x64** ([`windows/`](../windows/)).

- Para o uso rápido em 1 clique, veja o [README principal](../README.md).
- Para a edição Linux com KVM (e acesso SSH pelo macOS), veja [`docs/guia-tecnico.md`](guia-tecnico.md).

## Sumário

1. [Como o isolamento funciona em 4 camadas](#como-o-isolamento-funciona-em-4-camadas)
2. [Modos de uso e recursos do aplicativo](#modos-de-uso-e-recursos-do-aplicativo)
3. [Filtro de pastas e limites em memória](#filtro-de-pastas-e-limites-em-memória)
4. [Diagnóstico rápido no Windows](#diagnóstico-rápido-no-windows)
5. [Verificação de integridade, SmartScreen e Smart App Control](#verificação-de-integridade-smartscreen-e-smart-app-control)
6. [Testes e compilação a partir do código-fonte](#testes-e-compilação-a-partir-do-código-fonte)

---

## Como o isolamento funciona em 4 camadas

A edição Windows roda em conta de usuário comum — sem WSL, Hyper-V, Docker, drivers de kernel ou permissão de administrador. A proteção combina quatro barreiras independentes:

### 1. Windows AppContainer + Job Object (`windows/host/sandbox/`)

- O emulador QEMU sobe dentro de um perfil **AppContainer efêmero** sem capacidades de sistema.
- Ele recebe permissão apenas de leitura e execução na pasta instalada `runtime\` (após verificar a ausência de *reparse points* ou links simbólicos).
- Fica preso a um **Job Object** (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`), garantindo que qualquer processo filho seja encerrado imediatamente ao fechar.

### 2. Linux descartável 100% em RAM (`windows/machine/`)

- A imagem `guest.cpio` inicia direto na memória (`tmpfs`), sem placa de rede virtual (`-nic none`) e sem montar nenhum disco do Windows.
- Apenas os arquivos aprovados pelo filtro de cópia entram na bolha, enviados por um canal serial privado (`virtio-serial` + `yamux`) para `/workspace/pXXXXXXXX` em RAM.

### 3. Proxy HTTP/HTTPS público controlado (`windows/relay.go`)

- Toda saída da VM passa pelo proxy no host, usando a internet ou a VPN ativa do seu computador apenas nas portas `80` e `443` públicas.
- São bloqueados `localhost` (`127.0.0.0/8`), rede local (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`), CGNAT (`100.64.0.0/10`), metadados (`169.254.169.254`), IPv6 privado e qualquer outra porta.

### 4. Janela dedicada efêmera e limpeza completa (`windows/platform_windows.go`, `windows/server.go`)

- O aplicativo abre em modo `--app` (Edge/Chromium) usando um perfil temporário `%TEMP%\PrivacyBoxUI-*` com `Default\Preferences` geradas para desativar corretor ortográfico em nuvem, Microsoft Editor, preenchimento automático e restauração de sessão.
- As janelas do navegador dedicado e do Harness ficam vinculadas a um Job Object próprio.
- Ao clicar em **Encerrar e sair**, a VM, o navegador, o Harness, a pasta `%TEMP%\PrivacyBoxUI-*` (incluindo IndexedDB e histórico) e o perfil AppContainer são apagados. Eventuais sobras de quedas de energia marcadas com `.privacybox-owner` são removidas na próxima abertura ou pelo instalador (`--limpar`).

---

## Modos de uso e recursos do aplicativo

| Modo na tela inicial | Escrita na cópia em RAM | Terminal, Shell e Harness | Rede |
| --- | --- | --- | --- |
| **Livre na cópia** *(padrão)* | Liberada na cópia temporária (pasta original intacta) | Terminal integrado (`/api/pty` + persistente) e **Abrir OpenCode Harness (Terminal)** liberados | Proxy HTTP/HTTPS público (portas 80/443; LAN bloqueada) |
| **Somente leitura** | Bloqueada (arquivos entram sem permissão de escrita) | Proxy bloqueia com HTTP 403 `/api/shell*`, `/api/session/*/shell*`, `/api/pty*`, `/api/experimental/*terminal*` e `persistent-pty`; Harness bloqueado com HTTP 400 | Mesmo proxy HTTP/HTTPS público |

Outros recursos integrados ao lançador:

- **OpenCode 2.6.7 completo sem cortes:** clicar em **Iniciar bolha e abrir OpenCode App** abre o binário oficial com o catálogo completo de ~330 provedores (OpenCode, Kilo, Anthropic, OpenAI, Google, OpenRouter, GitHub Copilot e demais).
- **Harness com UTF-8 nativo no Windows 10 e 11:** o botão **Abrir OpenCode Harness (Terminal)** conecta o terminal clássico à mesma bolha usando `ReadConsoleW` (conversão UTF-16 → UTF-8 com acentos íntegros em português) e fecha de forma limpa no `Ctrl+C`, ao descartar a bolha ou em **Encerrar e sair**.
- **Atualizador transacional (`windows/updater.go`):** com a bolha parada, clicar em **Atualizar OpenCode** baixa o lançamento oficial mais recente de `anomalyco/opencode`, confere o `SHA256SUMS` oficial, atualiza `models.opencode.ai/api.json` e reescreve `guest.cpio` com backup `guest.cpio.bak`, rollback automático em falhas e restauração automática na abertura seguinte.

---

## Filtro de pastas e limites em memória

Ao clicar em **Escolher pasta do computador**, o inspetor (`windows/files.go`) valida a seleção antes de enviar os bytes para a RAM:

- **Limites por bolha:** até **128 MB por arquivo**, **512 MB no total** e **5.000 arquivos**.
- **Raízes do sistema bloqueadas:** recusa `C:\`, `C:\Windows`, `C:\Users`, `Program Files`, `ProgramData`, `AppData` e a pasta inteira do perfil do usuário.
- **Arquivos sensíveis ignorados:** pula itens ocultos (`.env`, `.git`), links simbólicos e *hardlinks*, extensões de chave/atalho (`.key`, `.pem`, `.p12`, `.pfx`, `.kdbx`, `.ovpn`, `.rdp`, `.lnk`, `.url`), chaves comuns (`id_rsa*`, `id_ed25519*`, `auth.json*`) e nomes sensíveis (`senha`, `password`, `token`, `secret`, `credenciais`, `cofre`).
- **Português sem falsos positivos:** palavras normais como `Resenha`, `desenhar`, `Secretaria`, `Secretário`, `Credenciamento`, `Credenciados` e `tokenizer` passam normalmente.
- **Limite importante:** o filtro verifica apenas **nomes e metadados** — ele não lê o texto interno dos arquivos.

---

## Diagnóstico rápido no Windows

Você pode testar o isolamento do AppContainer e a subida da bolha pelo Prompt de Comando, sem abrir conversa nem enviar dados a nenhum modelo:

```cmd
"%LOCALAPPDATA%\PrivacyBox\0.1.6-beta\PrivacyBox.exe" --diagnostico
```

O comando confere o bloqueio de escrita, leitura externa e conexões TCP locais dentro do AppContainer (`PASS AppContainer`) e valida a resposta da API do OpenCode 2.6.7 na sessão isolada.

- **Tempo esperado:** cerca de **35–40 s** na primeira abertura após instalar (varredura inicial do Windows Defender) e **~10–15 s** nas execuções seguintes.

---

## Verificação de integridade, SmartScreen e Smart App Control

Como as builds open source não usam certificado Authenticode comercial pago, o Windows Defender SmartScreen pode exibir o aviso **Fornecedor desconhecido**.

**Nunca desative as proteções do Windows.** Antes de executar, você pode validar o instalador no PowerShell:

```powershell
# 1. Conferir o hash SHA-256 contra o SHA256SUMS.txt anexado à release
Get-FileHash .\PrivacyBox-0.1.6-beta-x64.exe -Algorithm SHA256

# 2. Validar a atestação criptográfica do build público no GitHub Actions
gh attestation verify .\PrivacyBox-0.1.6-beta-x64.exe --repo rafaelsudbrackzimmermann/privacy-box
```

Em máquinas com **Windows 11** onde o **Controle Inteligente de Aplicativos (Smart App Control)** esteja ativo em modo rígido, o sistema pode impedir a abertura de binários ainda sem reputação comercial. Mantenha o recurso ligado; nesse cenário, prefira testar em outra máquina sem bloqueio rígido ou usar a edição Linux ([`docs/guia-tecnico.md`](guia-tecnico.md)).

---

## Testes e compilação a partir do código-fonte

A compilação cruzada do executável e a montagem do instalador rodam em **Linux x86_64** (como Ubuntu 24.04, Debian ou Arch).

### 1. Rodar os testes Go e compilar `PrivacyBox.exe`

Requer **Go 1.27.5** para reprodução exata:

```bash
cd windows
go test -count=1 -v . ./wire ./machine
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags '-s -w -H windowsgui' -o build/PrivacyBox.exe .
```

### 2. Montar o instalador NSIS Windows x64 completo

Pré-requisitos no Linux x86_64: **Go 1.27.5**, Python 3, `python3-pefile`, `nsis`, `p7zip-full`, `busybox-static` e `curl`.

1. Baixe o pacote oficial do QEMU Windows x64 para `windows/installer/qemu-w64-setup.exe`, valide o `sha512sum` contra `windows/installer/sha`, extraia em `windows/installer/raw/`, execute `python3 installer/pack.py` (a partir de `windows/`) e copie `avisos/` para `build/avisos/`.
2. Baixe o kernel PVH Linux x86_64 (`cloud-hypervisor/linux`) conferindo o SHA-256 e salve em `windows/build/runtime/kernel`.
3. Baixe o binário oficial do OpenCode Linux x64 validando o `SHA256SUMS` para `windows/machine/opencode` e o catálogo `https://models.opencode.ai/api.json` para `windows/machine/models.json`.
4. Dentro de `windows/`, gere a imagem em RAM e o instalador:
   ```bash
   sh machine/build.sh
   sh installer/release.sh
   ```
   O pacote final será gravado em `entrega/PrivacyBox-0.1.6-beta-x64.exe`.

### Como funciona o build público no GitHub Actions

Toda essa montagem está automatizada em [`.github/workflows/release-windows.yml`](../.github/workflows/release-windows.yml):

- **Fixados por URL e soma criptográfica:** instalador do QEMU Windows x64 e kernel Linux PVH.
- **Validado por `SHA256SUMS` oficial da tag:** binário Linux do OpenCode.
- **Baixados durante a execução do job:** pacotes base do Ubuntu 24.04 (`busybox-static`, `glibc`) e catálogo atualizado de modelos (`models.opencode.ai/api.json`).
- **Publicação com trava de teste:** o workflow gera atestação criptográfica de proveniência e cria a release em rascunho (`--draft`), para validação real no Windows antes de torná-la pública.

Para créditos e licenças dos componentes empacotados, consulte [`THIRD_PARTY_NOTICES.md`](../THIRD_PARTY_NOTICES.md).
