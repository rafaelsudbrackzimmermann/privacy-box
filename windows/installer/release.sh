#!/bin/sh
set -eu
mkdir -p ../entrega
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags '-s -w -H windowsgui' -o build/PrivacyBox.exe .
cp installer/LEIA-ME.txt build/LEIA-ME.txt
python3 - <<'PY'
import pathlib
base = pathlib.Path('build')
with open(base / 'remover.nsh', 'w') as out:
    for x in ('PrivacyBox.exe', 'LEIA-ME.txt', 'runtime', 'avisos'):
        p = base / x
        for i in sorted([p, *p.rglob('*')], reverse=True):
            print('RMDir' if i.is_dir() else 'Delete', '"$INSTDIR\\' + str(i.relative_to(base)).replace('/', '\\') + '"', file=out)
PY
makensis -V2 -INPUTCHARSET UTF8 installer/instalar.nsi
