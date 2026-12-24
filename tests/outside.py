"""Local-only comparison. No environment dump, process arguments or disk IDs."""
import hashlib
import json
import os
from pathlib import Path
import subprocess


def masked(b):
    return "sha256:" + hashlib.sha256(b).hexdigest()[:12]


def show(*cmd):
    print("$",*cmd,flush=True)
    subprocess.run(cmd,check=False)


for cmd in (["whoami"],["hostname"],["pwd"],["uname","-srmo"],["df","-h","."],
            ["ps","-e","-o","user,pid,comm","--no-headers"]):
    show(*cmd)
print("env (allowlist)",{k:os.getenv(k) for k in ["HOME","USER","LANG","TZ"]})
print("env count",len(os.environ))
m = Path("/etc/machine-id")
print("machine-id",masked(m.read_bytes().strip()) if m.exists() else "absent")
for f in sorted(Path("/sys/class/dmi/id").glob("*")):
    if f.is_file():
        try:
            b=f.read_bytes().strip()
            print("DMI",f.name,b.decode() if f.name in {"sys_vendor","product_name","bios_vendor"} else masked(b))
        except OSError as e:
            print(f,e.strerror)
print("CPU",[s for s in Path("/proc/cpuinfo").read_text().splitlines() if s.startswith(("model name","cpu MHz"))][:2])
for device in json.loads(subprocess.check_output(["ip","-j","addr"])):
    print(device["ifname"],masked(device.get("address","").encode()),
          [(a["family"],masked(a["local"].encode())) for a in device["addr_info"]])
for f in Path("/sys/block").glob("*/device/serial"):
    if os.access(f,os.R_OK):
        print(f.parent.parent.name, masked(f.read_bytes()))
if Path("/dev/disk/by-uuid").is_dir():
    print("disk UUID", [masked(x.name.encode()) for x in Path("/dev/disk/by-uuid").iterdir()])
else:
    print("disk UUID not exposed")
