"""Updates a real Reclaimarr 1.0.3 to this version and looks whether anything got lost. Runs in containers of its own.

    ./dev release <version> && python3 lab/upgrade.py [update|install|stopped|broken]

It needs the files of the old release in .cache/old (gh release download v1.0.3 -D .cache/old).
"""
import subprocess, sys, os
here = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
INSIDE = r'''
import subprocess, json, os, sys, time, threading, http.server, functools, socket, glob, urllib.request as U, http.cookiejar as J
way = sys.argv[1]; H = '/home/sam'; os.chdir(H); B = H + '/.local/bin'; D = H + '/.local/share'
for port, d in ((9001, '/old'), (9002, '/new')):
    q = type('Q', (http.server.SimpleHTTPRequestHandler,), {'log_message': lambda *a: None})
    threading.Thread(target=http.server.ThreadingHTTPServer(('127.0.0.1', port), functools.partial(q, directory=d)).serve_forever, daemon=True).start()
def sh(c, **k):
    r = subprocess.run(c, shell=True, capture_output=True, text=True, **k); return r.stdout + r.stderr
def kept(a, b): # a new version may know more, but never less, and never something else
    if isinstance(a, dict): return isinstance(b, dict) and all(k in b and kept(a[k], b[k]) for k in a)
    if isinstance(a, list): return isinstance(b, list) and len(a) == len(b) and all(map(kept, a, b))
    return a == b
bad = 0
def show(what, good, said=''):
    global bad; bad += not good; print(('  yes  ' if good else '  NO   ') + what + (f'   [{said}]' if said and not good else ''))
print('==', way)
OLD, NEW = 'RECLAIMARR_FROM=http://127.0.0.1:9001', 'RECLAIMARR_FROM=http://127.0.0.1:9002'
sh(f'curl -fsS http://127.0.0.1:9001/install.sh | {OLD} sh')
port = json.load(open(D + '/reclaimarr/run.json'))['listen']
jar = J.CookieJar(); o = U.build_opener(U.HTTPCookieProcessor(jar))
def api(p, b=None):
    r = U.Request(f'http://{port}/api/{p}', None if b is None else json.dumps(b).encode(), {'X-Reclaimarr': '1', 'Content-Type': 'application/json'})
    try: return json.loads(o.open(r).read())
    except U.HTTPError as e: return {'error': e.code, 'said': e.read().decode()}
M = H + '/media'; os.makedirs(M + '/films/B'); film = M + '/films/B/b.mkv'; body = os.urandom(2_000_000); open(film, 'wb').write(body)
api('first', {'Code': open(D + '/reclaimarr/setup-code').read().strip(), 'Name': 'ann', 'Password': 'made-up-password'})
api('settings', {'roots': [{'path': M, 'purpose': 'both', 'label': 'Media'}], 'setupDone': True, 'seeding': [{'tracker': '', 'none': True}], 'binDays': 23})
api('conn', {'Kind': 'file', 'Name': 'List', 'Secret': {'file': json.dumps({'product': 'List', 'items': [{'id': 'Beta', 'kind': 'movie', 'name': 'Beta', 'year': 2000, 'ids': {'tmdb': '1'}, 'paths': [film], 'sizes': [2_000_000]}]})}})
api('sync', {}); time.sleep(3)
row = [r['key'] for r in api('rows', {'level': 'title'})['rows'] if r['title'] == 'Beta'][0]
p = api('preview', {'rows': [row], 'copies': ['library', 'download', 'other'], 'jobs': 'remove', 'manager': 'leave'}); api('run', {'Plan': p['id']}); time.sleep(2)

for _ in range(50):
    if api('ops')[0]['state'] != 'running': break
    time.sleep(.2)
assert not os.path.exists(film) and glob.glob(M + '/.reclaimarr-recycle/*/b.mkv'), 'the old version did not do its part'
sh(f'{B}/reclaimarr helper --allow {M} --stay --listen 127.0.0.1:8790')
key = open(D + '/reclaimarr/helper.key').read()
was = {k: api(k) for k in ('settings', 'conns', 'ops', 'bin', 'users')}
print(sh('crontab -l'))
if way == 'stopped': sh(f'{B}/reclaimarr stop')
if way == 'broken':
    def thief():  # takes the port the moment the old one lets go of it, until the new one has given up
        h, n = port.split(':')
        while True:
            s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            try: s.bind((h, int(n))); s.listen(); break
            except OSError: s.close(); time.sleep(.0005)
        while 'cannot be used' not in open(D + '/reclaimarr/log').read(): time.sleep(.005)
        s.close()
    t = threading.Thread(target=thief, daemon=True); t.start()
said = sh(f'curl -fsS http://127.0.0.1:9002/install.sh | {NEW} sh') if way == 'install' else sh(f'{NEW} {B}/reclaimarr update')
print(said.strip())
if way == 'stopped': print(sh(f'{B}/reclaimarr start').strip())
time.sleep(1)
if way == 'broken':
    show('it says that the old version is back', 'is back' in said)
    for _ in range(80):
        if 'is running' in sh(f'{B}/reclaimarr status'): break
        time.sleep(1)
    show('the old version runs', '1.0.3' in sh(f'{B}/reclaimarr version') and 'is running' in sh(f'{B}/reclaimarr status'), sh(f'{B}/reclaimarr status'))
else:
    show('the new command is there and runs', 'outtakarr' in sh(B + '/outtakarr version') and '1.0.3' not in sh(B + '/outtakarr version') and 'is running' in sh(B + '/outtakarr status'), sh(B + '/outtakarr status'))
    show('the old command still works', 'is running' in sh(B + '/reclaimarr status'))
    show('settings live in the new folder', os.path.exists(D + '/outtakarr/outtakarr.db') and not os.path.islink(D + '/outtakarr') and not glob.glob(D + '/outtakarr/reclaimarr.db*'), sh(f'ls -la {D} {D}/*'))
    ct = sh('crontab -l'); show('the lines that keep it running have the new name', ct.count('# outtakarr') == 2 and 'reclaimarr' not in ct, ct)
if way == 'broken':
    api('user', {'name': 'later', 'role': 'viewer', 'password': 'made-up-password'}); was['users'] = api('users') # changed after the failed update
    sh(f'{NEW} {B}/reclaimarr update'); time.sleep(1)
    show('a second try works', 'outtakarr' in sh(B + '/outtakarr version') and '1.0.3' not in sh(B + '/outtakarr version') and 'is running' in sh(B + '/outtakarr status'), sh(B + '/outtakarr status'))
    sh(B + '/outtakarr stop; ' + B + '/outtakarr start'); time.sleep(1)
now = {k: api(k) for k in was}
show('still signed in, at the same address', 'error' not in now['settings'], now['settings'])
for k in was:
    a, b = was[k], now[k]
    if k == 'settings': a, b = a['settings'], b['settings']; b = {q: b.get(q) for q in a}; assert a['binDays'] == 23, a
    if k == 'conns': a, b = ([(x['id'], x['name'], x['kind']) for x in s] for s in (a, b))
    if k == 'ops': a, b = ([(x['id'], x['state'], len(x['steps'])) for x in s] for s in (a, b))
    if k == 'users': a, b = (json.dumps(s, sort_keys=True) for s in (a, b))
    show(f'{k} are the same', kept(a, b) and bool(a), f'{a} / {b}')
p = api('preview/bin', {'kind': 'restore', 'rows': [x['id'] for x in now['bin']]}); api('run', {'Plan': p.get('id', '')}); time.sleep(2)
show('the film comes back out of the recycle bin, whole', os.path.exists(film) and open(film, 'rb').read() == body, p)
if way != 'broken':
    show('and the old recycle bin folder is gone', not os.path.exists(M + '/.reclaimarr-recycle'))
    p = api('preview', {'rows': [row], 'copies': ['library', 'download', 'other'], 'jobs': 'remove', 'manager': 'leave'}); api('run', {'Plan': p.get('id', '')}); time.sleep(2)
    show('the next one goes into a folder with the new name', bool(glob.glob(M + '/.outtakarr-recycle/*/b.mkv')), p)
    sh('pkill -9 -f "arr serve"; pkill -9 -f "arr helper"')
    for i in range(80):
        if 'is running' in sh(B + '/outtakarr status') and sh('pgrep -f "arr helper"'): break
        time.sleep(1)
    show('after a crash cron brings both back', i < 79, sh('ps aux; crontab -l'))
    show('the helper has the same key', open(D + '/outtakarr/helper.key').read() == key)
    print(sh(f'printf "yes\\n\\n" | {B}/outtakarr uninstall').strip()); sh(B + '/outtakarr helper --stop')
    show('uninstall leaves no program behind', not glob.glob(B + '/*arr*'), sh('ls -la ' + B))
sys.exit(bad)
'''
dock = b"FROM debian:stable-slim\nRUN apt-get update -qq && apt-get install -y -qq cron curl ca-certificates procps python3 >/dev/null && useradd -m sam\n"
subprocess.run(['docker', 'build', '-q', '-t', 'outtakarr-lab-upgrade', '-'], input=dock, check=True, stdout=subprocess.DEVNULL)
bad = 0
for way in sys.argv[1:] or ['update', 'install', 'stopped', 'broken']:
    bad += subprocess.run(['docker', 'run', '--rm', '-i', '-v', here + '/.cache/old:/old:ro', '-v', here + '/dist:/new:ro', 'outtakarr-lab-upgrade', 'sh', '-c', 'cron; cat >/tmp/x.py; su sam -c "HOME=/home/sam python3 /tmp/x.py ' + way + '"'], input=INSIDE.encode()).returncode
raise SystemExit(bad)
