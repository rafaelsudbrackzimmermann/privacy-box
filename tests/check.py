"""Static checks, negative relay controls and a real workspace-copy test."""
import json
import os
from pathlib import Path
import re
import socket
import ssl
import subprocess
import sys
import tempfile

root = Path(__file__).resolve().parents[1]
os.chdir(root)
sys.path.insert(0,str(root/"linux"))
from box import snapshot
from egress import Proxy, greeting, public, resolve_public


def expect(label, value):
    if not value:
        raise ValueError("FAIL "+label)
    print("PASS",label,flush=True)


for f in ["privacy-box","linux/init","linux/install-linux.sh"]:
    subprocess.run(["bash","-n",f],check=True)
    print("PASS bash -n",f)
subprocess.run(["sh","-n","linux/init"],check=True)
with tempfile.TemporaryDirectory() as temp:
    env = dict(os.environ, PYTHONPYCACHEPREFIX=temp)
    files = sorted(str(p) for d in ("tests","linux") for p in Path(d).glob("*.py"))
    subprocess.run([sys.executable,"-m","py_compile",*files],env=env,check=True)
    print("PASS py_compile",files)
    base = Path(temp)
    src = base/"sample"
    src.mkdir()
    (src/"secret.key").touch()
    (src/".env").touch()
    (src/"opencode.jsonc").touch()
    (src/"producao.env.local").touch()
    decoy = base/"outside"
    decoy.mkdir()
    (decoy/"canary").write_text("synthetic")
    (src/"outside").symlink_to(decoy/"canary")
    (src/"dir").symlink_to(decoy,target_is_directory=True)
    (src/"test.csv").touch()
    (src/"a").touch()
    os.link(src/"a",src/"b")
    snapshot(src,base/"snapshot")
    expect("snapshot",os.listdir(base/"snapshot")==["test.csv"])

expect("guest config separate", not any(Path(f).exists() for f in ("opencode.jsonc", "opencode.json")))
config = json.loads(Path("linux/guest-opencode.jsonc").read_text())
expect("config v2",config["share"]=="disabled" and config["default_agent"]=="plan"
       and config["model"]=="opencode/deepseek-v4.1-flash-free"
       and config.get("agents",{}).get("title",{}).get("disabled") is True
       and "permission" not in config)
from fnmatch import fnmatchcase
for action, resource, want in [("read","vendas.csv","allow"),("glob","*","allow"),("grep","SOL78","allow"),
                               ("read","my.key","deny"),("external_directory","/*","deny"),
                               ("shell","pwd","deny"),("edit","x","deny"),("subagent","explore","deny"),
                               ("execute","*","deny"),("webfetch","https://example.org","deny")]:
    decision=next(r["effect"] for r in reversed(config["permissions"])
                  if fnmatchcase(action,r["action"]) and fnmatchcase(resource,r["resource"]))
    expect("Plan "+action+" "+resource,decision==want)
for ip in ["127.0.0.1","10.0.0.1","172.16.0.1","192.168.1.1","169.254.1.1","100.64.0.1","0.0.0.0","224.0.0.1","::1","fd00::1"]:
    expect("deny "+ip,not public(ip))
for name in ["opencode.ai","example.org",None]:
    out = ssl.MemoryBIO()
    cli = ssl.create_default_context().wrap_bio(ssl.MemoryBIO(),out,server_hostname=name or "example.org")
    try:
        cli.do_handshake()
    except ssl.SSLWantReadError:
        pass
    a,b = socket.socketpair()
    with a,b:
        a.sendall(out.read() if name else b"GET / HTTP/1.0\r\n\r\n")
        a.shutdown(socket.SHUT_WR)
        try:
            ok = bool(greeting(b))
        except ValueError:
            ok=False
    expect("TLS filter "+str(name),ok == (name=="opencode.ai"))
for bad_target in [("127.0.0.1", 80), ("192.168.1.1", 443), ("10.0.0.1", 443), ("169.254.169.254", 80),
                   ("[::1]", 443), ("1.1.1.1", 22), ("1.1.1.1", 8080)]:
    try:
        resolve_public(*bad_target)
        ok = False
    except ValueError:
        ok = True
    expect("proxy block " + str(bad_target), ok)
expect("proxy allow public 443", resolve_public("1.1.1.1", 443) == "1.1.1.1")
for raw in [b"CONNECT 127.0.0.1:80 HTTP/1.1\r\nHost: 127.0.0.1:80\r\n\r\n",
            b"CONNECT 192.168.1.1:443 HTTP/1.1\r\nHost: 192.168.1.1:443\r\n\r\n",
            b"GET http://127.0.0.1:80/ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n"]:
    a, b = socket.socketpair()
    with a, b:
        a.sendall(raw)
        a.shutdown(socket.SHUT_WR)
        Proxy(b, ("127.0.0.1", 0), None)
        resp = a.recv(256)
    expect("proxy 403 " + raw.split(b" ")[1].decode(), resp.startswith(b"HTTP/1.1 403 "))

suspect = re.compile(rb"-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----|(?:gh[pousr]_|github_pat_|sk-[a-zA-Z0-9_-]{5})[a-zA-Z0-9_-]{20,}|AKIA[0-9A-Z]{16}|/home/(?!user\b)[a-z0-9_-]+/|/[U]sers/[^/]+/", re.I)
for p in sorted(Path(".").rglob("*")):
    if ".git" in p.parts or p.is_symlink() or not p.is_file():
        continue
    if p.suffix in {".log",".so",".deb",".pyc",".tgz",".raw",".exe"} or suspect.search(p.read_bytes()):
        raise ValueError("Revisar "+str(p))
print("PASS hygiene")
