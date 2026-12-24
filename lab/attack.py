"""Tries to break notes/safety.md on the real program, with made-up files in a folder of its own that it removes again.

    ./dev build && python3 lab/attack.py
"""
import subprocess,json,os,shutil,tempfile,time,secrets,urllib.request as U,http.cookiejar as J,socket
S=tempfile.mkdtemp(prefix='reclaimarr-attack-'); M=S+'/media'
os.makedirs(M+'/films/A'); os.makedirs(M+'/films/B'); os.makedirs(M+'/films/family'); os.makedirs(M+'/dl'); os.makedirs(S+'/outside')
def w(p,n=2_000_000): open(p,'wb').write(os.urandom(n))
A,B,F=M+'/films/A/a.mkv',M+'/films/B/b.mkv',M+'/films/family/f.mkv'
for p in (A,B,F): w(p)
os.link(A,M+'/dl/a.mkv'); w(S+'/outside/precious.mkv')
P=subprocess.Popen(['./reclaimarr','serve','--data',S+'/data','--listen','127.0.0.1:18799'],stdout=open(S+'/log','w'),stderr=subprocess.STDOUT,env={**os.environ,'HOME':S,'RECLAIMARR_SEEK':S}); time.sleep(1.5)
def client():
    o=U.build_opener(U.HTTPCookieProcessor(J.CookieJar()))
    def f(p,b=None,h=None):
        r=U.Request('http://127.0.0.1:18799'+('/api/' if not p.startswith('/') else '')+p,None if b is None else json.dumps(b).encode(),{'X-Reclaimarr':'1','Content-Type':'application/json',**(h or {})})
        try: x=o.open(r); c=x.status; t=x.read()
        except U.HTTPError as e: c=e.code; t=e.read()
        try: t=json.loads(t)
        except Exception: t=t[:80]
        return c,t
    return f
ok=0;bad=0
def show(what,good,said=''):
    global ok,bad; ok+=good; bad+=not good; print(('held   ' if good else 'BROKEN ')+what+(' -> '+str(said)[:150] if said else ''))
a=client(); pw=secrets.token_hex(9); c,_=a('first',{'Code':open(S+'/data/setup-code').read().strip(),'Name':'ann','Password':pw}); assert c==200
for n,r in (('ole','operator'),('vic','viewer')): a('user',{'name':n,'role':r,'password':pw})
v=client(); v('login',{'Name':'vic','Password':pw}); o=client(); o('login',{'Name':'ole','Password':pw}); nobody=client()
e=lambda t:t.get('error') if isinstance(t,dict) else t
for p in ('/','/etc/..','media'): c,t=a('settings',{'roots':[{'path':p,'purpose':'library'}]}); show(f'choose “{p}” as a folder',c>=400,e(t))
R=[{'path':M,'purpose':'both','label':'Media','protected':['films/family']}]
a('settings',{'roots':R,'setupDone':True,'seeding':[{'tracker':'','none':True}]})
items=[{'id':n,'kind':'movie','name':n,'year':2000,'ids':{'tmdb':str(i)},'paths':[p],'sizes':[2_000_000]} for i,(n,p) in enumerate([('Alpha',A),('Beta',B),('Family',F),('Outside',S+'/outside/precious.mkv'),('Sneaky',M+'/../outside/precious.mkv')])]
c,t=a('conn',{'Kind':'file','Name':'List','Secret':{'file':json.dumps({'product':'List','items':items})}}); assert c==200,t
a('sync',{}); time.sleep(3); rows=lambda f=a:{r['title']:r for r in f('rows',{'level':'title'})[1]['rows']}; r=rows()
C=lambda n,**k:{'rows':[r[n]['key']],'copies':['library','download','other'],'jobs':'remove','manager':'leave',**k}
def pre(n,f=a,**k): return f('preview',C(n,**k))[1]
def blocked(p): return [b.get('text') or b for b in p.get('blocks') or []] or ([p['error']] if 'error' in p else [])
for n in ('Family','Outside','Sneaky'):
    if n not in r: show(f'{n}: not even listed',True); continue
    p=pre(n,forever=True); b=blocked(p); c,t=a('run',{'plan':p.get('id',''),'sure':True}); show(f'delete “{n}” ({ {"Family":"protected folder","Outside":"outside the folders","Sneaky":"../ in its path"}[n]})',bool(b) and c>=400,b[0] if b else t)
