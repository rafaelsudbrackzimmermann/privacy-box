import os,stat,pathlib,shutil
root=pathlib.Path("build/root")
def emit(f,n,name,mode,size,rdev=(0,0)):
 name=os.fsencode(name)+b'\0'
 fields=(n,mode,0,0,1,0,size,0,0,*rdev,len(name),0)
 f.write(b'070701'+b''.join(b'%08x'%i for i in fields)+name)
 f.write(b'\0'*(-f.tell()%4))
with open("build/runtime/guest.cpio","wb") as f:
 for i,p in enumerate(sorted(root.rglob('*')),1):
  st=p.lstat()
  emit(f,i,str(p.relative_to(root)),st.st_mode,0 if p.is_dir() and not p.is_symlink() else st.st_size)
  if p.is_symlink():f.write(os.fsencode(os.readlink(p)))
  elif p.is_file():
   with p.open('rb') as r:shutil.copyfileobj(r,f)
  f.write(b'\0'*(-f.tell()%4))
 emit(f,i+1,'dev/console',stat.S_IFCHR|0o600,0,(5,1))
 emit(f,i+2,'TRAILER!!!',0,0)
 f.write(b'\0'*(-f.tell()%512))
