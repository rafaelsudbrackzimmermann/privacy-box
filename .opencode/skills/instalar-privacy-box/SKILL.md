---
name: instalar-privacy-box
description: Instale ou diagnostique a Privacy Box para OpenCode a pedido do usuário. Verifique o host Linux x86_64 com KVM, oriente o acesso via SSH pelo Windows ou macOS e valide com os exemplos sintéticos do projeto.
---

# Instalar a Privacy Box

Trabalhe no **host Linux** que executará a microVM. Este agente de instalação roda fora da proteção da caixa. Preserve o escopo do pedido. Para uma consulta sobre compatibilidade, limite-se ao diagnóstico.

1. Localize a raiz três níveis acima desta skill. Confirme a presença de [README.md](../../../README.md), [linux/install-linux.sh](../../../linux/install-linux.sh) e [privacy-box](../../../privacy-box). Leia o guia e o instalador. Execute os comandos abaixo na raiz do projeto.
2. Confira `uname -sm`, `id -u` e `test -r /dev/kvm && test -w /dev/kvm`. Exija Linux x86_64, conta comum e acesso ao KVM. No Windows, macOS, ARM ou sem KVM, siga a seção de SSH do guia. Se o usuário já indicou e autorizou um host adequado, prossiga nele. Caso contrário, informe o que falta e pare. Não crie servidores nem mude o firmware, grupos ou políticas do sistema.
3. Verifique Python 3.11 ou superior, Bash, espaço no cache e em `/tmp`. Se o ZIP perdeu permissões, execute `chmod +x privacy-box linux/install-linux.sh`. Rode `python3 -B tests/check.py` na cópia limpa. Se falhar, diagnostique antes da instalação. Não apague arquivos do usuário para limpar o teste.
4. Explique que o instalador baixa componentes, compila duas bibliotecas, cria a imagem e roda testes com rede, inclusive HTTPS para OpenCode e example.com. Em sistemas com APT, também atualiza índices e instala pacotes via sudo. Respeite as autorizações já dadas. Se faltar consentimento para esses efeitos, obtenha-o antes de prosseguir. Se a rede estiver proibida, pare após a verificação local.
5. Com dependências já provisionadas, use `bash linux/install-linux.sh --skip-apt`. Para a rota APT autorizada, use `bash linux/install-linux.sh` como usuário comum. Deixe o usuário digitar credenciais no próprio terminal se necessário. Nunca peça senhas ou chaves na conversa. Não rode a caixa inteira com sudo.
6. Confira o código de saída, os resultados de `doctor` e de `test` que o instalador já executa. Se falhar, separe erro local de falha de rede. Não ignore divergências de hash nem desative o isolamento. Retome só a etapa necessária conforme o guia. Sem máquina virtual testada, informe que a validação é parcial.
7. Informe o resultado, a etapa pendente e o próximo comando útil. Para uma demonstração solicitada, use `./privacy-box run examples -p strict` em terminal interativo. Confirme a autorização para envio ao provedor antes de fazer inferência. Reserve `test --live` para pedido explícito. Use só os CSVs fictícios e confira Caju 28, Uva 18, total 46 e lote SOL78. Não envie arquivos pessoais ou logs brutos.
