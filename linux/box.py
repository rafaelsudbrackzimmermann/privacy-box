import argparse
from contextlib import ExitStack, contextmanager
import ctypes
import fcntl
import os
from pathlib import Path
import platform
import secrets
import shlex
import shutil
import stat
import struct
import subprocess as sp
import sys
import tempfile
import time

from build import CACHE, ROOT, build
from egress import Proxy, Relay, Tunnel

VIRTIO = next((p for p in [shutil.which("virtiofsd"), "/usr/libexec/virtiofsd",
    "/usr/lib/virtiofsd", "/usr/lib/qemu/virtiofsd"] if p and os.access(p, os.X_OK)), None)
CH = shutil.which("cloud-hypervisor") or str(CACHE/"cloud-hypervisor")

PLATFORM_DMI = ("system_manufacturer=Generic,system_product_name=Workstation,"
                "system_version=1.0,system_family=Generic,system_sku_number=None")


class _CpuidEntry(ctypes.Structure):
    _fields_ = [("function", ctypes.c_uint32), ("index", ctypes.c_uint32), ("flags", ctypes.c_uint32),
                ("eax", ctypes.c_uint32), ("ebx", ctypes.c_uint32), ("ecx", ctypes.c_uint32),
                ("edx", ctypes.c_uint32), ("padding", ctypes.c_uint32 * 3)]


class _Cpuid2(ctypes.Structure):
    _fields_ = [("nent", ctypes.c_uint32), ("padding", ctypes.c_uint32), ("entries", _CpuidEntry * 256)]


def cpu_mask_args():
    buf = _Cpuid2()
    buf.nent = 256
    with open("/dev/kvm", "rb+") as k:
        fcntl.ioctl(k, 0xc008ae05, buf)
    sup = {(buf.entries[i].function, buf.entries[i].index): buf.entries[i] for i in range(buf.nent)}
    e0 = sup[(0, 0)]
    vendor = struct.pack("<3I", e0.ebx, e0.edx, e0.ecx)
    bit = lambda n: 1 << n
    f1_edx = 0x178bfbff
    f1_ecx = sum(bit(n) for n in (0,1,9,12,13,17,19,20,21,22,23,24,25,26,27,28,29,30,31))
    f7_ebx = sum(bit(n) for n in (0,3,5,7,8,9,10,18,19,20))
    f7_ecx = bit(2)
    f7_edx = sum(bit(n) for n in (10,26,27,31))
    x1_ecx = sum(bit(n) for n in (0,5,8))
    x1_edx = sum(bit(n) for n in (11,20,27,29))
    e1 = sup[(1, 0)]
    e6 = sup.get((6, 0))
    e7 = sup.get((7, 0))
    ex1 = sup.get((0x80000001, 0))
    ex8 = sup.get((0x80000008, 0))
    ed0 = sup.get((0xd, 0))
    ed1 = sup.get((0xd, 1))
    x8_eax = ((ex8.eax & 0xff00) if ex8 else 0x3000) | 40
    if vendor == b"GenuineIntel":
        brand = b"Intel Core Processor (Skylake, IBRS, no TSX)".ljust(48, b"\0")
        xsave_eax = (ed0.eax & 7) if ed0 else 7
        xsave_sz = 0x340 if (xsave_eax & 4) else 0x240
        ov = [
            (0, 0, 0xd, e0.ebx, e0.ecx, e0.edx),
            (1, 0, 0x000506e3, 0x00020800, (e1.ecx & f1_ecx) | bit(31), e1.edx & f1_edx),
            (2, 0, 1, 0, 0x4d, 0x002c307d),
            (4, 0, (1<<26)|0x121, 0x01c0003f, 63, 1),
            (4, 1, (1<<26)|0x122, 0x01c0003f, 63, 1),
            (4, 2, (1<<26)|0x143, 0x03c0003f, 4095, 1),
            (4, 3, (1<<26)|(1<<14)|0x163, 0x03c0003f, 16383, 6),
            (4, 4, 0, 0, 0, 0),
            (6, 0, (e6.eax & 4) if e6 else 0, 0, 0, 0),
            (7, 0, 0, (e7.ebx & f7_ebx) if e7 else 0, (e7.ecx & f7_ecx) if e7 else 0, (e7.edx & f7_edx) if e7 else 0),
            (7, 1, 0, 0, 0, 0),
            (7, 2, 0, 0, 0, 0),
            (0xd, 0, xsave_eax, xsave_sz, xsave_sz, 0),
            (0xd, 1, (ed1.eax & 7) if ed1 else 0, 0, 0, 0),
            (0x15, 0, 0, 0, 0, 0),
            (0x16, 0, 0, 0, 0, 0),
            (0x80000000, 0, 0x80000008, 0, 0, 0),
            (0x80000001, 0, 0, 0, (ex1.ecx & x1_ecx) if ex1 else 0, (ex1.edx & x1_edx) if ex1 else 0),
            (0x80000005, 0, 0, 0, 0, 0),
            (0x80000006, 0, 0, 0, 0x10008040, 0),
            (0x80000007, 0, 0, 0, 0, 0),
            (0x80000008, 0, x8_eax, 0, 0, 0),
        ]
    elif vendor == b"AuthenticAMD":
        brand = b"AMD EPYC Processor".ljust(48, b"\0")
        ov = [
            (1, 0, 0x00800f12, 0x00020800, (e1.ecx & f1_ecx) | bit(31), e1.edx & f1_edx),
            (7, 0, 0, (e7.ebx & f7_ebx) if e7 else 0, (e7.ecx & f7_ecx) if e7 else 0, (e7.edx & f7_edx) if e7 else 0),
            (0x80000001, 0, 0x00800f12, 0, (ex1.ecx & x1_ecx) if ex1 else 0, (ex1.edx & x1_edx) if ex1 else 0),
            (0x80000006, 0, 0, 0, 0x02006140, 0),
            (0x80000007, 0, 0, 0, 0, 0),
            (0x80000008, 0, x8_eax, 0, 0, 0),
        ]
    else:
        brand = b"Generic x86-64 CPU".ljust(48, b"\0")
        ov = [(0x80000008, 0, x8_eax, 0, 0, 0)]
    for j in range(3):
        a, b, c, d = struct.unpack("<4I", brand[j*16:(j+1)*16])
        ov.append((0x80000002 + j, 0, a, b, c, d))
    encoded = "[" + ",".join(f"[0x{l:x},0x{s:x},0x{a:x},0x{b:x},0x{c:x},0x{d:x}]" for l,s,a,b,c,d in ov) + "]"
    return f"boot=2,max=2,nested=off,max_phys_bits=40,x-cpuid-overrides={encoded}"


