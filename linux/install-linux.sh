#!/usr/bin/env bash
set -euo pipefail
umask 077
cd -- "$(dirname -- "$0")/.."
if (( $# > 1 )) || [[ $# == 1 && $1 != --skip-apt ]]; then
    echo "Uso: bash linux/install-linux.sh [--skip-apt]" >&2
    exit 2
fi
if [[ $(uname -sm) != "Linux x86_64" || $EUID == 0 ]]; then
    echo "Use uma conta comum em Linux x86_64." >&2
    exit 1
fi
export PATH="$PATH:/usr/sbin:/sbin"
if [[ ! -r /dev/kvm || ! -w /dev/kvm ]]; then
    echo "Habilite virtualização e obtenha acesso de leitura e escrita a /dev/kvm." >&2
    exit 1
fi
if [[ ${1:-} != --skip-apt ]] && command -v apt-get >/dev/null; then
    if ! command -v sudo >/dev/null; then
        echo "Instale as dependências do README com o administrador e use --skip-apt." >&2
        exit 1
    fi
    sudo apt-get update
    sudo apt-get install -y python3 bubblewrap e2fsprogs libarchive-tools virtiofsd gcc libc6-dev curl ca-certificates
fi
cache="${BOX_CACHE:-$HOME/.cache/privacy-box}"
mkdir -p -- "$cache"
if ! command -v cloud-hypervisor >/dev/null; then
    curl -fsSL --proto '=https' --proto-redir '=https' \
      https://github.com/cloud-hypervisor/cloud-hypervisor/releases/download/v55.0/cloud-hypervisor-static \
      -o "$cache/ch.download"
    echo "ce7133bf535ed5a4e2a63ea1f26025445a5b1241f73ddfb81ff2fbcb2e803a59  $cache/ch.download" | sha256sum -c -
    install -m 700 "$cache/ch.download" "$cache/cloud-hypervisor"
fi
cc -fPIC -shared -O2 -Wall -o "$cache/statfs.so" linux/statfs.c -ldl
cc -fPIC -shared -O2 -Wall -o "$cache/tsc.so" linux/tsc.c
./privacy-box build
./privacy-box doctor
./privacy-box test
