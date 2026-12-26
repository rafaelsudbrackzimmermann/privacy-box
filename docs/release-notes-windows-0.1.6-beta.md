# Privacy Box 0.1.6-beta para Windows (x64)

Chegou a primeira versão beta pública da Privacy Box para **Windows 10 e Windows 11 x64**: rode o **OpenCode 2.6.7 oficial completo** dentro de uma **bolha Linux descartável em RAM**, sem precisar de WSL, Docker ou conta de administrador — e sem expor o resto do seu computador.

## Download direto

| Sistema | Arquivo | Detalhes |
| --- | --- | --- |
| **Windows 10 e 11 (x64)** | [**⬇ Baixar `PrivacyBox-0.1.6-beta-x64.exe` (183 MB)**](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases/download/v0.1.6-beta/PrivacyBox-0.1.6-beta-x64.exe) | Instalador em 1 clique, sem WSL, Docker ou admin |
| **Linux (x86_64 com KVM)** | [**⬇ Baixar pacote `.tar.gz`**](https://github.com/rafaelsudbrackzimmermann/privacy-box/archive/refs/tags/v0.1.6-beta.tar.gz) · [**`.zip`**](https://github.com/rafaelsudbrackzimmermann/privacy-box/archive/refs/tags/v0.1.6-beta.zip) | Extraia e rode `bash linux/install-linux.sh` |

*Verificação de integridade: [`SHA256SUMS.txt`](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases/download/v0.1.6-beta/SHA256SUMS.txt) · [`MANIFESTO.sha256`](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases/download/v0.1.6-beta/MANIFESTO.sha256)*

## O que você ganha nesta versão

- **OpenCode 2.6.7 completo, sem cortes:** App oficial em janela dedicada + **Abrir OpenCode Harness (Terminal)** com suporte total a UTF-8 e acentos no Windows 10 e 11 + todos os ~330 provedores liberados (OpenCode, Kilo, Anthropic, OpenAI, Google, OpenRouter, GitHub Copilot e mais) e terminal integrado funcional.
- **Seus arquivos originais intocados:** teste direto com as planilhas fictícias que já vêm prontas na tela inicial ou clique em **Escolher pasta do computador** (até **128 MB por arquivo**, **512 MB no total** e **5.000 arquivos**). O disco do Windows nunca é montado: só uma cópia filtrada sobe para a memória RAM.
- **Dois modos claros:** **Livre na cópia** (edição e terminal liberados na cópia temporária) ou **Somente leitura** (arquivos travados contra escrita e bloqueio completo de shell, PTY, terminal integrado e Harness).
- **Filtro inteligente em português + isolamento de rede:** ignora raízes do sistema, `.env`, chaves e nomes sensíveis como `minhasenha.txt` ou `credenciais.txt` (sem barrar palavras comuns como `Resenha`, `Secretário`, `Credenciamento` ou `tokenizer`), enquanto o Windows AppContainer e o proxy HTTP/HTTPS público bloqueiam acesso à sua rede local (LAN) e ao computador.
- **Atualizável no próprio app e descartável ao sair:** o botão **Atualizar OpenCode** baixa novas versões oficiais conferindo o `SHA256SUMS` com troca segura e rollback automático (`guest.cpio.bak`). Ao clicar em **Encerrar e sair**, a VM, as janelas dedicadas, o perfil AppContainer e o perfil temporário do navegador (`%TEMP%\PrivacyBoxUI-*`, com corretor em nuvem e Microsoft Editor desativados) são encerrados e apagados.

## Como começar em 3 passos

1. Baixe [**`PrivacyBox-0.1.6-beta-x64.exe`**](https://github.com/rafaelsudbrackzimmermann/privacy-box/releases/download/v0.1.6-beta/PrivacyBox-0.1.6-beta-x64.exe) (no botão acima ou na seção **Assets** no final desta página) e execute o instalador (funciona em conta padrão do Windows, sem pedir administrador).
2. Abra o atalho **Privacy Box**. Mantenha o exemplo fictício pronto para testar em 1 minuto — ou clique em **Escolher pasta do computador** e escolha **Livre na cópia** ou **Somente leitura**.
3. Clique em **Iniciar bolha e abrir OpenCode App** *(a primeira abertura após instalar leva ~35–40 s por causa da varredura inicial do Windows Defender; nas seguintes cai para ~10–15 s)*. Ao terminar, clique em **Encerrar e sair**.

## Sobre o aviso do Windows Defender SmartScreen

Como este é um projeto open source novo sem certificado comercial Authenticode pago, o Windows pode mostrar a tela azul **"O Windows protegeu o computador — Fornecedor desconhecido"**.

Isso não indica código malicioso — e você **não precisa confiar na palavra de ninguém**. Escolha qualquer um dos 3 caminhos abaixo para conferir a autenticidade do pacote antes de abrir:

<details>
<summary><strong>1. Conferir o hash SHA-256 no PowerShell</strong></summary>

Rode no PowerShell (na pasta onde baixou o instalador) e compare o resultado com o arquivo `SHA256SUMS.txt` anexado a esta release:

```powershell
Get-FileHash .\PrivacyBox-0.1.6-beta-x64.exe -Algorithm SHA256
```

</details>

<details>
<summary><strong>2. Validar a atestação criptográfica do build (GitHub Actions)</strong></summary>

Com a CLI oficial do GitHub (`gh`), confirme criptograficamente que o instalador foi produzido pelo workflow público deste repositório:

```powershell
gh attestation verify .\PrivacyBox-0.1.6-beta-x64.exe --repo rafaelsudbrackzimmermann/privacy-box
```

</details>

<details>
<summary><strong>3. Conferir o MANIFESTO.sha256 ou compilar do código-fonte</strong></summary>

O arquivo `MANIFESTO.sha256` anexado a esta release traz o hash individual de todos os arquivos instalados. Você também pode inspecionar o código-fonte em [`windows/`](https://github.com/rafaelsudbrackzimmermann/privacy-box/tree/v0.1.6-beta/windows), conferir a receita pública em [`.github/workflows/release-windows.yml`](https://github.com/rafaelsudbrackzimmermann/privacy-box/blob/v0.1.6-beta/.github/workflows/release-windows.yml) ou compilar por conta própria seguindo [`docs/guia-windows.md`](https://github.com/rafaelsudbrackzimmermann/privacy-box/blob/v0.1.6-beta/docs/guia-windows.md).

</details>

## Documentação e edição Linux

- Visão geral, teste rápido e limites importantes: [`README.md`](https://github.com/rafaelsudbrackzimmermann/privacy-box/blob/v0.1.6-beta/README.md)
- Guia técnico, diagnóstico (`--diagnostico`) e compilação no Windows: [`docs/guia-windows.md`](https://github.com/rafaelsudbrackzimmermann/privacy-box/blob/v0.1.6-beta/docs/guia-windows.md)
- Edição nativa para Linux x86_64 com KVM: [`docs/guia-tecnico.md`](https://github.com/rafaelsudbrackzimmermann/privacy-box/blob/v0.1.6-beta/docs/guia-tecnico.md)
