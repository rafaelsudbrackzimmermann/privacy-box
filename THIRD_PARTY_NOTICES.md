# Avisos de Terceiros e Fontes Correspondentes

O código-fonte próprio da Privacy Box (`linux/`, `windows/`, `tests/` e `privacy-box`) é distribuído sob a licença MIT ([`LICENSE`](LICENSE)).

Os instaladores e scripts de montagem utilizam componentes livres de terceiros, cada um regido por sua respectiva licença original. Na edição Windows, os textos integrais acompanham o repositório em [`windows/avisos/`](windows/avisos/) e ficam instalados em `%LOCALAPPDATA%\PrivacyBox\<versao>\avisos\`.

---

## Edição Windows x64 (`windows/`)

| Componente | Versão de referência | Licença | Origem oficial |
| --- | --- | --- | --- |
| **QEMU para Windows x64** *(executável, DLLs e firmware BIOS)* | 11.2 (build 20261218, Stefan Weil) | GPL-2.0 / LGPL-2.1 *(e licenças das DLLs incluídas, como `libdb-6.2.dll` sob AGPL-3.0, dependência de `libjack64.dll`)* | https://qemu.weilnetz.de/w64/ e https://www.qemu.org/download/ |
| **Linux Kernel** *(PVH x86_64)* | 7.2.8 (`cloud-hypervisor/linux` `ch-release-v7.2.8-20261223`) | GPL-2.0-only | https://github.com/cloud-hypervisor/linux e https://www.kernel.org/ |
| **BusyBox** *(estático x86_64)* | 1.36.1 *(pacote Ubuntu 24.04 `busybox-static` na build pública; 1.34.1 em builds Void)* | GPL-2.0-only | https://busybox.net/downloads/ e https://packages.ubuntu.com/noble/busybox-static |
| **GNU C Library (`glibc`)** e `libgcc_s` / `libstdc++` | glibc 2.39 *(Ubuntu 24.04 na build pública)* | LGPL-2.1+ / GPL-3.0 com GCC Runtime Library Exception | https://www.gnu.org/software/libc/ e https://packages.ubuntu.com/ |
| **OpenCode** | 2.6.7 *(atualizável pelo app)* | MIT | https://github.com/anomalyco/opencode |
| **Go Standard Library & `golang.org/x/sys`** | Go 1.27.5 / `x/sys` v0.38.0 | BSD-3-Clause | https://go.dev/ e https://pkg.go.dev/golang.org/x/sys |
| **HashiCorp Yamux** | v0.1.2 | MPL-2.0 | https://github.com/hashicorp/yamux |

Textos completos incluídos em [`windows/avisos/`](windows/avisos/): `GPL-2.txt`, `GPL-3.txt`, `AGPL-3.txt`, `LGPL.txt`, `Go.txt`, `OpenCode.txt`, `Yamux.txt` e `x-sys.txt`.

---

## Edição Linux x86_64 (`linux/`)

| Componente | Licença | Origem oficial |
| --- | --- | --- |
| **Cloud Hypervisor** | Apache-2.0 / BSD-3-Clause | https://github.com/cloud-hypervisor/cloud-hypervisor |
| **Linux Kernel (`cloud-hypervisor/linux`)** | GPL-2.0-only | https://github.com/cloud-hypervisor/linux |
| **BusyBox** | GPL-2.0-only | https://busybox.net/downloads/ |
| **OpenCode** | MIT | https://github.com/anomalyco/opencode |
| **`virtiofsd`** | Apache-2.0 / BSD-3-Clause | https://gitlab.com/virtio-fs/virtiofsd |
| **`bubblewrap`** | LGPL-2.0+ | https://github.com/containers/bubblewrap |

---

## Código-fonte dos componentes upstream

Os componentes de terceiros empacotados nos instaladores são distribuídos sem modificações em relação às compilações oficiais listadas acima. Nas releases geradas pelo workflow público [`.github/workflows/release-windows.yml`](.github/workflows/release-windows.yml), as URLs, versões e somas criptográficas de cada componente ficam registradas no próprio workflow e nos logs públicos do GitHub Actions.
