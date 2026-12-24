# Privacy Box para OpenCode

Analise arquivos com o OpenCode em uma microVM Linux descartável. Você escolhe uma pasta, a Privacy Box prepara uma cópia filtrada e o OpenCode abre dentro da VM. Por padrão, a cópia é somente leitura. Ao sair normalmente, a sessão e suas edições são descartadas.

**Beta. Use por sua conta e risco, sem garantias. A Privacy Box não oferece anonimato.** O serviço remoto pode receber o que você digitar, nomes e conteúdo de arquivos, resultados de ferramentas, metadados e o IP de saída. Não há VPN integrada. Se os dados precisam ficar só na sua máquina, evite enviá-los a um modelo remoto.

| Onde você está | Como começar |
| --- | --- |
| Linux x86_64 com KVM | [Confira o host](#requisitos-do-host), [baixe o projeto](#baixar-do-github) e [instale](#instalar-no-linux). |
| Windows | [Conecte-se pelo PowerShell](#windows). |
| Mac | [Conecte-se pelo Terminal](#macos). |
| Linux sem KVM ou arquitetura ARM | Use um [host Linux remoto](#acesso-por-ssh) compatível. |

## Acesso por SSH

O programa roda em **Linux x86_64 com KVM**. Windows e macOS podem controlar uma sessão pelo terminal. Não há instalador nativo para esses sistemas. Um terminal Linux, WSL ou uma VM genérica, por si só, não assegura acesso a KVM.

Escolha um computador Linux de confiança com SSH já disponível e uma conta comum. Se o computador já for uma VM, o provedor precisa expor virtualização aninhada e o sistema convidado precisa disponibilizar KVM. Troque `usuario` e `servidor` pelos dados da sua conta remota. Confira a impressão digital da chave do servidor com o administrador por um canal confiável antes de aceitá-la.

### Windows

1. Abra o PowerShell e execute `ssh -V`. Se faltar o comando, instale o **Cliente OpenSSH** em Recursos Opcionais do Windows, conforme o [guia da Microsoft](https://learn.microsoft.com/pt-br/windows-server/administration/openssh/openssh_install_firstuse). Reabra o PowerShell.
2. Conecte-se com `ssh -t usuario@servidor`. A opção [`-t`](https://man.openbsd.org/ssh) pede um terminal interativo.
3. Já no prompt remoto, siga os passos de Linux abaixo, desde os requisitos até os exemplos. Ao terminar, feche o OpenCode e use `exit` para sair do SSH.

### macOS

1. Abra **Aplicativos → Utilitários → Terminal** e confira `ssh -V`. O [Terminal do Mac oferece SSH](https://support.apple.com/pt-br/guide/terminal/trml1018/mac).
2. Execute `ssh -t usuario@servidor`. A arquitetura que importa é a do Linux remoto. Esse caminho também serve para Macs com Apple Silicon.
3. Na sessão remota, siga os passos de Linux abaixo. Ao terminar, feche o OpenCode e use `exit` para voltar ao Mac.

Nos dois casos, baixe e execute o projeto **no Linux remoto**. Os caminhos, o cache e a cópia temporária ficam lá. O SSH não compartilha automaticamente pastas do seu computador. Comece com os exemplos incluídos. Se depois transferir arquivos, o host remoto e seus administradores podem ter acesso a eles. O fim da microVM não apaga o que você enviou para esse host.

## Requisitos do host

No terminal Linux, local ou remoto, confira o básico.

```bash
uname -sm
id -u
test -r /dev/kvm && test -w /dev/kvm && echo "KVM acessível" || echo "Verifique o acesso ao KVM"
df -h "$HOME" /tmp
```

Espere `Linux x86_64`, um número diferente de zero e a mensagem de acesso ao KVM. Se faltar algum requisito, resolva-o antes de instalar.

- **Virtualização** · Intel VT-x ou AMD-V ativa no firmware, [KVM](https://docs.kernel.org/virt/kvm/api.html) disponível e acesso de leitura e escrita a `/dev/kvm`. Verifique o grupo `kvm` com o administrador. Se as permissões mudarem, entre novamente na sessão. Não execute a caixa com sudo.
- **Recursos** · a VM pede 2 vCPUs e 2 GiB de memória, além do que o host usa. Reserve vários GiB livres para downloads, montagem e execução. A base ext4 tem 2 GiB de tamanho lógico. Cada sessão usa `/tmp` para uma cópia do disco e da pasta selecionada. Se `/tmp` estiver em memória, considere esse consumo.
- **Sistema** · Bash, Python 3.11 ou superior, GNU coreutils, curl, certificados CA, compilador C com cabeçalhos da libc e do Linux, [bubblewrap](https://manpages.debian.org/trixie/bubblewrap/bwrap.1.en.html) com namespaces de usuário permitidos, [virtiofsd em Rust](https://packages.debian.org/trixie/virtiofsd) com `--readonly`, e2fsprogs com `tune2fs` e [`mke2fs -d -` com libarchive](https://manpages.debian.org/trixie/e2fsprogs/mke2fs.8.en.html). A rota APT abaixo instala dependências.
- **Rede** · a instalação baixa componentes públicos e termina com testes de conectividade. Para conversar com o modelo, o host também precisa de DNS e HTTPS com saída IPv4 pública. A construção dispensa Docker. O OpenCode já vem na imagem da VM.

## Baixar do GitHub

Abra a página do projeto no GitHub e escolha uma das opções.

**Com Git**, copie a URL HTTPS em **Code → HTTPS**. No Linux, em uma pasta onde ainda não exista um diretório `privacy-box`, execute o bloco e cole a URL quando solicitado.

```bash
read -r -p "URL HTTPS do repositório: " repo
git clone -- "$repo" privacy-box && cd privacy-box
```

**Sem Git**, escolha **Code → Download ZIP**, extraia o arquivo e abra o terminal na pasta que contém este README. Preserve a pasta oculta `.opencode`. Se perdeu permissões de execução na extração, use `chmod +x privacy-box linux/install-linux.sh`. Consulte os guias do GitHub para [clonar](https://docs.github.com/pt/repositories/creating-and-managing-repositories/cloning-a-repository) ou [baixar o ZIP](https://docs.github.com/pt/repositories/working-with-files/using-files/downloading-source-code-archives).

Confira que está na raiz do projeto. Com Bash e Python já disponíveis, estes comandos rodam sem iniciar a VM nem pedir inferência.

```bash
python3 --version
./privacy-box --help
python3 -B tests/check.py
```

O último comando testa a cópia, as permissões e os filtros de rede com dados sintéticos e conexões locais. Também verifica a higiene da árvore. Em uma cópia limpa, procure `PASS hygiene` e código de saída zero.

## Instalar no Linux

Revise o [instalador](linux/install-linux.sh) e o [código de construção](linux/build.py). Escolha **uma** das rotas.

**Com APT** em um Linux recente com os pacotes disponíveis, como Debian 13, execute como usuário comum.

```bash
bash linux/install-linux.sh
```

O script chama `sudo apt-get update` e `sudo apt-get install -y` para as dependências. Ele não configura KVM nem altera grupos. Em distribuições com APT, prefira a rota abaixo se o administrador já preparou os pacotes.

**Com dependências já instaladas**, inclusive em sistemas sem APT, execute o mesmo instalador pulando a etapa de pacotes.

```bash
bash linux/install-linux.sh --skip-apt
```

Ambas as rotas compilam as bibliotecas locais e executam `build`, `doctor` e `test`, nessa ordem. O teste usa a internet e não solicita resposta de IA. Se terminar com erro, veja [como identificar a etapa](#se-algo-falhar).

O instalador usa o `cloud-hypervisor` do PATH quando existe. Se faltar, baixa o binário estático do [Cloud Hypervisor 55](https://github.com/cloud-hypervisor/cloud-hypervisor/releases/tag/v55.0) e confere o SHA-256. A construção confere também os hashes das camadas Python sobre Debian Trixie, do BusyBox, do [kernel](https://github.com/cloud-hypervisor/linux/releases/tag/ch-release-v7.2.8-20261209) e do [OpenCode 2.6.6](https://github.com/anomalyco/opencode/releases/tag/v2.6.6). O cache fica em `~/.cache/privacy-box`. Para mudá-lo, exporte `BOX_CACHE` com um caminho absoluto privado antes da instalação e mantenha o mesmo valor nas sessões seguintes.

### Instalação assistida por agente

Se já usa OpenCode **no host Linux**, abra a raiz do projeto e peça ao agente para instalar com `@instalar-privacy-box`. A [skill de instalação](.opencode/skills/instalar-privacy-box/SKILL.md) fica no [diretório de descoberta do OpenCode](https://opencode.ai/docs/skills/). Se ela não aparecer, confira se a pasta oculta veio no download e reabra o projeto. Outro agente pode ler o arquivo diretamente a seu pedido.

O agente instalador opera fora da microVM. Revise as ações no host, em especial pacotes e downloads. Digite senhas apenas no seu terminal. A instalação manual dispensa qualquer agente no host.

## Primeira sessão com exemplos

Na raiz do projeto, confira o diagnóstico e abra a pasta [examples](examples/) no perfil padrão.

```bash
./privacy-box doctor
./privacy-box run examples -p strict
```

Espere que todas as verificações de `doctor` mostrem `PASS`. O segundo comando abre o OpenCode na VM. Se quiser testar o modelo remoto, peça o faturamento por fruta, o total e o lote com base em [produtos.csv](examples/produtos.csv) e [vendas.csv](examples/vendas.csv). Os dados são fictícios.

| Produto | Unidades × preço | Resultado |
| --- | --- | ---: |
| Caju | (3 + 1) × 7 | 28 |
| Uva | 2 × 9 | 18 |
| **Total do lote SOL78** | | **46** |

Guarde apenas o que revisou antes de fechar. Use [Ctrl+D](https://opencode.ai/docs/cli/keybinds/) na tela principal do OpenCode para sair. A caixa não salva edições de volta na pasta original.

O modelo configurado é `opencode/deepseek-v4.1-flash-free`. A oferta gratuita, as cotas e as regras de retenção e treinamento podem mudar. Verifique o [catálogo e as políticas do OpenCode](https://opencode.ai/docs/console/models/) antes de enviar dados.

## Perfis e comandos

Com `./privacy-box run examples` em terminal interativo, escolha 1, 2 ou 3. Enter seleciona 1. Para pular o menu, passe `-p`. Sem terminal interativo, o padrão é `strict`.

| Perfil | Pasta na VM | Agente inicial | Saída disponível |
| --- | --- | --- | --- |
| 1 · `-p strict` | Somente leitura | Plan com leitura, busca de arquivos e busca de texto | TLS para `opencode.ai:443` |
| 2 · `-p shell` | Cópia editável | Build com terminal e edição, sem busca web nem download pela ferramenta web | TLS para `opencode.ai:443` |
| 3 · `-p web` | Cópia editável | Build com terminal, edição e ferramentas web | OpenCode e proxy para IPv4 público nas portas 80 e 443 |

**Todos os perfis permitem conexão com o OpenCode.** No perfil `web`, programas que usam o proxy podem enviar dados a outros destinos públicos. Use esse perfil apenas quando precisar desse acesso.

- `./privacy-box run examples -p shell` abre o **OpenCode** com ferramentas de terminal.
- `./privacy-box shell examples` abre o **Bash** na VM para inspeção, com a cópia somente leitura por padrão. O argumento da pasta é opcional. Para sair, digite `exit`.
- `./privacy-box run examples -p web` abre o OpenCode com acesso web ampliado.

### Preparar outra pasta

Crie uma pasta pequena e estável e coloque nela apenas cópias revisadas. Verifique comentários, abas ocultas, anexos e metadados. Troque `examples` no comando pelo caminho dessa pasta, entre aspas se houver espaços.

O [filtro de cópia](linux/box.py) rejeita a raiz e a pasta pessoal completa. Ignora arquivos e diretórios ocultos, `node_modules`, links simbólicos, arquivos com múltiplos links físicos, arquivos especiais e diretórios detectados como pontos de montagem. Exclui também nomes como `opencode.jsonc`, `AGENTS.md`, `auth.json`, `id_rsa`, `id_ed25519`, arquivos com `.env` no nome e extensões `.key`, `.pem`, `.p12` e `.pfx`.

O filtro olha nomes e tipos. **Um segredo escrito dentro de um CSV ou texto comum pode ser copiado e enviado.** Não use arquivos confidenciais. Documentos também podem conter instruções enganosas para o agente.

## Validar a instalação

| Comando | O que verifica | Acesso externo |
| --- | --- | --- |
| `python3 -B tests/check.py` | Sintaxe, cópia, política, filtros TLS e proxy, higiene | Nenhum |
| `./privacy-box doctor` | KVM, preparação da máscara de CPU, executáveis e presença dos artefatos principais | Nenhum |
| `./privacy-box test` | Quatro sessões com dados sintéticos, duas em strict, uma em shell e uma em web. Confere leitura e escrita, isolamento, rotação de identificadores, CSV e rede | HTTPS para OpenCode e, no perfil web, example.com. Sem inferência |
| `./privacy-box test --live` | Acrescenta leitura dos arquivos de teste pelo modelo e confere as respostas dos casos 4A e 4B | Envia dados sintéticos ao provedor |

O teste da VM prepara suas próprias amostras e inclui links de propósito para verificar o isolamento. A referência Python de 46 não prova que o modelo respondeu. Para o teste com inferência, procure `PASS 4A`, `PASS 4B` e saída zero. Somente nesse teste a opção `--model` seleciona outro modelo previsto na CLI, como `hy4-flash-free` ou `subq-savant-1.4-free`, se disponível.

Mantenha os logs privados. A bateria compara informações locais do host com as do convidado. O utilitário opcional [tests/outside.py](tests/outside.py) mostra usuário, caminhos, processos e informações de hardware do host. Ele não faz parte da instalação. Evite executá-lo durante gravações e não publique a saída.

## Como funciona o isolamento

1. O [lançador](linux/box.py) prepara uma cópia temporária do disco, gera um novo UUID e inicia o Cloud Hypervisor. O `virtiofsd` roda dentro do bubblewrap e compartilha a cópia filtrada com o convidado. No perfil padrão a montagem também é somente leitura.
2. O [init](linux/init) e o [auxiliar da VM](linux/guest.py) criam um ambiente com usuário comum, nome de máquina genérico, fuso UTC e pasta aleatória em `/workspace`. O sistema varia o serial do disco, o identificador da máquina e a etiqueta de compartilhamento entre sessões.
3. A VM usa apenas a interface de loopback. O [repassador no host](linux/egress.py) recebe conexões via vsock, verifica o nome solicitado no início da sessão TLS e resolve o endereço no host. O perfil web acrescenta um proxy HTTP e CONNECT. O filtro recusa IPv6, endereços privados, loopback e portas fora da lista.
4. A [configuração do convidado](linux/guest-opencode.jsonc) restringe ferramentas e desativa compartilhamento automático. O [construtor](linux/build.py) gera as variantes de edição e web. Mudar o modo ou o modelo na interface pode alterar o comportamento do cliente.

As máscaras de CPU, DMI, espaço em disco e frequência têm limites. Alguns detalhes de hardware, horários e padrões de uso ainda podem distinguir sessões. Falhas no kernel, hipervisor ou compartilhamento continuam possíveis. O descarte normal da sessão não garante apagamento seguro e uma queda pode deixar resíduos em `/tmp`.

## Se algo falhar

- **KVM ou CPU** · Confira a arquitetura, a virtualização e as permissões de `/dev/kvm`. Em host virtualizado, confirme o suporte com o provedor. Um `doctor` aprovado ainda exige o teste de inicialização.
- **Bubblewrap ou virtiofsd** · Confira as versões e a política local de namespaces de usuário. Use um host compatível se a máquina bloquear esse recurso. Preserve as proteções do sistema.
- **Imagem ou hash** · Reveja a URL, a versão e o hash no código. Um pacote fixado pode sair do ar. Não dispense a verificação de integridade. Se já tem as dependências e bibliotecas, use `./privacy-box build` para reconstruir a base após atualizar os arquivos do convidado. Repita `doctor` e `test`.
- **HTTPS, cota ou modelo indisponível** · Confira DNS, IPv4 e acesso aos serviços no host. Se `doctor` passar e a conexão falhar, corrija a rede e repita `./privacy-box test`. Se apenas a inferência falhar, verifique a disponibilidade e a cota do modelo.
- **Comando sem permissão** · Confira as permissões após extrair o ZIP e use uma pasta onde seja permitido executar programas.

[Licença MIT](LICENSE) para o código do projeto. Os componentes baixados conservam suas próprias licenças.