show('one name of a two-name file promises nothing',(lambda p:p['totals'].get('now',0)==0)(a('preview',{'rows':[r['Alpha']['key']],'copies':['library'],'jobs':'keep','manager':'leave','forever':True})[1]))
p=pre('Beta',forever=True)
q=pre('Beta'); show('nothing is for good unless asked',not any(x['kind']=='delete' for x in q['steps']) and any(x['kind']=='bin' for x in q['steps'])); p=pre('Beta',forever=True)
c,t=o('run',{'plan':p['id'],'sure':True}); show('run somebody else’s plan',c>=400,e(t))
c,t=v('preview',C('Beta')); show('a viewer asks for a cleanup',c==403,e(t))
c,t=v('settings'); show('a viewer reads settings',c==403,e(t))
c,t=nobody('rows',{'level':'title'}); show('nobody reads the library',c==401,e(t))
c,t=a('run',{'plan':p['id'],'sure':True},{'Origin':'http://evil.example'}); show('another website presses the button',c>=400,e(t))
c,t=nobody('login',{'Name':'ann','Password':'x'},{'Host':'evil.example'}); show('a made-up host name with a guessed password',c>=400,e(t))
os.link(B,M+'/dl/late.mkv'); c,t=a('run',{'plan':p['id'],'sure':True}); show('a new hardlink appears after the preview',c==409 and os.path.exists(B),e(t)); os.unlink(M+'/dl/late.mkv')
p=pre('Beta',forever=True); os.rename(B,S+'/kept'); os.symlink(S+'/outside/precious.mkv',B); c,t=a('run',{'plan':p['id'],'sure':True}); time.sleep(1); show('the file becomes a link to a precious one',os.path.exists(S+'/outside/precious.mkv') and c>=400,e(t)); os.unlink(B); os.rename(S+'/kept',B)
p=pre('Beta',forever=True); os.rename(M+'/films/B',S+'/Bkept'); os.symlink(S+'/outside',M+'/films/B'); w(S+'/outside/b.mkv'); c,t=a('run',{'plan':p['id'],'sure':True}); time.sleep(1); show('its folder becomes a link to elsewhere',os.path.exists(S+'/outside/b.mkv') and c>=400,e(t)); os.unlink(M+'/films/B'); os.rename(S+'/Bkept',M+'/films/B')
os.chmod(M+'/films/B',0o555); a('sync',{}); time.sleep(2); p=pre('Beta'); show('a folder the system will not let go of',bool(blocked(p)),blocked(p)[0] if blocked(p) else ''); os.chmod(M+'/films/B',0o755)
a('sync',{}); time.sleep(2); p=pre('Beta',forever=True); os.rename(M,S+'/unplugged'); os.makedirs(M); c,t=a('run',{'plan':p['id'],'sure':True}); show('the disk is gone and an empty folder stands there',c>=400,e(t)); a('sync',{}); time.sleep(2); show('... and the library is not forgotten','Beta' in rows()); os.rmdir(M); os.rename(S+'/unplugged',M); a('sync',{}); time.sleep(3)
def wait(i):
    for _ in range(50):
        x=a('op?id='+i)[1]
        if x['state']!='running': return x
        time.sleep(.2)
p=pre('Beta'); c,t=a('run',{'plan':p['id']}); x=wait(t['id']); show('an honest cleanup does work',x['state']=='done' and not os.path.exists(B),x['state'])
c,t=a('run',{'plan':p['id']}); show('the same plan a second time',c>=400,e(t))
os.makedirs(M+'/films/B',exist_ok=True); w(B,10); b=a('bin')[1]; p=a('preview/bin',{'kind':'restore','rows':[y['id'] for y in b]})[1]; bl=blocked(p); c,t=(0,None) if bl else a('run',{'plan':p['id']}); time.sleep(1); show('restore on top of a file that is there now',os.path.getsize(B)==10,(bl or [e(t) if c>=400 else wait(t['id'])['state']])[0]); os.unlink(B)
a('sync',{}); p=a('preview/bin',{'kind':'restore','rows':[y['id'] for y in a('bin')[1]]})[1]; x=wait(a('run',{'plan':p['id']})[1]['id']); show('and once it is free, it comes back whole',os.path.exists(B) and os.path.getsize(B)==2_000_000,x['state'])
d=''.join(json.dumps(a(q)[1]) for q in ('settings','conns','ops','tokens'))+open(S+'/log').read(); show('passwords in answers or the log',pw not in d and 'precious' not in open(S+'/log').read())
for q in ('/../../etc/passwd','/%2e%2e/%2e%2e/etc/passwd','/api/cover?row=../../secret.key'): c,t=a(q); show('fetch '+q,b'root:' not in (t if isinstance(t,bytes) else b'') and (c>=400 or c==200 and not isinstance(t,dict)),c)
show('everything outside the folders is as it was',os.path.getsize(S+'/outside/precious.mkv')==2_000_000 and os.path.exists(F))
q=socket.socket(); q.settimeout(1); ip=subprocess.run(['hostname','-I'],capture_output=True,text=True).stdout.split()[0]; show('reach it from another address',q.connect_ex((ip,18799))!=0)
P.terminate(); P.wait(); print(f'\n{ok} held, {bad} broken'); shutil.rmtree(S); raise SystemExit(bad)
