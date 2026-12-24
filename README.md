# Privacy Box para OpenCode

Use agentes de IA gratuitos (como o DeepSeek no [OpenCode](https://opencode.ai)) **sem login, sem chave de API e sem abrir o seu computador inteiro para o agente**.

A ideia funciona como um LibreWolf ou Mullvad Browser para agentes de IA: a Privacy Box abre o OpenCode dentro de uma microVM Linux descartável e padronizada — igual à de todo mundo —, mostra para o agente **apenas uma cópia filtrada da pasta que você escolher** e descarta a sessão inteira quando você fecha.

![Como funciona a Privacy Box e seus três modos](docs/como-funciona.svg)

---

## O jeito mais fácil: peça para o seu agente instalar pra você

O projeto já vem com a skill [`instalar-privacy-box`](.opencode/skills/instalar-privacy-box/SKILL.md) pronta. Em vez de conferir requisitos na mão, você pode pedir para o seu agente de preferência (OpenCode, Claude Code, Cursor, Antigravity, Codex...) analisar o seu computador, explicar o que dá para fazer nele e guiar a instalação passo a passo.

1. **Baixe o projeto** clicando em **Code → Download ZIP** (e extraia a pasta) ou clone pelo terminal:
   ```bash
   git clone https://github.com/rafaelsudbrackzimmermann/privacy-box.git
   cd privacy-box
   ```
2. **Abra essa pasta no seu agente** e cole este pedido:
   ```text
   Leia o README.md, o guia em docs/guia-tecnico.md e a skill em .opencode/skills/instalar-privacy-box/SKILL.md. Veja o que dá para fazer aqui no meu computador, me explique de forma simples se já posso instalar direto ou do que preciso, peça minha confirmação antes de instalar e depois me mostre como rodar o primeiro teste com os exemplos do projeto.
   ```

> Se você já estiver com o **OpenCode** aberto num computador Linux, também pode chamar direto `@instalar-privacy-box` no chat dentro da pasta do projeto.

---

## Ou direto no terminal (Linux em 3 comandos)

Se você já usa **Linux x86_64 com KVM** ativo e prefere instalar direto pelo terminal:

```bash
git clone https://github.com/rafaelsudbrackzimmermann/privacy-box.git
cd privacy-box
bash linux/install-linux.sh
./privacy-box run examples
```

Na primeira execução, o instalador monta a imagem da microVM e já roda os testes locais de saúde. Ao abrir, escolha o modo **1**, **2** ou **3** (ou passe `-p strict`, `-p shell` ou `-p web`).

Para testar na hora com os arquivos fictícios da pasta [`examples/`](examples/), cole este pedido no OpenCode que abriu dentro da caixa:

```text
Leia produtos.csv e vendas.csv. Calcule o faturamento de cada fruta, o total e diga qual é o lote.
```

O resultado certo é **28 de caju**, **18 de uva** e **46 no total**, no lote **SOL78**. Para encerrar e jogar a sessão fora, aperte `Ctrl+D`.

**Usa Windows ou Mac?** Para isolar o hardware de verdade, a microVM usa o KVM do Linux. No Windows (inclusive via WSL2 caso tenha acesso ao `/dev/kvm`) ou no Mac, o caminho mais simples é pedir para o seu agente verificar a sua máquina com o prompt acima, ou conectar por SSH a um computador/servidor Linux — veja o passo a passo no [Guia técnico](docs/guia-tecnico.md#windows-e-macos-acesso-por-ssh).

---

## Os três modos de uso

Para analisar uma pasta sua, crie uma pasta separada só com os arquivos que quer mostrar ao agente e troque `examples` pelo caminho dela:

```bash
./privacy-box run /caminho/da/sua-pasta
```

| Modo | Comando direto | O que o agente pode fazer na microVM | Rede liberada |
| --- | --- | --- | --- |
| **1 · Ultra privado** *(padrão)* | `./privacy-box run pasta -p strict` | Só lê e pesquisa os arquivos da pasta (sem terminal e sem edição) | Apenas conversa com o modelo (`opencode.ai:443`) |
| **2 · Terminal offline** | `./privacy-box run pasta -p shell` | Roda comandos no terminal da VM e edita a cópia da pasta | Apenas conversa com o modelo (`opencode.ai:443`) |
| **3 · Shell + internet** | `./privacy-box run pasta -p web` | Terminal na VM, edição na cópia e ferramentas de busca/acesso web | Modelo + acesso web público (portas 80/443) |

> Como a caixa trabalha sempre em cima de uma **cópia temporária** (que some ao fechar), qualquer edição feita pelo agente dentro da VM não altera a sua pasta original. Copie antes de sair o que quiser guardar.

---

## O que a caixa protege (e o que ela não esconde)

- **Seu PC fica de fora:** o agente roda preso na microVM e não enxerga suas outras pastas, arquivos ocultos, chaves SSH, `.env`, processos, hardware real nem aparelhos da sua rede local.
- **A nuvem continua lendo o que você envia:** tudo o que você digita no chat e os arquivos que o agente ler na pasta escolhida vão para o provedor do modelo gratuito, junto com o IP de saída da sua internet (ou da sua VPN, se estiver usando uma). A caixa protege o computador, não dá anonimato na rede.
- **Projeto em beta aberto:** use por sua conta e risco, sem garantias. Comece pelos arquivos fictícios de `examples/` e deixe senhas, documentos pessoais e dados sensíveis de clientes fora da pasta compartilhada.

---

## Quer ver por baixo do capô ou contribuir?

- **[Guia técnico completo (`docs/guia-tecnico.md`)](docs/guia-tecnico.md):** requisitos detalhados do Linux e KVM, acesso via SSH pelo Windows e Mac, regras do filtro de cópia, bateria de testes (`check.py`, `doctor`, `test`), arquitetura interna (Cloud Hypervisor, `virtiofsd` em `bubblewrap`, filtro TLS por `vsock`) e solução de problemas.
- **Audite e participe:** o código é enxuto de propósito — vale ler direto em [`linux/`](linux/) ou pedir para o seu próprio agente explicar linha por linha o que ele faz. Encontrou algum problema ou teve ideia de melhoria? Abra uma *issue* ou mande sua sugestão aqui no GitHub!

Distribuído sob a [Licença MIT](LICENSE) (os componentes baixados na montagem da VM mantêm suas respectivas licenças).
