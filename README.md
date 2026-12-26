# Privacy Box para OpenCode

Rode o [OpenCode](https://opencode.ai) — com modelos gratuitos sem login nem chave de API, ou qualquer um dos ~330 provedores suportados — dentro de uma **bolha Linux descartável**, sem dar acesso ao resto do seu computador.

A proposta lembra o LibreWolf ou o Mullvad Browser, mas feita para agentes de IA: você escolhe uma única pasta, o programa trabalha em uma **cópia temporária** (sem montar nem tocar nos seus arquivos originais) e apaga toda a sessão quando você sai.

## Baixar (`v0.1.6-beta`)

> **Usa Windows?** Clique direto no link do instalador `.exe` na tabela abaixo — você **não** precisa clicar em **Code > Download ZIP** nem baixar o código-fonte.

| Sistema | Download direto | Como começar |
| --- | --- | --- |
| **Windows 10 e 11 (x64)** | [**⬇ Baixar instalador (.exe · 183 MB)**](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases/download/v0.1.6-beta/PrivacyBox-0.1.6-beta-x64.exe) | **1 clique** — sem WSL, sem Docker e sem admin ([ver passos](#instalar-no-windows-1-clique)) |
| **Linux (x86_64 com KVM)** | [**⬇ Baixar pacote (.tar.gz)**](https://github.com/rafaelsudbrackzimmermann/privacy-box/archive/refs/tags/v0.1.6-beta.tar.gz) · [**(.zip)**](https://github.com/rafaelsudbrackzimmermann/privacy-box/archive/refs/tags/v0.1.6-beta.zip) | Extraia (ou clone) e rode `bash linux/install-linux.sh` ([ver passos](#instalar-pelo-terminal-linux)) |
| **macOS ou Linux sem KVM** | [**Guia por SSH**](docs/guia-tecnico.md#windows-e-macos-por-ssh) | Conecta por SSH a uma máquina Linux x86_64 com KVM |

*Notas da versão e verificação de integridade: [**Release v0.1.6-beta**](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases/tag/v0.1.6-beta) · [`SHA256SUMS.txt`](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases/download/v0.1.6-beta/SHA256SUMS.txt) · [`MANIFESTO.sha256`](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases/download/v0.1.6-beta/MANIFESTO.sha256)*

> **Teste em 1 minuto sem usar seus arquivos:** tanto a tela inicial do Windows quanto a pasta [`examples/`](examples/) já trazem duas planilhas fictícias (`produtos.csv` e `vendas.csv`) prontas para você experimentar a bolha agora mesmo.

![Como funciona a Privacy Box](docs/como-funciona.svg)

<details>
<summary><strong>Ver o isolamento por baixo do capô em cada sistema</strong></summary>

| Sistema | Isolamento por baixo do capô | Código |
| --- | --- | --- |
| **Windows 10 e 11 (x64)** | Windows AppContainer + Job Object + Linux em RAM (QEMU) + proxy HTTP/HTTPS público | [`windows/`](windows/) |
| **Linux (x86_64 com KVM)** | MicroVM Cloud Hypervisor (`/dev/kvm`) + `virtiofsd` em `bubblewrap` + filtro `vsock` | [`linux/`](linux/) |
| **macOS ou Linux sem KVM** | Mesma microVM KVM rodando no host Linux remoto | [`docs/guia-tecnico.md`](docs/guia-tecnico.md#windows-e-macos-por-ssh) |

</details>

---

## Instalar no Windows (1 clique)

Funciona no **Windows 10 e Windows 11 x64** em conta comum, sem pedir permissão de administrador:

1. Baixe [**`PrivacyBox-0.1.6-beta-x64.exe`**](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases/download/v0.1.6-beta/PrivacyBox-0.1.6-beta-x64.exe) (também listado na aba **[Releases](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases)**) e execute o instalador.
2. Abra o atalho **Privacy Box** (criado na Área de Trabalho e no Menu Iniciar). Para testar rápido, mantenha o exemplo fictício já selecionado; para usar seus arquivos, clique em **Escolher pasta do computador** e selecione **Livre na cópia** ou **Somente leitura**.
3. Clique em **Iniciar bolha e abrir OpenCode App** *(a primeira abertura leva ~35–40 s por causa da varredura inicial do Windows Defender; as próximas caem para ~10–15 s)*.

O que já vem integrado no aplicativo:

- **OpenCode 2.6.7 completo em janela dedicada:** sem barra de navegador, com terminal integrado e todos os ~330 provedores liberados (OpenCode, Kilo, Anthropic, OpenAI, Google, OpenRouter e mais).
- **Terminal clássico opcional:** clique em **Abrir OpenCode Harness (Terminal)** para usar a interface de terminal com acentos em português conectada à mesma bolha.
- **Atualização em 1 clique:** o botão **Atualizar OpenCode** baixa novas versões oficiais do OpenCode na própria tela inicial, sem precisar reinstalar a Privacy Box.
- **Descarte completo ao sair:** clicar em **Encerrar e sair** desliga a sessão Linux, fecha as janelas dedicadas e apaga o perfil temporário (`%TEMP%\PrivacyBoxUI-*`) e o perfil AppContainer.

### Apareceu a tela azul do Windows Defender SmartScreen?

Por ser um projeto open source novo sem certificado comercial pago, o Windows pode mostrar o aviso **"O Windows protegeu o computador — Fornecedor desconhecido"**.

Isso **não significa que há código malicioso** — e você **não precisa confiar na palavra de ninguém**. Clique em qualquer opção abaixo se quiser verificar o instalador antes de executar:

<details>
<summary><strong>Opção 1 — Conferir o hash SHA-256 no PowerShell</strong></summary>

Rode no PowerShell (na pasta onde baixou o instalador) e compare o resultado com o arquivo `SHA256SUMS.txt` anexado à release:

```powershell
Get-FileHash .\PrivacyBox-0.1.6-beta-x64.exe -Algorithm SHA256
```

</details>

<details>
<summary><strong>Opção 2 — Validar a atestação criptográfica do GitHub Actions</strong></summary>

Se você usa a CLI oficial do GitHub (`gh`), confirme com um comando que o executável foi gerado pelo workflow público deste repositório, sem intervenção manual:

```powershell
gh attestation verify .\PrivacyBox-0.1.6-beta-x64.exe --repo rafaelsudbrackzimmermann/privacy-box
```

</details>

<details>
<summary><strong>Opção 3 — Inspecionar o código e compilar você mesmo</strong></summary>

Todo o código é aberto em [`windows/`](windows/), construído publicamente por [`.github/workflows/release-windows.yml`](.github/workflows/release-windows.yml). Veja o passo a passo de compilação e diagnóstico em [`docs/guia-windows.md`](docs/guia-windows.md).

</details>

> **Controle Inteligente de Aplicativos (Windows 11):** em PCs onde o *Smart App Control* está em modo rígido, programas sem assinatura comercial podem ser bloqueados. **Não desative as proteções do Windows** — veja os detalhes em [`docs/guia-windows.md`](docs/guia-windows.md).

---

## Instalar pelo terminal (Linux)

Em uma máquina Linux x86_64 com `/dev/kvm` ativo (usuário comum, sem rodar a caixa com `sudo`):

```bash
git clone https://github.com/rafaelsudbrackzimmermann/privacy-box.git
cd privacy-box
bash linux/install-linux.sh
./privacy-box run examples
```

Na primeira execução, o script monta a imagem da microVM conferindo hashes SHA-256 e roda a bateria local de testes. Ao abrir, escolha o modo `1`, `2` ou `3`. Para abrir outra pasta depois, passe o caminho no comando: `./privacy-box run /caminho/da/sua-pasta`.

### Teste de 1 minuto com as planilhas fictícias (Windows ou Linux)

Com a bolha aberta nos arquivos de exemplo ([`examples/`](examples/)), cole esta pergunta no chat do OpenCode:

```text
Leia produtos.csv e vendas.csv. Calcule o faturamento de cada fruta, o total e diga qual é o lote.
```

O resultado esperado é **`caju = 28, uva = 18, total = 46, lote SOL78`**. Ao terminar, use `Ctrl+D` no Linux ou clique em **Encerrar e sair** no Windows para descartar a sessão.

---

## Instalar com o seu agente

Se você já usa um agente no dia a dia (OpenCode, Claude Code, Cursor, Antigravity ou Codex), o repositório traz a skill [`instalar-privacy-box`](.opencode/skills/instalar-privacy-box/SKILL.md) pronta para checar sua máquina e guiar a instalação com você:

1. Baixe o projeto em **Code > Download ZIP** (extraindo a pasta) ou clone pelo terminal:
   ```bash
   git clone https://github.com/rafaelsudbrackzimmermann/privacy-box.git
   cd privacy-box
   ```
2. Abra essa pasta no seu agente e envie:
   ```text
   Leia o README.md, docs/guia-tecnico.md, docs/guia-windows.md e a skill em .opencode/skills/instalar-privacy-box/SKILL.md. Veja o que dá para fazer aqui no meu computador, me diga se já posso instalar direto ou o que falta, peça confirmação antes de instalar e me mostre o teste com a pasta examples.
   ```

Quem já estiver no OpenCode no Linux também pode chamar `@instalar-privacy-box` direto no chat.

---

## Modos de uso

Nos dois sistemas, tudo acontece em uma **cópia temporária** que some ao fechar — nada do que o agente alterar lá dentro modifica sua pasta original. Se quiser guardar algum arquivo criado na sessão, copie-o antes de sair.

### No Windows (`windows/`)

A cópia em RAM aceita até **128 MB por arquivo**, **512 MB no total** e **5.000 arquivos**, barrando automaticamente itens ocultos (`.env`, `.git`), links, chaves e nomes sensíveis comuns.

| Modo | O que fica liberado na cópia em RAM | Rede |
| --- | --- | --- |
| **Livre na cópia** *(padrão)* | Edição na cópia, terminal integrado no App e Harness no terminal | Proxy HTTP/HTTPS público (portas 80/443 via internet ou VPN do PC; LAN e `localhost` bloqueados) |
| **Somente leitura** | Só leitura e busca nos arquivos; edição, terminal, shell e Harness bloqueados | Mesmo proxy HTTP/HTTPS público (troca de modelos e provedores continua livre) |

### No Linux (`linux/`)

| Modo | Comando | O que fica liberado na VM | Rede |
| --- | --- | --- | --- |
| **1. Ultra privado** *(padrão)* | `./privacy-box run pasta -p strict` | Só leitura e busca nos arquivos da pasta | Apenas o modelo (`opencode.ai:443`) |
| **2. Terminal offline** | `./privacy-box run pasta -p shell` | Terminal na VM e edição na cópia da pasta | Apenas o modelo (`opencode.ai:443`) |
| **3. Shell + internet** | `./privacy-box run pasta -p web` | Terminal, edição na cópia e acesso web | Modelo + web pública (portas 80 e 443) |

---

## Limites importantes

- **Seu PC fica isolado, mas o modelo ainda roda na nuvem:** outras pastas do computador, chaves SSH, `.env`, processos locais e sua rede doméstica/corporativa ficam fora do alcance da bolha. Porém, o que você digita no chat e os arquivos que o agente ler na pasta escolhida vão para o provedor do modelo, junto com o IP da sua conexão (ou da sua VPN ativa).
- **O filtro analisa nomes, não o conteúdo interno:** arquivos com nomes ou extensões de segredo são ignorados na cópia, mas se houver uma senha ou dado pessoal escrito dentro de um `notas.txt` ou `planilha.csv` comum, ele entrará na bolha.
- **Beta aberto:** projeto livre, sem garantias, para uso por sua conta. Comece pelas planilhas de [`examples/`](examples/) e mantenha senhas, documentos pessoais e dados sensíveis fora da pasta escolhida.

---

## Documentação técnica, estrutura e licenças

- **Guia do Windows** (arquitetura AppContainer + QEMU, diagnóstico `--diagnostico`, SmartScreen e compilação): [`docs/guia-windows.md`](docs/guia-windows.md)
- **Guia do Linux e acesso SSH pelo macOS** (KVM, Cloud Hypervisor, `doctor`, `test` e `check.py`): [`docs/guia-tecnico.md`](docs/guia-tecnico.md)
- **Avisos e licenças de terceiros** (componentes empacotados e origens oficiais): [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)

<details>
<summary><strong>Ver estrutura de pastas do repositório</strong></summary>

- [`windows/`](windows/) — código-fonte em Go, interface local e empacotador NSIS da edição nativa **Windows 10/11 x64**.
- [`linux/`](linux/) — código-fonte em Python, C e Shell da edição nativa **Linux x86_64 com KVM**.
- [`docs/`](docs/) — diagrama visual e guias técnicos das edições [Windows](docs/guia-windows.md) e [Linux](docs/guia-tecnico.md).
- [`examples/`](examples/) — planilhas fictícias (`produtos.csv` e `vendas.csv`) para o teste rápido.
- [`tests/`](tests/) — verificações estáticas, testes de filtro e higiene da árvore (`python3 -B tests/check.py`).
- [`.github/workflows/`](.github/workflows/) — CI automático e build público da release Windows com atestação criptográfica.

</details>

Encontrou algum bug ou tem sugestão? Abra uma *issue* aqui no GitHub. Código próprio sob [Licença MIT](LICENSE).