def doctor():
    checks = {"Linux x86_64": platform.system()=="Linux" and platform.machine()=="x86_64",
              "non-root": os.getuid()!=0, "virtiofsd": VIRTIO, "cloud-hypervisor": os.access(CH, os.X_OK)}
    for p in ["tune2fs","mke2fs","bwrap","cp"]:
        checks[p] = shutil.which(p)
    try:
        with open("/dev/kvm", "rb+") as k:
            checks["KVM API 12"] = fcntl.ioctl(k, 0xae00) == 12
        checks["CPU mask"] = bool(cpu_mask_args())
    except OSError:
        checks["KVM API 12"] = False
        checks["CPU mask"] = False
    for p in ["statfs.so","kernel","base.raw"]:
        checks[p] = (CACHE/p).is_file()
    for k,v in checks.items():
        print("PASS" if v else "FAIL", k, v)
    if not all(checks.values()):
        raise SystemExit("Faltam requisitos. Veja linux/install-linux.sh e o README.")


def snapshot(src, dest):
    src = src.resolve(strict=True)
    if src in (Path("/"),Path.home().resolve()) or not src.is_dir() or dest.resolve().is_relative_to(src):
        raise ValueError("Escolha uma subpasta dedicada e estável")
    def fail(exc):
        raise exc
    for parent, dirs, files, fd in os.fwalk(src, onerror=fail, follow_symlinks=False):
        output = dest / Path(parent).relative_to(src)
        output.mkdir(exist_ok=True)
        output.chmod(0o700)
        dirs[:] = [d for d in dirs if not d.startswith(".") and d!="node_modules"
                   and not os.path.ismount(Path(parent)/d)]
        for name in files:
            n = name.lower()
            if n.startswith(".") or ".env" in n or n in {"opencode.json","opencode.jsonc","agents.md","claude.md",
                "id_rsa","id_ed25519","credentials","auth.json"} or n.endswith((".key",".pem",".p12",".pfx")):
                continue
            info = os.stat(name, dir_fd=fd, follow_symlinks=False)
            if not stat.S_ISREG(info.st_mode) or info.st_nlink != 1:
                continue
            with os.fdopen(os.open(name, os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK, dir_fd=fd), "rb") as source:
                if not os.path.samestat(info, os.fstat(source.fileno())):
                    raise RuntimeError("arquivo alterado durante a cópia")
                with (output/name).open("xb") as f:
                    shutil.copyfileobj(source, f)
                (output/name).chmod(0o644)


