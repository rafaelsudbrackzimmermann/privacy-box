# Guia técnico — Privacy Box para OpenCode

Este documento reúne os detalhes de engenharia, requisitos de sistema, acesso remoto via SSH, regras de filtragem, validação e limites técnicos da Privacy Box. Para começar rápido, veja o [README principal](../README.md).

> **Aviso importante (Beta):** use por sua conta e risco, sem garantias. A Privacy Box isola o computador local em uma microVM, mas **não oferece anonimato**. O provedor do modelo remoto pode receber o que você digitar, nomes e conteúdo de arquivos lidos pelo agente, saídas de ferramentas, metadados e o IP de saída da conexão (não há VPN integrada). Se os dados não puderem sair da sua máquina, não use um modelo em nuvem.

## Sumário

1. [Requisitos do host Linux](#requisitos-do-host-linux)
2. [Instalação manual no Linux](#instalação-manual-no-linux)
3. [Windows e macOS (acesso por SSH)](#windows-e-macos-acesso-por-ssh)
4. [Perfis, comandos e filtro de cópia](#perfis-comandos-e-filtro-de-cópia)
5. [Validar a instalação](#validar-a-instalação)
6. [Como funciona o isolamento](#como-funciona-o-isolamento)
7. [Solução de problemas](#solução-de-problemas)

---

## Requisitos do host Linux

A microVM roda em **Linux x86_64 com KVM**. No terminal Linux (local ou remoto), confira o básico:

```bash
uname -sm
id -u
test -r /dev/kvm && test -w /dev/kvm && echo "KVM acessível" || echo "Verifique o acesso ao KVM"
df -h "$HOME" /tmp
```

Espere `Linux x86_64`, um usuário comum (UID diferente de zero) e a mensagem `KVM acessível`.

- **Virtualização:** Intel VT-x ou AMD-V ativa na BIOS/UEFI, [KVM](https://docs.kernel.org/virt/kvm/api.html) carregado e permissão de leitura e escrita em `/dev/kvm` (normalmente via grupo `kvm`; se alterar grupos, encerre e abra a sessão novamente). Não execute a Privacy Box com `sudo`.
- **Recursos:** a microVM reserva 2 vCPUs e 2 GiB de RAM, além do consumo do próprio host. Deixe vários GiB livres para downloads, imagem base (2 GiB lógicos em ext4) e execução. Cada sessão cria em `/tmp` uma cópia temporária do disco e da pasta escolhida (considere isso se `/tmp` for `tmpfs` em RAM).
- **Sistema:** Bash, Python 3.11+, GNU coreutils, `curl`, certificados CA, compilador C (`gcc`) com cabeçalhos da libc e do Linux, [`bubblewrap`](https://manpages.debian.org/trixie/bubblewrap/bwrap.1.en.html) com namespaces de usuário habilitados, [`virtiofsd` em Rust](https://packages.debian.org/trixie/virtiofsd) (com suporte a `--readonly`), e `e2fsprogs` com `tune2fs` e [`mke2fs -d -` com libarchive](https://manpages.debian.org/trixie/e2fsprogs/mke2fs.8.en.html).
- **Rede:** a construção dispensa Docker, baixa os artefatos públicos verificados por SHA-256 e executa testes de conectividade. Para conversar com o modelo, o host precisa de DNS e saída HTTPS em IPv4 público. O OpenCode já vai embutido na imagem da VM.

---

## Instalação manual no Linux

Baixe o repositório (com `git clone https://github.com/rafaelsudbrackzimmermann/privacy-box.git` ou via **Code → Download ZIP** preservando a pasta oculta `.opencode` e as permissões `chmod +x privacy-box linux/install-linux.sh`).

Antes mesmo de instalar a VM, você pode rodar a verificação estática local (exige apenas Bash e Python 3.11+, sem rede e sem VM):

```bash
python3 -B tests/check.py
```

Procure `PASS hygiene` ao final e código de saída `0`. Em seguida, revise [`linux/install-linux.sh`](../linux/install-linux.sh) e [`linux/build.py`](../linux/build.py) e escolha **uma** das rotas como usuário comum:

- **Com APT (Debian 13 / Ubuntu recente e derivados):**
  ```bash
  bash linux/install-linux.sh
  ```
  O script executa `sudo apt-get update` e `sudo apt-get install -y` apenas para os pacotes do sistema; ele não altera grupos nem mexe em configurações de KVM.

- **Com dependências já instaladas (ou outras distribuições Linux sem APT):**
  ```bash
  bash linux/install-linux.sh --skip-apt
  ```

As duas rotas compilam as pequenas bibliotecas locais (`statfs.c` e `tsc.c`) e rodam `build`, `doctor` e `test` em sequência.

O instalador aproveita o `cloud-hypervisor` do `PATH` se já existir; caso contrário, baixa o binário estático do [Cloud Hypervisor 55](https://github.com/cloud-hypervisor/cloud-hypervisor/releases/tag/v55.0) e confere o hash SHA-256. A montagem também valida os hashes SHA-256 das camadas Python sobre Debian Trixie, do BusyBox, do [kernel Linux](https://github.com/cloud-hypervisor/linux/releases/tag/ch-release-v7.2.8-20261209) e do [OpenCode 2.6.6](https://github.com/anomalyco/opencode/releases/tag/v2.6.6).

O cache padrão fica em `~/.cache/privacy-box`. Para usar outro local, exporte `BOX_CACHE=/caminho/absoluto/privado` antes de instalar e mantenha a variável nas próximas sessões.

---

## Windows e macOS (acesso por SSH)

Não há instalador nativo para Windows ou macOS porque o isolamento depende diretamente do `/dev/kvm` do kernel Linux em `x86_64`.

- **Via SSH para uma máquina Linux:** você pode controlar a Privacy Box normalmente pelo terminal do Windows ou do Mac (inclusive Apple Silicon) conectando-se por SSH a um PC ou servidor Linux x86_64 com KVM que você controle. Se esse host Linux já for uma máquina virtual/VPS, o provedor precisa expor virtualização aninhada (*nested virtualization*) com `/dev/kvm` funcional.
- **Sobre WSL2 ou VM local:** um terminal Linux no WSL2 ou numa VM local só conseguirá abrir a microVM se tiver virtualização aninhada ativa e acesso real de leitura/escrita a `/dev/kvm`, além dos pacotes acima. Caso contrário, prefira um host Linux nativo ou via SSH.

### Passo a passo por SSH

1. **No Windows:** abra o PowerShell e teste `ssh -V` (se faltar, ative o *Cliente OpenSSH* em Recursos Opcionais do Windows). Conecte-se ao seu Linux com:
   ```powershell
   ssh -t usuario@servidor
   ```
2. **No macOS:** abra **Aplicativos → Utilitários → Terminal** e conecte-se ao seu Linux com:
   ```bash
   ssh -t usuario@servidor
   ```
   *(A flag `-t` aloca o terminal interativo necessário para a interface do OpenCode.)*
3. **Já dentro do Linux remoto:** clone, instale e execute a Privacy Box lá dentro seguindo a seção [Instalação manual no Linux](#instalação-manual-no-linux). Ao terminar, feche o OpenCode (`Ctrl+D`) e digite `exit` para encerrar o SSH.

Lembre-se de que os arquivos e o cache temporário ficam no host Linux remoto (o SSH não monta pastas do seu Windows/Mac sozinho), e que o encerramento da microVM descarta a sessão da VM, mas não apaga arquivos que você tenha copiado previamente para o disco do servidor remoto.

---

## Perfis, comandos e filtro de cópia

Com `./privacy-box run examples` em terminal interativo, escolha `1`, `2` ou `3` (`Enter` escolhe `1`). Para pular o menu, use `-p`:

| Perfil | Pasta na VM | Agente inicial no OpenCode | Saída de rede permitida |
| --- | --- | --- | --- |
| `1` · `-p strict` | Somente leitura | `Plan` (leitura, listagem e busca de texto) | Apenas TLS para `opencode.ai:443` |
| `2` · `-p shell` | Cópia editável | `Build` (com terminal e edição, sem ferramentas web) | Apenas TLS para `opencode.ai:443` |
| `3` · `-p web` | Cópia editável | `Build` (com terminal, edição e ferramentas web) | `opencode.ai:443` + proxy HTTP/CONNECT para IPv4 público nas portas `80` e `443` |

Outros comandos úteis:
- `./privacy-box shell [pasta]` — abre um prompt **Bash** direto dentro da microVM para você mesmo inspecionar o ambiente (com a cópia em modo somente leitura por padrão; saia com `exit`).
- `./privacy-box build` — reconstrói a imagem base da microVM após ajustes nos arquivos de `linux/`.

O modelo padrão configurado em [`linux/guest-opencode.jsonc`](../linux/guest-opencode.jsonc) é `opencode/deepseek-v4.1-flash-free`. Como se trata de oferta gratuita de nuvem, disponibilidade, cotas e políticas do provedor podem mudar — consulte sempre o [catálogo e políticas do OpenCode](https://opencode.ai/docs/console/models/).

### O que o filtro de cópia bloqueia (e o que passa)

Ao preparar a cópia da pasta escolhida, [`linux/box.py`](../linux/box.py):
- **Recusa** compartilhar a raiz (`/`) ou a pasta pessoal inteira (`$HOME`).
- **Ignora automaticamente** arquivos e pastas ocultas (começados por `.`), `node_modules`, links simbólicos (`symlinks`), arquivos com múltiplos *hard links*, dispositivos/arquivos especiais e subdiretórios detectados como pontos de montagem.
- **Bloqueia por nome/extensão** arquivos como `opencode.jsonc`, `AGENTS.md`, `auth.json`, `id_rsa`, `id_ed25519`, qualquer nome contendo `.env` e extensões `.key`, `.pem`, `.p12` e `.pfx`.

**Limite do filtro:** a triagem olha nomes, extensões e tipos de arquivo — ela **não lê o conteúdo interno** dos seus documentos. Se houver uma senha, chave, CPF ou dado confidencial escrito dentro de um `.csv` ou `.txt` comum (ou em abas ocultas, comentários e metadados), ele será copiado para a VM e poderá ser lido pelo modelo remoto. Separe sempre uma pasta limpa só com cópias revisadas.

---

## Validar a instalação

| Comando | O que verifica | Acesso externo |
| --- | --- | --- |
| `python3 -B tests/check.py` | Sintaxe Bash/Python, filtro de cópia, regras de permissão, filtros TLS/proxy e higiene do repositório | Nenhum |
| `./privacy-box doctor` | Acesso ao `/dev/kvm`, máscara de CPU, binários necessários e presença dos artefatos da VM | Nenhum |
| `./privacy-box test` | Sobe 4 sessões reais da microVM com dados sintéticos (2 em `strict`, 1 em `shell`, 1 em `web`) testando leitura/escrita, isolamento, rotação de IDs e rede | HTTPS para `opencode.ai` e, no perfil `web`, `example.com` (sem chamar IA) |
| `./privacy-box test --live` | Executa inferência real com o modelo sobre os CSVs sintéticos e valida as respostas dos casos `4A` e `4B` | Envia dados sintéticos ao modelo (`--model` opcional, ex.: `hy4-flash-free`) |

> **Nota sobre `tests/outside.py`:** esse script auxiliar opcional mostra o que um processo rodando *fora* da caixa enxergaria no seu computador (usuário, hardware e processos reais do host) apenas para fins de comparação local. Ele não faz parte da instalação; como a saída contém dados reais da sua máquina, não a cole em *issues* públicas.

---

## Como funciona o isolamento

1. **MicroVM efêmera e pasta isolada:** [`linux/box.py`](../linux/box.py) cria uma cópia temporária da imagem de disco, sorteia um novo UUID e inicia o Cloud Hypervisor. O compartilhamento da cópia filtrada é servido pelo `virtiofsd` confinado dentro de um sandbox `bubblewrap` (e montado em somente leitura no modo `strict`).
2. **Ambiente padronizado:** [`linux/init`](../linux/init) e [`linux/guest.py`](../linux/guest.py) sobem a VM com usuário comum, hostname genérico, fuso UTC e diretório de trabalho aleatório dentro de `/workspace`, rotacionando serial de disco, ID da máquina e etiqueta de montagem a cada sessão.
3. **Rede sem placa externa direta (túnel `vsock`):** a microVM só possui interface `loopback`. Toda saída passa por [`linux/egress.py`](../linux/egress.py) no host via `vsock`: ele inspeciona o SNI no início da conexão TLS (liberando apenas `opencode.ai:443` nos modos `strict` e `shell`) e, no modo `web`, habilita um proxy HTTP/CONNECT que bloqueia IPv6, IPs locais/privados (`127.0.0.0/8`, `10.0.0.0/8`, `192.168.0.0/16`, link-local etc.) e portas fora de `80` e `443`.
4. **Permissões do cliente:** [`linux/guest-opencode.jsonc`](../linux/guest-opencode.jsonc) desativa compartilhamento automático de sessão e restringe as ferramentas disponíveis conforme o perfil escolhido (alterar manualmente o modo ou modelo dentro da interface pode mudar o comportamento do cliente).

**Limites conhecidos:** máscaras de CPU, DMI, tamanho de disco e frequência de clock reduzem a impressão digital, mas detalhes finos de tempo, hardware e padrão de uso ainda podem diferenciar sessões. Como em qualquer virtualização, vulnerabilidades de kernel, hipervisor ou sistema de arquivos compartilhado não são impossíveis, e uma queda abrupta de energia ou processo pode deixar arquivos temporários em `/tmp` até a próxima limpeza do sistema.

---

## Solução de problemas

- **KVM ou CPU indisponível:** verifique `uname -m` (`x86_64`), virtualização ativa na BIOS/UEFI e permissões de `/dev/kvm`. Em VPS/VM, confirme se o provedor entrega *nested virtualization*.
- **Falha no `bubblewrap` ou `virtiofsd`:** distribuições que restringem *user namespaces* não privilegiados (como certos perfis AppArmor no Ubuntu recente) podem exigir liberação para o `bwrap` funcionar.
- **Erro de download ou hash SHA-256:** confira a conexão e se algum pacote fixado mudou de URL. Nunca desative a checagem de SHA-256; se já tiver as dependências instaladas e atualizar arquivos em `linux/`, reconstrua com `./privacy-box build` e valide com `./privacy-box doctor` e `./privacy-box test`.
- **Falha de HTTPS ou cota do modelo:** se `doctor` passar mas `test` falhar na rede, verifique DNS e saída IPv4 na porta `443` do host. Se apenas a conversa com a IA falhar, confira disponibilidade e limite de cota do modelo gratuito.
- **Permissão negada ao rodar scripts:** após extrair via ZIP, restaure o bit de execução com `chmod +x privacy-box linux/install-linux.sh` em uma partição montada sem `noexec`.
