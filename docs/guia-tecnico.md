# Guia técnico da Privacy Box

Este documento reúne os requisitos de sistema, acesso remoto via SSH, regras de filtragem, testes e funcionamento interno da Privacy Box. Para o uso rápido, veja o [README principal](../README.md).

Aviso (Beta): use por sua conta e risco, sem garantias. A Privacy Box isola o computador local em uma microVM, mas não oferece anonimato na rede. O provedor do modelo remoto recebe o que você digitar, os arquivos que o agente ler, saídas de ferramentas e o IP da conexão (não há VPN integrada). Se um arquivo não puder sair da sua máquina, não envie para um modelo em nuvem.

## Sumário

1. [Requisitos do host Linux](#requisitos-do-host-linux)
2. [Instalação manual no Linux](#instalação-manual-no-linux)
3. [Windows e macOS por SSH](#windows-e-macos-por-ssh)
4. [Perfis, comandos e filtro de cópia](#perfis-comandos-e-filtro-de-cópia)
5. [Validar a instalação](#validar-a-instalação)
6. [Como funciona o isolamento](#como-funciona-o-isolamento)
7. [Solução de problemas](#solução-de-problemas)

## Requisitos do host Linux

A microVM roda em Linux x86_64 com KVM. No terminal Linux (local ou remoto), confira o básico:

```bash
uname -sm
id -u
test -r /dev/kvm && test -w /dev/kvm && echo "KVM acessível" || echo "Verifique o acesso ao KVM"
df -h "$HOME" /tmp
```

O esperado é `Linux x86_64`, um usuário comum (UID diferente de zero) e `KVM acessível`.

- Virtualização: Intel VT-x ou AMD-V ativa na BIOS/UEFI, [KVM](https://docs.kernel.org/virt/kvm/api.html) carregado e permissão de leitura e escrita em `/dev/kvm` (normalmente pelo grupo `kvm`; se mudar grupos, abra uma nova sessão). Não rode a Privacy Box com `sudo`.
- Recursos: a microVM usa 2 vCPUs e 2 GiB de RAM, fora o consumo do host. Deixe alguns GiB livres para downloads, imagem base (2 GiB lógicos em ext4) e execução. Cada sessão cria em `/tmp` uma cópia temporária do disco e da pasta escolhida (leve isso em conta se `/tmp` estiver em RAM).
- Sistema: Bash, Python 3.11+, GNU coreutils, `curl`, certificados CA, compilador C (`gcc`) com cabeçalhos da libc e do Linux, [`bubblewrap`](https://manpages.debian.org/trixie/bubblewrap/bwrap.1.en.html) com namespaces de usuário habilitados, [`virtiofsd` em Rust](https://packages.debian.org/trixie/virtiofsd) com suporte a `--readonly`, e `e2fsprogs` com `tune2fs` e [`mke2fs -d -` com libarchive](https://manpages.debian.org/trixie/e2fsprogs/mke2fs.8.en.html).
- Rede: a montagem não usa Docker, baixa os pacotes públicos conferindo SHA-256 e testa a conectividade. Para conversar com o modelo, o host precisa de DNS e saída HTTPS em IPv4 público. O OpenCode já vai dentro da imagem da VM.

## Instalação manual no Linux

Baixe o repositório com `git clone https://github.com/rafaelsudbrackzimmermann/privacy-box.git` ou em **Code > Download ZIP** (mantendo a pasta oculta `.opencode` e as permissões `chmod +x privacy-box linux/install-linux.sh`).

Antes de montar a VM, dá para rodar a checagem estática local (usa só Bash e Python 3.11+, sem rede e sem VM):

```bash
python3 -B tests/check.py
```

Confirme `PASS hygiene` no final e saída `0`. Depois revise [`linux/install-linux.sh`](../linux/install-linux.sh) e [`linux/build.py`](../linux/build.py) e escolha uma das opções como usuário comum:

Em Debian 13, Ubuntu recente e derivados com APT:

```bash
bash linux/install-linux.sh
```

O script chama `sudo apt-get update` e `sudo apt-get install -y` apenas para instalar dependências do sistema, sem mexer em grupos nem configurar KVM.

Se as dependências já estiverem instaladas (ou em distribuições sem APT):

```bash
bash linux/install-linux.sh --skip-apt
```

Nos dois casos o instalador compila as bibliotecas locais (`statfs.c` e `tsc.c`) e executa `build`, `doctor` e `test`.

Se `cloud-hypervisor` já estiver no `PATH`, ele é reaproveitado; se não estiver, o script baixa o binário estático do [Cloud Hypervisor 55](https://github.com/cloud-hypervisor/cloud-hypervisor/releases/tag/v55.0) e confere o SHA-256. A construção também confere os hashes SHA-256 das camadas Python sobre Debian Trixie, do BusyBox, do [kernel Linux](https://github.com/cloud-hypervisor/linux/releases/tag/ch-release-v7.2.8-20261209) e do [OpenCode 2.6.6](https://github.com/anomalyco/opencode/releases/tag/v2.6.6).

O cache fica em `~/.cache/privacy-box`. Para mudar o caminho, defina `BOX_CACHE=/caminho/absoluto/privado` antes de instalar e mantenha a mesma variável nas sessões seguintes.

## Windows e macOS por SSH

Para **Windows 10 e 11 x64** existe instalador nativo de 1 clique em [`windows/`](../windows/) (veja o [guia técnico do Windows](guia-windows.md)), sem precisar de KVM ou SSH. Para **macOS** (ou se preferir rodar a microVM Linux `/dev/kvm` em um servidor remoto), use o acesso por SSH abaixo.

Você pode usar a Privacy Box pelo terminal do Windows ou do Mac (inclusive Apple Silicon) entrando por SSH em um PC ou servidor Linux x86_64 com KVM. Se esse Linux remoto também for uma VM ou VPS, o provedor precisa liberar virtualização aninhada com `/dev/kvm` acessível. O mesmo vale para WSL2 ou VM local: só funcionam se tiverem virtualização aninhada ativa com leitura e escrita em `/dev/kvm`.

Para conectar por SSH:

1. No Windows, abra o PowerShell, confira `ssh -V` (se faltar, ative o Cliente OpenSSH nos Recursos Opcionais do Windows) e rode `ssh -t usuario@servidor`.
2. No macOS, abra o Terminal (`Aplicativos > Utilitários > Terminal`) e rode `ssh -t usuario@servidor`. O `-t` abre o terminal interativo que o OpenCode precisa.
3. Já no Linux remoto, instale e rode a Privacy Box conforme a seção anterior. Ao terminar, saia do OpenCode com `Ctrl+D` e feche o SSH com `exit`.

Os arquivos e o cache temporário ficam na máquina Linux remota (o SSH não compartilha pastas locais automaticamente). Fechar a microVM apaga a sessão temporária da VM, mas não remove arquivos que você tenha enviado antes para o disco daquele servidor.

## Perfis, comandos e filtro de cópia

Ao rodar `./privacy-box run examples` em terminal interativo, escolha `1`, `2` ou `3` (`Enter` seleciona `1`), ou passe `-p` direto no comando:

| Perfil | Pasta na VM | Agente inicial no OpenCode | Saída de rede |
| --- | --- | --- | --- |
| 1 (`-p strict`) | Somente leitura | `Plan` (leitura, listagem e busca de texto) | Apenas TLS para `opencode.ai:443` |
| 2 (`-p shell`) | Cópia editável | `Build` (terminal e edição, sem ferramentas web) | Apenas TLS para `opencode.ai:443` |
| 3 (`-p web`) | Cópia editável | `Build` (terminal, edição e ferramentas web) | `opencode.ai:443` + proxy HTTP/CONNECT para IPv4 público nas portas 80 e 443 |

 Outros comandos:
- `./privacy-box shell [pasta]`: abre um Bash direto na microVM para inspeção manual, com a cópia em somente leitura por padrão (saia com `exit`).
- `./privacy-box build`: reconstrói a imagem base da microVM depois de alterações em `linux/`.

O modelo padrão em [`linux/guest-opencode.jsonc`](../linux/guest-opencode.jsonc) é `opencode/deepseek-v4.1-flash-free`. Como é uma oferta gratuita na nuvem, disponibilidade, cotas e regras do provedor podem mudar. Consulte o [catálogo e políticas do OpenCode](https://opencode.ai/docs/console/models/).

### Filtro de cópia da pasta

Quando copia a pasta escolhida para a sessão temporária, [`linux/box.py`](../linux/box.py):
- Recusa a raiz (`/`) e a pasta pessoal inteira (`$HOME`).
- Ignora arquivos e diretórios ocultos (iniciados por `.`), `node_modules`, links simbólicos, arquivos com múltiplos links físicos, arquivos especiais e pontos de montagem.
- Bloqueia nomes como `opencode.jsonc`, `AGENTS.md`, `auth.json`, `id_rsa`, `id_ed25519`, qualquer nome com `.env` e extensões `.key`, `.pem`, `.p12` e `.pfx`.

Esse filtro analisa apenas nomes, extensões e tipos de arquivo, sem ler o texto interno dos documentos. Se existir uma senha, chave ou dado pessoal escrito dentro de um `.csv` ou `.txt` comum (ou em abas ocultas e metadados), o arquivo será copiado para a VM e poderá ser lido pelo modelo. Use sempre uma pasta separada só com arquivos revisados.

## Validar a instalação

| Comando | O que confere | Rede externa |
| --- | --- | --- |
| `python3 -B tests/check.py` | Sintaxe Bash/Python, filtro de cópia, permissões, filtros TLS/proxy e higiene da árvore | Nenhuma |
| `./privacy-box doctor` | `/dev/kvm`, máscara de CPU, binários necessários e artefatos da VM | Nenhuma |
| `./privacy-box test` | Quatro sessões da microVM com dados sintéticos (duas em `strict`, uma em `shell`, uma em `web`), testando isolamento, rotação de IDs e rede | HTTPS para `opencode.ai` e, no perfil `web`, `example.com` (sem inferência) |
| `./privacy-box test --live` | Leitura real dos CSVs sintéticos pelo modelo para conferir os casos `4A` e `4B` | Envia dados sintéticos ao modelo (`--model` opcional, como `hy4-flash-free`) |

O script opcional `tests/outside.py` serve apenas para comparar localmente o que aparece fora da caixa no host (usuário, hardware e processos reais). Ele não entra na instalação; não cole a saída dele em issues públicas porque ela mostra dados da sua máquina.

## Como funciona o isolamento

1. [`linux/box.py`](../linux/box.py) cria uma cópia temporária do disco, gera um novo UUID e sobe o Cloud Hypervisor. O `virtiofsd` roda isolado dentro do `bubblewrap` servindo a cópia filtrada da pasta (em somente leitura no modo `strict`).
2. [`linux/init`](../linux/init) e [`linux/guest.py`](../linux/guest.py) iniciam a VM com usuário comum, hostname genérico, fuso UTC e pasta aleatória em `/workspace`, trocando serial de disco, ID da máquina e etiqueta de montagem a cada execução.
3. A microVM só tem interface `loopback`. As conexões saem via `vsock` passando por [`linux/egress.py`](../linux/egress.py) no host, que confere o SNI da conexão TLS (aceitando só `opencode.ai:443` nos modos `strict` e `shell`). No modo `web`, entra também um proxy HTTP/CONNECT que barra IPv6, IPs privados/locais (`127.0.0.0/8`, `10.0.0.0/8`, `192.168.0.0/16`, link-local) e portas diferentes de `80` e `443`.
4. [`linux/guest-opencode.jsonc`](../linux/guest-opencode.jsonc) desliga o compartilhamento automático de sessão e limita as ferramentas de acordo com o perfil (mudar manualmente o modo ou modelo dentro da interface pode alterar o comportamento do cliente).

Limites técnicos: máscaras de CPU, DMI, tamanho de disco e clock reduzem a identificação da máquina, mas tempos, detalhes de hardware e padrão de uso ainda podem diferenciar sessões. Falhas no kernel, hipervisor ou compartilhamento continuam possíveis, e uma queda brusca pode deixar arquivos temporários em `/tmp` até a limpeza do sistema.

## Solução de problemas

- KVM ou CPU: confira `uname -m` (`x86_64`), virtualização ligada na BIOS/UEFI e acesso a `/dev/kvm`. Em VPS ou VM, confirme se há virtualização aninhada.
- `bubblewrap` ou `virtiofsd`: em distribuições que bloqueiam namespaces de usuário não privilegiados (como perfis AppArmor de versões recentes do Ubuntu), libere o recurso para o `bwrap` rodar.
- Download ou hash SHA-256: verifique a rede e se algum link fixado mudou. Não remova a verificação de hash; para reconstruir a imagem após editar arquivos em `linux/`, use `./privacy-box build` e rode `./privacy-box doctor` e `./privacy-box test`.
- HTTPS ou cota do modelo: se `doctor` passar e `test` falhar na rede, confira DNS e saída IPv4 na porta `443` do host. Se só a resposta da IA falhar, confira disponibilidade e cota do modelo gratuito.
- Permissão ao executar: depois de extrair um ZIP, rode `chmod +x privacy-box linux/install-linux.sh` em uma pasta que permita execução.