def fs_command(stage, sockets, writable=False):
    args = ["bwrap","--unshare-all","--unshare-user","--disable-userns","--die-with-parent","--new-session",
            "--uid","1000","--gid","1000","--ro-bind","/usr","/usr","--proc","/proc","--dev","/dev"]
    for d in ("/lib","/lib64","/bin"):
        if os.path.isdir(d):
            args += ["--ro-bind",d,d]
    bind_flag = "--bind" if writable else "--ro-bind"
    virtio_flags = ["--socket-path=/socks/fs","--shared-dir=/data","--sandbox=none","--cache=never","--log-level=error"]
    if not writable:
        virtio_flags.append("--readonly")
    return args + ["--bind",str(sockets),"/socks",bind_flag,str(stage),"/data",
        "--ro-bind",str(CACHE/"statfs.so"),"/mask.so","--setenv","LD_PRELOAD","/mask.so",
        "--chdir","/","--",VIRTIO,*virtio_flags]


@contextmanager
def child(argv, interactive=False, extra_env=None, quiet=False):
    if not quiet:
        print("+",shlex.join(argv),flush=True)
    env = {"PATH": os.defpath}
    if extra_env:
        env.update(extra_env)
    p = sp.Popen(argv, env=env, stdin=None if interactive else sp.DEVNULL)
    try:
        yield p
    finally:
        if p.poll() is None:
            p.terminate()
            try:
                p.wait(3)
            except sp.TimeoutExpired:
                p.kill()
                p.wait()


def vm(stage, mode, port=0, model="deepseek-v4.1-flash-free", profile="strict"):
    interactive = mode in ("shell","run")
    writable = profile in ("shell","web")
    begin = time.monotonic()
    with tempfile.TemporaryDirectory(prefix="box-",dir="/tmp") as name:
        d = Path(name)
        fs = d/"s"
        fs.mkdir()
        disk = d/"session.raw"
        sp.run(["cp","--reflink=auto","--sparse=always",CACHE/"base.raw",disk],check=True)
        disk.chmod(0o600)
        sp.run(["tune2fs","-U","random",disk],check=True)
        tag = "f"+secrets.token_hex(8)
        tty_opts = ""
        if interactive:
            try:
                sz = os.get_terminal_size()
            except OSError:
                sz = shutil.get_terminal_size((120, 40))
            tty_opts = f" cols={sz.columns} rows={sz.lines}"
        args = [CH,"--guest-reset-action","exit-vmm","--kernel",str(CACHE/"kernel"),"--cpus",cpu_mask_args(),
                "--platform",PLATFORM_DMI,
                "--memory","size=2G,shared=on","--console","off",
                "--serial","tty" if interactive else f"file={d}/serial",
                "--disk",f"path={disk},image_type=raw,serial={secrets.token_hex(10)}",
                "--fs",f"tag={tag},socket={fs}/fs","--vsock",f"cid=3,socket={d}/vs",
                "--cmdline",f"console=ttyS0 root=/dev/vda rw quiet panic=1 reboot=k share={tag} mode={mode} profile={profile} port={port} model={model}{tty_opts}"]
        ch_env = {"LD_PRELOAD": str(CACHE/"tsc.so")} if (CACHE/"tsc.so").is_file() else None
        with ExitStack() as stack:
            helper = stack.enter_context(child(fs_command(stage, fs, writable=writable), quiet=interactive))
            relay = stack.enter_context(Relay(str(d/"vs_9443"), Tunnel))
            web_relay = stack.enter_context(Relay(str(d/"vs_9080"), Proxy)) if profile == "web" else None
            for _ in range(200):
                if helper.poll() is not None:
                    raise RuntimeError("virtiofsd encerrou")
                if (fs/"fs").is_socket():
                    break
                time.sleep(.025)
            else:
                raise TimeoutError("virtiofsd")
            relay.start()
            stack.callback(relay.shutdown)
            if web_relay is not None:
                web_relay.start()
                stack.callback(web_relay.shutdown)
            start = time.monotonic()
            with child(args, interactive, ch_env, quiet=interactive) as p:
                if interactive:
                    return p.wait()
                ready = peak = 0
                serial = d/"serial"
                while p.poll() is None:
                    try:
                        status = Path(f"/proc/{p.pid}/status").read_text()
                        peak = max(peak,int(status.split("VmHWM:")[1].split()[0]))
                    except (OSError,IndexError):
                        pass
                    if not ready and serial.exists() and b"BOX_READY" in serial.read_bytes():
                        ready = time.monotonic()
                        print("TIME boot=%.3fs total_to_ready=%.3fs"%(ready-start, ready-begin),flush=True)
                    if time.monotonic()-start > (320 if ready and mode=="live" else 30):
                        print("TIMEOUT")
                        break
                    time.sleep(.05)
                output = serial.read_text(errors="replace") if serial.exists() else ""
                print(output,flush=True)
                print("METRICS peak_CH_KiB",peak,"disk_alloc_bytes",disk.stat().st_blocks*512,
                      "elapsed_s",round(time.monotonic()-begin,3),"hypervisor_rc",p.poll(),flush=True)
                if p.poll()!=0 or "BOX_EXIT 0" not in output.splitlines():
                    raise RuntimeError("falha no convidado")
                return output


