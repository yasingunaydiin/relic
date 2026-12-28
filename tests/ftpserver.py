# A small FTP server for the tests, listing files the way the Switch's FTP app does. usage: ftpserver.py FOLDER PORT
import os,socket,socketserver,sys
root=os.path.realpath(sys.argv[1])
class H(socketserver.StreamRequestHandler):
    def say(s,t): s.wfile.write((t+'\r\n').encode())
    def real(s,p):
        r=os.path.realpath(os.path.join(root,os.path.join(s.cwd,p).lstrip('/')))
        assert r==root or r.startswith(root+'/'); return r
    def data(s): c,_=s.pasv.accept(); s.pasv.close(); return c
    now=0; most=0
    def handle(s):
        H.now+=1; H.most=max(H.most,H.now); open(sys.argv[1]+'.most','w').write(str(H.most))
        try: s.talk()
        finally: H.now-=1
    def talk(s):
        s.cwd='/'; s.say('220 hi')
        for line in s.rfile:
            c,_,a=line.decode().strip().partition(' '); c=c.upper()
            try:
                if c=='USER': s.say('230 ok')
                elif c=='PWD': s.say('257 "%s"'%s.cwd)
                elif c=='CWD':
                    if os.path.isdir(s.real(a)): s.cwd=os.path.normpath(os.path.join(s.cwd,a)); s.say('250 ok')
                    else: s.say('550 no such folder')
                elif c=='MKD': os.mkdir(s.real(a)); s.say('257 ok')
                elif c=='DELE': os.remove(s.real(a)); s.say('250 ok')
                elif c=='TYPE': s.say('200 ok')
                elif c=='SIZE': s.say('213 %d'%os.path.getsize(s.real(a)))
                elif c in('PASV','EPSV'):
                    s.pasv=socket.create_server(('127.0.0.1',0)); p=s.pasv.getsockname()[1]
                    s.say('229 ok (|||%d|)'%p if c=='EPSV' else '227 ok (127,0,0,1,%d,%d)'%(p>>8,p&255))
                elif c=='LIST':
                    d=s.real(a or '.'); s.say('150 ok'); k=s.data()
                    for n in os.listdir(d):
                        q=os.path.join(d,n); f=os.path.isdir(q)
                        k.sendall(('%srwxrwxrwx 1 Switch Switch %d Jan  1 1970 %s\r\n'%('d' if f else '-',0 if f else os.path.getsize(q),n)).encode())
                    k.close(); s.say('226 done')
                elif c=='RETR':
                    b=open(s.real(a),'rb').read(); s.say('150 ok'); k=s.data(); k.sendall(b); k.close(); s.say('226 done')
                elif c=='STOR':
                    f=open(s.real(a),'wb'); s.say('150 ok'); k=s.data()
                    while b:=k.recv(65536): f.write(b)
                    f.close(); k.close(); s.say('226 done')
                elif c=='QUIT': s.say('221 bye'); return
                else: s.say('502 no')
            except (OSError,AssertionError) as e: s.say('550 '+type(e).__name__)
class T(socketserver.ThreadingTCPServer): allow_reuse_address=True; daemon_threads=True
T(('127.0.0.1',int(sys.argv[2])),H).serve_forever()
