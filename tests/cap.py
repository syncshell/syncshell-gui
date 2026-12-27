"""Every presented frame of a screen region, with the compositor's timestamp.
Copied from the rex comparison (rex/notes/rex-fluessigkeit.md)."""
import socket,struct,os,array,mmap,time
class Cap:
    def __init__(s,output,x,y,w,h):
        s.s=socket.socket(socket.AF_UNIX); s.s.connect(os.environ["XDG_RUNTIME_DIR"]+"/"+os.environ["WAYLAND_DISPLAY"])
        s.buf=b""; s.id=1; s.ev=[]; s.reg=s.new(); s.send(1,1,struct.pack("I",s.reg)); s.g={}; s.outs={}
        s.sync()
        for n,i,v in [struct_reg(b) for o,op,b in s.ev if o==s.reg and op==0]: s.g.setdefault(i,[]).append((n,v))
        s.ev=[]; s.shm=s.bind("wl_shm",1); s.man=s.bind("zwlr_screencopy_manager_v1",3)
        for n,v in s.g["wl_output"]: s.outs[s.bindn(n,"wl_output",4)]=None
        s.sync()
        for o,op,b in s.ev:
            if o in s.outs and op==4: s.outs[o]=rstr(b)
        s.ev=[]; s.out=[k for k,v in s.outs.items() if v==output][0]; s.r=(x,y,w,h); s.wl=None
    def new(s): s.id+=1; return s.id
    def bindn(s,n,i,v):
        nid=s.new(); b=i.encode()+b"\0"; s.send(s.reg,0,struct.pack("II",n,len(b))+b+b"\0"*(-len(b)%4)+struct.pack("II",v,nid)); return nid
    def bind(s,i,v): return s.bindn(s.g[i][0][0],i,v)
    def send(s,o,op,b=b"",fd=None):
        m=struct.pack("II",o,(8+len(b))<<16|op)+b; a=[(socket.SOL_SOCKET,socket.SCM_RIGHTS,array.array("i",[fd]))] if fd is not None else []; s.s.sendmsg([m],a)
    def read(s):
        d=s.s.recv(65536)
        if not d: raise EOFError
        s.buf+=d
        while len(s.buf)>=8:
            o,h=struct.unpack("II",s.buf[:8]); l=h>>16
            if len(s.buf)<l: break
            if o==1 and h&0xffff==0: raise RuntimeError(s.buf[8:l])
            s.ev.append((o,h&0xffff,s.buf[8:l])); s.buf=s.buf[l:]
    def sync(s):
        c=s.new(); s.send(1,0,struct.pack("I",c))
        while not any(o==c for o,_,_ in s.ev): s.read()
    def frame(s,damage=True):
        """next frame; with damage it blocks until the output changed"""
        f=s.new(); s.send(s.man,1,struct.pack("IiIiiii",f,0,s.out,*s.r))
        while not any(o==f and op in(6,3) for o,op,_ in s.ev): s.read()
        fmt=[struct.unpack("IIII",b) for o,op,b in s.ev if o==f and op==0][0]; s.ev=[]
        if s.wl is None or s.fmt!=fmt:
            s.fmt=fmt; n=fmt[3]*fmt[2]; fd=os.memfd_create("c"); os.ftruncate(fd,n); s.mm=mmap.mmap(fd,n); p=s.new(); s.send(s.shm,0,struct.pack("Ii",p,n),fd); s.wl=s.new(); s.send(p,0,struct.pack("IiiiiI",s.wl,0,fmt[1],fmt[2],fmt[3],fmt[0])); os.close(fd)
        s.send(f,2 if damage else 0,struct.pack("I",s.wl))
        while True:
            r=[(op,b) for o,op,b in s.ev if o==f and op in(2,3)]
            if r: break
            s.read()
        s.ev=[]; s.send(f,1)
        if r[0][0]==3: return None
        hi,lo,ns=struct.unpack("III",r[0][1]); return (hi<<32|lo)+ns/1e9
def rstr(b): n=struct.unpack("I",b[:4])[0]; return b[4:4+n-1].decode()
def struct_reg(b): n,l=struct.unpack("II",b[:8]); return n,b[8:8+l-1].decode(),struct.unpack("I",b[-4:])[0]