def choose_profile():
    print("Escolha o perfil da microVM:")
    print("  [1] Ultra privado (padrão) — só leitura, sem shell, só OpenCode")
    print("  [2] Com Shell              — edição na cópia e conexão com OpenCode")
    print("  [3] Com Shell + Internet   — terminal, edição na cópia e web pública (sem LAN/localhost)")
    mapping = {"": "strict", "1": "strict", "strict": "strict",
               "2": "shell", "shell": "shell",
               "3": "web", "web": "web"}
    while True:
        try:
            ans = input("Perfil [1]: ").strip().lower()
        except EOFError:
            return "strict"
        if ans in mapping:
            return mapping[ans]
        print("Opção inválida. Digite 1, 2 ou 3.")


def main():
    ap = argparse.ArgumentParser(prog="privacy-box", description="OpenCode em uma microVM descartável (Linux x86_64 com KVM).")
    ap.add_argument("action",choices=["run","test","doctor","shell","build"])
    ap.add_argument("folder",type=Path,nargs="?")
    ap.add_argument("-p","--profile",choices=["strict","shell","web"],default=None,
                    help="perfil da microVM: strict (ultra privado), shell (terminal e conexão com OpenCode), web (shell + internet pública)")
    ap.add_argument("--live",action="store_true",help="em test, solicita inferência com dados sintéticos; test sem --live também usa a rede")
    ap.add_argument("--model", choices=["deepseek-v4.1-flash-free","hy4-flash-free","subq-savant-1.4-free"],
                    default="deepseek-v4.1-flash-free", help="somente para test --live")
    opt = ap.parse_args()
    os.umask(0o077)
    if os.getuid()==0:
        ap.error("Execute como usuário comum.")
    if opt.action=="build":
        return build()
    doctor()
    if opt.action=="doctor":
        return
    if opt.action=="test":
        sys.path.insert(0,str(ROOT/"tests"))
        from battery import battery
        return battery(vm,opt.live,opt.model)
    if opt.action=="run" and not opt.folder:
        ap.error("run requer uma pasta")
    profile = opt.profile
    if profile is None:
        profile = choose_profile() if (opt.action=="run" and sys.stdin.isatty()) else "strict"
    with tempfile.TemporaryDirectory(prefix="share-", dir="/tmp") as d:
        if opt.folder:
            snapshot(opt.folder,Path(d))
        Path(d).chmod(0o700)
        return vm(Path(d),opt.action,profile=profile)


if __name__=="__main__":
    sys.exit(main())
