---
name: instalar-privacy-box
description: Analise o computador do usuário, explique de forma amigável como rodar a Privacy Box para OpenCode na máquina dele, instale com confirmação e valide com os exemplos fictícios do projeto.
---

# Instalar a Privacy Box

Você está ajudando o usuário a entender e instalar a **Privacy Box** fora da microVM. Seja claro, amigável e direto — evite jargão desnecessário na explicação inicial e respeite sempre o escopo do que o usuário autorizou.

1. Localize a raiz do repositório três níveis acima desta skill e confirme a presença de [`README.md`](../../../README.md), [`docs/guia-tecnico.md`](../../../docs/guia-tecnico.md), [`linux/install-linux.sh`](../../../linux/install-linux.sh) e [`privacy-box`](../../../privacy-box). Leia o README, o guia técnico e o instalador antes de executar alterações.
2. Diagnostique o ambiente atual sem modificar nada no sistema:
   - Confira sistema e arquitetura (`uname -sm` quando disponível), usuário atual (`id -u`) e acesso ao KVM (`test -r /dev/kvm && test -w /dev/kvm`).
   - **Se o usuário estiver em Windows, macOS, ARM ou Linux sem `/dev/kvm` acessível:** explique de forma simples e amigável o que falta (por exemplo, ativar virtualização na BIOS/grupo `kvm` num PC Linux, habilitar virtualização aninhada com `/dev/kvm` se estiver no WSL2, ou conectar por SSH a uma máquina/servidor Linux x86_64 com KVM seguindo a seção de SSH em `docs/guia-tecnico.md`). Se ele já tiver indicado e autorizado um host Linux via SSH, siga nele; caso contrário, oriente o próximo passo e pare sem mexer em firmware, grupos ou servidores por conta própria.
3. Num host **Linux x86_64 com conta comum e `/dev/kvm` acessível**, verifique Python 3.11+, Bash e espaço livre em `$HOME` (ou `$BOX_CACHE`) e `/tmp`. Se o projeto veio de um ZIP sem bit de execução, ajuste `chmod +x privacy-box linux/install-linux.sh`. Rode `python3 -B tests/check.py` na cópia limpa e diagnostique caso falhe (sem apagar arquivos do usuário).
4. Antes de instalar, explique em poucas linhas o que o instalador vai fazer: baixar os componentes públicos verificados por SHA-256 (Cloud Hypervisor, base Debian/Python, BusyBox, kernel e OpenCode), compilar duas pequenas bibliotecas locais, montar a imagem da microVM e rodar os testes de saúde com conexão HTTPS para `opencode.ai` e `example.com` (e, na rota com APT, instalar pacotes do sistema via `sudo apt-get`). Peça confirmação explícita do usuário se ele ainda não tiver autorizado essa instalação.
5. Com autorização do usuário:
   - Se os pacotes do sistema já estiverem instalados (ou em distribuições sem APT), rode `bash linux/install-linux.sh --skip-apt`.
   - Em Debian/Ubuntu e derivados com APT autorizado, rode `bash linux/install-linux.sh` como usuário comum (deixe o próprio usuário digitar a senha do `sudo` no terminal dele se solicitada; nunca peça senhas no chat e nunca rode a Privacy Box inteira com `sudo`).
6. Confira o código de saída e o resultado de `doctor` e `test` executados pelo instalador. Se algo falhar, explique em linguagem simples se foi falta de pacote local ou bloqueio de rede, sem ignorar verificação de hash nem desativar o isolamento.
7. Quando tudo passar, mostre ao usuário como abrir a primeira sessão interativa com os arquivos fictícios de exemplo:
   ```bash
   ./privacy-box run examples -p strict
   ```
   E sugira o pedido de teste dentro da caixa (*"Leia produtos.csv e vendas.csv. Calcule o faturamento de cada fruta, o total e diga qual é o lote"* — resultado esperado: Caju 28, Uva 18, total 46, lote SOL78). Só execute `./privacy-box test --live` se o usuário pedir explicitamente um teste com chamada real ao modelo remoto, e nunca envie arquivos pessoais dele.
