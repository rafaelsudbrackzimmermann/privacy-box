"""Build a clean disk without root, a Docker daemon or a host filesystem copy."""
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import urllib.request as web

ROOT = Path(__file__).resolve().parents[1]
CACHE = Path(os.environ.get("BOX_CACHE", Path.home()/".cache/privacy-box")).resolve()
# python:3.13-slim-trixie, linux/amd64, in layer order. No whiteouts in this set.
LAYERS = [
    "95e67d9a68c49a4851abf3fb57c4ce47e2062edebb16dd0a4bd711b40f37a13b",
    "44740977dfa3d34a6f7cd431e351d7c1b9e4db04e8ae10c500ecc517ebeb90d7",
    "6412bac4b93d3440bb6a5fd6d6c1cef7f3c61cbede27e3b9f32937480ceaad42",
    "4eff9693f1435b414630d37beac9b4d9a344001ea5021e198783314a590da22a",
]
KERNEL = "d85f99f955785774eb3630523011ea625e12f07f90bffa0cdbf2fe14f3bbd090"
CLI = "1dfee47e41065560780d544d62856e1afea41995ce7919b2790404a11242d58f2e706af18e5add220e531fca2f4a78ead6fff2dcf046de542896f30d6f2563c0"
BUSY = "598a3fd92bdafc34cd81196b2952ad36e910e47a4ecf162f8ce5e8e262598e53"


def verify(path, expected):
    h = hashlib.sha256() if len(expected) == 64 else hashlib.sha512()
    with path.open('rb') as src:
        for chunk in iter(lambda: src.read(1024 * 1024), b''):
            h.update(chunk)
    if h.hexdigest() != expected:
        raise ValueError("Digest inválido: " + path.name)
    print("OK", path.name, expected, flush=True)


def fetch(name, url, digest, headers=None):
    path = CACHE/name
    if path.exists():
        verify(path, digest)
        return path
    with tempfile.NamedTemporaryFile(dir=CACHE, delete=False) as f:
        request = web.Request(url)
        for key, value in (headers or {}).items():
            request.add_unredirected_header(key, value)
        with web.urlopen(request, timeout=90) as r:
            shutil.copyfileobj(r, f)
    tmp = Path(f.name)
    verify(tmp, digest)
    tmp.replace(path)
    return path


def download():
    fetch("kernel", "https://github.com/cloud-hypervisor/linux/releases/download/ch-release-v7.2.8-20261209/vmlinux-x86_64", KERNEL)
    fetch("busy.deb", "https://deb.debian.org/debian/pool/main/b/busybox/busybox-static_1.37.0-6+b9_amd64.deb", BUSY)
    fetch("cli-linux-x64-2.6.6.tgz", "https://registry.npmjs.org/@opencode/cli-linux-x64/-/cli-linux-x64-2.6.6.tgz", CLI)
    headers = {}
    if any(not (CACHE/x).exists() for x in LAYERS):
        with web.urlopen("https://auth.docker.io/token?service=registry.docker.io&scope=repository:library/python:pull", timeout=30) as r:
            headers["Authorization"] = "Bearer " + json.load(r)["token"]
    for digest in LAYERS:
        fetch(digest, "https://registry-1.docker.io/v2/library/python/blobs/sha256:" + digest, digest, headers)


def busybox():
    with (CACHE/"busy.deb").open("rb") as f:
        if f.read(8) != b"!<arch>\n":
            raise ValueError("deb")
        while h := f.read(60):
            length = int(h[48:58])
            data = f.read(length)
            f.read(length % 2)
            if h.startswith(b"data.tar"):
                with tarfile.open(fileobj=io.BytesIO(data)) as t:
                    return t.extractfile("./usr/bin/busybox").read()
    raise ValueError("busybox ausente")


def compose(out):
    def put(name, data, mode=0o644):
        info = tarfile.TarInfo(name)
        info.mode, info.size = mode, len(data)
        out.addfile(info, io.BytesIO(data))

    owners = {}
    for sha in LAYERS:
        with tarfile.open(CACHE/sha, "r|gz") as t:
            for item in t:
                if Path(item.name).name.startswith(".wh."):
                    raise ValueError("whiteout inesperado")
                owners[item.name] = sha
    for sha in LAYERS:
        with tarfile.open(CACHE/sha, "r|gz") as t:
            for item in t:
                if item.name in {"etc/hostname", "etc/hosts", "etc/resolv.conf", "etc/machine-id"}:
                    continue
                if not item.isdir() and owners[item.name] != sha:
                    continue
                if item.isdir():
                    if item.name not in owners:
                        continue
                    del owners[item.name]
                item.mode &= 0o1777
                out.addfile(item, t.extractfile(item) if item.isfile() else None)
    put("etc/hostname", b"workstation\n")
    put("etc/hosts", b"127.0.0.1 localhost workstation\n127.0.0.2 opencode.ai\n")
    put("etc/resolv.conf", b"")
    put("usr/bin/busybox", busybox(), 0o755)
    with tarfile.open(CACHE/"cli-linux-x64-2.6.6.tgz") as t:
        put("usr/local/bin/opencode", t.extractfile("package/bin/opencode").read(), 0o755)
    for src, dst in [("linux/init", "usr/sbin/init"), ("linux/guest.py", "opt/guest.py"),
                     ("tests/probe.py", "opt/probe.py"), ("linux/guest-opencode.jsonc", "etc/opencode.jsonc")]:
        put(dst, (ROOT/src).read_bytes(), 0o755 if dst.endswith("init") else 0o644)
    base_cfg = json.loads((ROOT/"linux/guest-opencode.jsonc").read_text())
    secret_denies = [
        {"action": "read", "resource": "*.env*", "effect": "deny"},
        {"action": "read", "resource": "*.pem", "effect": "deny"},
        {"action": "read", "resource": "*.key", "effect": "deny"},
        {"action": "browser", "resource": "*", "effect": "deny"},
    ]
    shell_cfg = dict(base_cfg, default_agent="build", websearch=False, permissions=[
        {"action": "*", "resource": "*", "effect": "allow"},
        *secret_denies,
        {"action": "webfetch", "resource": "*", "effect": "deny"},
        {"action": "websearch", "resource": "*", "effect": "deny"},
    ])
    web_cfg = dict(base_cfg, default_agent="build", websearch=True, permissions=[
        {"action": "*", "resource": "*", "effect": "allow"},
        *secret_denies,
    ])
    put("etc/opencode-shell.jsonc", (json.dumps(shell_cfg, indent=2) + "\n").encode(), 0o644)
    put("etc/opencode-web.jsonc", (json.dumps(web_cfg, indent=2) + "\n").encode(), 0o644)


def build():
    os.umask(0o077)
    CACHE.mkdir(mode=0o700, parents=True, exist_ok=True)
    download()
    with tempfile.TemporaryDirectory(dir=CACHE) as temp:
        disk = Path(temp)/"base.raw"
        with tempfile.TemporaryFile(dir=temp) as stream:
            with tarfile.open(fileobj=stream, mode="w") as out:
                compose(out)
            stream.seek(0)
            subprocess.run(["mke2fs", "-q", "-F", "-t", "ext4", "-O", "metadata_csum_seed",
                            "-d", "-", str(disk), "2G"], stdin=stream, check=True)
        disk.chmod(0o400)
        disk.replace(CACHE/"base.raw")
    print("Imagem pronta", CACHE/"base.raw")


if __name__ == "__main__":
    build()
