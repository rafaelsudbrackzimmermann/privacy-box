# Privacy Box para OpenCode

Rode agentes gratuitos (como o DeepSeek no [OpenCode](https://opencode.ai)) sem login, sem chave de API e sem dar acesso ao resto do seu computador.

A proposta é parecida com a do LibreWolf ou do Mullvad Browser, só que para agentes de IA: o programa abre o OpenCode dentro de uma microVM Linux descartável, igual para todo mundo, copia só a pasta que você indicar e apaga a sessão quando você sai.

![Como funciona a Privacy Box](docs/como-funciona.svg)

## Instalar com o seu agente

Dentro do projeto já vem a skill [`instalar-privacy-box`](.opencode/skills/instalar-privacy-box/SKILL.md). Você pode baixar o repositório, abrir no agente que já usa (OpenCode, Claude Code, Cursor, Antigravity, Codex) e pedir para ele checar a sua máquina e instalar com você.

1. Baixe o ZIP em **Code > Download ZIP** (extraindo a pasta) ou clone pelo terminal:
   ```bash
   git clone https://github.com/rafaelsudbrackzimmermann/privacy-box.git
   cd privacy-box
   ```
2. Abra essa pasta no seu agente e mande este pedido:
   ```text
   Leia o README.md, docs/guia-tecnico.md e a skill em .opencode/skills/instalar-privacy-box/SKILL.md. Veja o que dá para fazer aqui no meu computador, me diga se já posso instalar direto ou o que falta, peça confirmação antes de instalar e me mostre o teste com a pasta examples.
   ```

Se você já estiver no OpenCode no Linux, também dá para chamar `@instalar-privacy-box` direto no chat.

## Instalar pelo terminal (Linux)

Em Linux x86_64 com KVM ativo:

```bash
git clone https://github.com/rafaelsudbrackzimmermann/privacy-box.git
cd privacy-box
bash linux/install-linux.sh
./privacy-box run examples
```

Na primeira vez, o script monta a imagem da microVM e roda os testes locais. Ao abrir, escolha o modo `1`, `2` ou `3`.

Para testar com as planilhas fictícias que vêm em [`examples/`](examples/), mande no chat do OpenCode:

```text
Leia produtos.csv e vendas.csv. Calcule o faturamento de cada fruta, o total e diga qual é o lote.
```

A conta precisa dar 28 de caju, 18 de uva e 46 no total (lote SOL78). Para fechar e descartar a VM, use `Ctrl+D`.

No Windows ou no Mac, como a microVM depende do KVM do Linux, dá para pedir orientação ao seu agente com o pedido acima ou acessar uma máquina Linux por SSH. O procedimento está no [guia técnico](docs/guia-tecnico.md#windows-e-macos-por-ssh).

## Modos de uso

Para abrir outra pasta, separe apenas os arquivos que o agente pode ver e passe o caminho no comando:

```bash
./privacy-box run /caminho/da/sua-pasta
```

| Modo | Comando | O que fica liberado na VM | Rede |
| --- | --- | --- | --- |
| 1. Ultra privado (padrão) | `./privacy-box run pasta -p strict` | Só leitura e busca nos arquivos da pasta | Só o modelo (`opencode.ai:443`) |
| 2. Terminal offline | `./privacy-box run pasta -p shell` | Terminal na VM e edição na cópia da pasta | Só o modelo (`opencode.ai:443`) |
| 3. Shell + internet | `./privacy-box run pasta -p web` | Terminal, edição na cópia e acesso web | Modelo + web pública (portas 80 e 443) |

A caixa trabalha sempre numa cópia temporária que some ao fechar, então nada do que o agente editar lá dentro altera a sua pasta original. Se quiser guardar algum arquivo gerado na sessão, copie antes de sair.

## Limites importantes

A microVM isola o seu computador (outras pastas, chaves SSH, `.env`, hardware real, processos e rede local ficam de fora), mas o modelo continua rodando na nuvem. Tudo o que você digita no chat e os arquivos que o agente ler dentro da pasta escolhida vão para o provedor do modelo, junto com o IP da sua conexão (ou da sua VPN, se estiver usando uma).

Este projeto está em beta aberto, sem garantias, para uso por sua conta. Comece pelos exemplos e deixe senhas, documentos pessoais e dados de clientes fora da pasta compartilhada.

## Guia técnico e contribuições

Os detalhes de requisitos do Linux e KVM, acesso por SSH no Windows e Mac, regras do filtro de cópia, comandos de teste (`check.py`, `doctor`, `test`) e funcionamento interno (Cloud Hypervisor, `virtiofsd` com `bubblewrap` e filtro TLS via `vsock`) estão em [`docs/guia-tecnico.md`](docs/guia-tecnico.md).

O código em [`linux/`](linux/) é curto, então vale ler direto ou pedir para o seu agente explicar o que cada arquivo faz. Se achar algum bug ou tiver sugestão, abra uma issue aqui no GitHub.

Código sob [Licença MIT](LICENSE) (os pacotes baixados na montagem da VM seguem suas próprias licenças).
