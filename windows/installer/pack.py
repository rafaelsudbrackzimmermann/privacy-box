import pefile,pathlib,shutil
root=pathlib.Path('installer/raw')
out=pathlib.Path('build/runtime')
idx={p.name.lower():p for p in root.iterdir() if p.is_file()}
todo=['qemu-system-x86_64.exe','sdl3.dll']
seen=set();system=set()
while todo:
 name=todo.pop()
 if name in seen:continue
 seen.add(name)
 p=idx[name]
 pe=pefile.PE(str(p),fast_load=True)
 assert pe.FILE_HEADER.Machine==0x8664
 pe.parse_data_directories(directories=[1,13])
 for table in ['DIRECTORY_ENTRY_IMPORT','DIRECTORY_ENTRY_DELAY_IMPORT']:
  for x in getattr(pe,table,[]):
   dll=x.dll.decode('ascii').lower()
   if dll in idx: todo.append(dll)
   else: system.add(dll)
 pe.close()
 shutil.copy(p,out/p.name)
print(len(seen),'binaries; OS imports:',*sorted(system))
