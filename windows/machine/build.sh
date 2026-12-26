#!/bin/sh
set -eu
# Standalone builder for the disposable Linux guest.cpio used by Privacy Box Windows.
# Requires: static BusyBox (/bin/busybox or BUSYBOX_BIN), machine/opencode, machine/models.json, Go 1.27.5, Python 3.
r=build/root
rm -rf "$r"
mkdir -p "$r/bin" "$r/etc/ssl/certs" "$r/lib64" "$r/proc" "$r/dev" "$r/tmp" "$r/sys" "$r/workspace" "$r/usr" build/runtime/firmware
ln -s lib64 "$r/lib"
ln -s ../lib64 "$r/usr/lib"
printf 'user:x:1000:1000::/tmp/home:/bin/sh\n' > "$r/etc/passwd"
printf 'user:x:1000:\n' > "$r/etc/group"
BUSYBOX_BIN="${BUSYBOX_BIN:-/bin/busybox}"
cp "$BUSYBOX_BIN" "$r/bin/busybox"
chmod 755 "$r/bin/busybox"
for app in $("$r/bin/busybox" --list); do
  [ -e "$r/bin/$app" ] || ln -s busybox "$r/bin/$app"
done
cp machine/opencode "$r/bin/opencode"
chmod 755 "$r/bin/opencode"
cp machine/init "$r/init"
chmod 755 "$r/init"
cp machine/opencode-free.jsonc "$r/etc/opencode-free.jsonc"
cp machine/opencode-ro.jsonc "$r/etc/opencode-ro.jsonc"
cp machine/opencode-free.jsonc "$r/etc/opencode.jsonc"
cp machine/models.json "$r/etc/models.json"
printf '127.0.0.1 localhost\n127.0.0.2 opencode.ai models.opencode.ai\n' > "$r/etc/hosts"
cp -L /etc/ssl/certs/ca-certificates.crt "$r/etc/ssl/certs/"
for lib in ld-linux-x86-64.so.2 libc.so.6 libdl.so.2 libm.so.6 libpthread.so.0 libutil.so.1 librt.so.1 libgcc_s.so.1 libstdc++.so.6 libresolv.so.2; do
  src=""
  for d in /lib/x86_64-linux-gnu /usr/lib/x86_64-linux-gnu /lib64 /usr/lib; do
    if [ -e "$d/$lib" ]; then src="$d/$lib"; break; fi
  done
  if [ -z "$src" ]; then echo "Missing shared library: $lib" >&2; exit 1; fi
  cp -L "$src" "$r/lib64/$lib"
  chmod 755 "$r/lib64/$lib"
done
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags '-s -w' -o "$r/bin/service" ./machine
"$r/bin/opencode" --version | awk '{print $NF}' | sed 's/^v//' > build/runtime/opencode-version.txt
python3 machine/cpio.py
if [ -d installer/raw/share ]; then
  for fw in bios-256k.bin kvmvapic.bin linuxboot_dma.bin pvh.bin; do
    cp "installer/raw/share/$fw" build/runtime/firmware/
  done
fi
