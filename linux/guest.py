"""PID 1 helper. Only the relay and mount setup run with guest privileges."""
import fcntl
import os
from pathlib import Path
import secrets
import select
import socket
import string
import struct
import subprocess
import termios
import threading
import time
import uuid


def forward(client, vsock_port):
    try:
        transfer(client, vsock_port)
    except (BrokenPipeError, ConnectionResetError, OSError):
        pass


def transfer(client, vsock_port):
    with client, socket.socket(socket.AF_VSOCK, socket.SOCK_STREAM) as link:
        link.connect((2, vsock_port))
        while True:
            ready, _, _ = select.select([client, link], [], [], 180)
            if not ready:
                return
            for src in ready:
                data = src.recv(65536)
                if not data:
                    return
                (link if src == client else client).sendall(data)


def listen(server, vsock_port):
    while True:
        client, _ = server.accept()
        threading.Thread(target=forward, args=(client, vsock_port), daemon=True).start()


def serve_vsock(host, port, vsock_port):
    server = socket.socket()
    server.bind((host, port))
    server.listen()
    threading.Thread(target=listen, args=(server, vsock_port), daemon=True).start()


def main():
    opts = dict(x.split("=", 1) for x in Path("/proc/cmdline").read_text().split() if "=" in x)
    profile = opts.get("profile", "strict")
    # Use a fresh workspace path per session.
    ws = "/workspace/p" + "".join(secrets.choice(string.ascii_lowercase) for _ in range(8))
    Path(ws).mkdir(parents=True, exist_ok=True)
    mount_mode = "ro" if profile == "strict" else "rw"
    subprocess.run(["mount", "-t", "virtiofs", "-o", f"{mount_mode},nosuid,nodev,noexec", opts["share"], ws], check=True)
    print("BOX_WORKSPACE", ws, profile)
    serial = Path("/sys/block/vda/serial").read_text().strip()
    with open("/dev/vda", "rb") as d:
        d.seek(1024 + 104)
        print("BOX_DISK", serial, uuid.UUID(bytes=d.read(16)))
    serve_vsock("127.0.0.2", 443, 9443)
    cfg_path = {"strict": "/etc/opencode.jsonc",
                "shell": "/etc/opencode-shell.jsonc",
                "web": "/etc/opencode-web.jsonc"}[profile]
    env = dict(HOME="/home/user", PWD=ws, USER="user", LOGNAME="user", TERM="xterm-256color",
               PATH="/usr/local/bin:/usr/bin:/bin", LANG="C.UTF-8", TZ="UTC", SHELL="/bin/bash",
               OPENCODE_CONFIG=cfg_path, OPENCODE_DISABLE_PROJECT_CONFIG="1",
               OPENCODE_DISABLE_AUTOUPDATE="1", OPENCODE_DISABLE_MODELS_FETCH="1",
               OPENCODE_DISABLE_DEFAULT_PLUGINS="1", OPENCODE_DISABLE_CLAUDE_CODE="1",
               DO_NOT_TRACK="1", OTEL_SDK_DISABLED="true")
    if profile == "web":
        serve_vsock("127.0.0.1", 8080, 9080)
        proxy = "http://127.0.0.1:8080"
        no_proxy = "opencode.ai,localhost,127.0.0.1,127.0.0.2"
        env.update(HTTP_PROXY=proxy, HTTPS_PROXY=proxy, http_proxy=proxy, https_proxy=proxy,
                   NO_PROXY=no_proxy, no_proxy=no_proxy)
    cols = int(opts.get("cols", "0"))
    rows = int(opts.get("rows", "0"))
    if cols > 0 and rows > 0:
        env["COLUMNS"] = str(cols)
        env["LINES"] = str(rows)
    mode = opts["mode"]
    cmd = {"run": ["opencode", "--standalone"],
           "shell": ["bash", "--noprofile", "--norc", "-i"],
           "probe": ["python3", "-I", "-u", "/opt/probe.py", opts.get("port", "0"), profile],
           "live": ["python3", "-I", "-u", "/opt/probe.py", opts.get("port", "0"), profile, "live", opts["model"]]}[mode]
    print("BOX_READY", mode, round(time.monotonic(), 3))
    # setpriv drops privileges and keeps the no-new-privileges flag across exec.
    with open("/dev/ttyS0", "r+b", buffering=0) as tty:
        if cols > 0 and rows > 0:
            fcntl.ioctl(tty, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
        p = subprocess.run(["setsid", "--ctty", "--wait", "setpriv", "--no-new-privs",
                            "--reuid=1000", "--regid=1000", "--clear-groups", "--", *cmd],
                           cwd=ws, env=env, stdin=tty, stdout=tty, stderr=tty)
    print("BOX_EXIT", p.returncode)


main()
