#!/usr/bin/env python3
"""Runs the install line on made-up machines that can each do something else, and answers its questions at a real terminal.
    python3 lab/ways.py [name ...]     needs: ./dev release lab"""
import json, os, pathlib, re, subprocess, sys, time, pexpect
ROOT = pathlib.Path(__file__).resolve().parent.parent; bad, talk = [], []
IMG = "outtakarr-lab-box"; CERT = "ssl_certificate /etc/ssl/box.crt; ssl_certificate_key /etc/ssl/box.key;"
run = lambda *a, **k: subprocess.run(a, text=True, capture_output=True, **k)
def check(what, ok, more=""): print("  ok   " if ok else "  WRONG", what, "" if ok else str(more)[:900], flush=True); ok or bad.append(what)
class Box:
    def __init__(s, name, ssh=True, near=False, net="bridge", cron=True):
        s.name = "outtakarr-box-" + name; s.ssh = ssh; run("docker", "rm", "-f", s.name)
        r = run("docker", "run", "-d", "--name", s.name, "--network", net, "-h", "box.example.test", "--sysctl", "net.ipv4.ip_unprivileged_port_start=0", "-v", f"{ROOT}/dist:/dist:ro", IMG); assert r.returncode == 0, r.stderr
        s.ip = s("hostname -I").split()[0]; s(f"for n in box me-app.box other.box; do echo {s.ip} $n.example.test; done >> /etc/hosts", "root")
        if net != "bridge": pass
        s.env = f"{'192.168.1.20' if near else '203.0.113.5'} 50000 {s.ip} 22"
        if cron: run("docker", "exec", "-d", s.name, "cron", "-f")
        run("docker", "exec", "-d", s.name, "python3", "-m", "http.server", "9000", "--bind", "127.0.0.1", "-d", "/dist"); time.sleep(.7)
    def __call__(s, cmd, user="me"): r = run("docker", "exec", "-u", user, "-e", "HOME=" + ("/home/me" if user == "me" else "/root"), "-w", "/", s.name, "sh", "-c", cmd); return r.stdout + r.stderr
    def put(s, path, text, user="me"): subprocess.run(["docker", "exec", "-i", "-u", user, s.name, "sh", "-c", f"mkdir -p $(dirname {path}); cat > {path}"], input=text, text=True, check=True)
    def radarr(s): s.put("/home/me/.config/Radarr/config.xml", "<Config><Port>7878</Port><UrlBase>/radarr</UrlBase><ApiKey>0123456789abcdef0123456789abcdef</ApiKey></Config>")
    line = "curl -fsSL http://127.0.0.1:9000/install.sh | OUTTAKARR_FROM=http://127.0.0.1:9000 sh"
    def talk(s, cmd, *steps, tty=True):
        a = ["docker", "exec", "-u", "me", "-w", "/home/me", "-e", "HOME=/home/me", "-e", "PATH=/home/me/.local/bin:/usr/bin:/bin:/usr/sbin"] + (["-e", "SSH_CONNECTION=" + s.env] if s.ssh else []) + (["-it"] if tty else []) + [s.name, "sh", "-c", cmd]
        if not tty: return run(*a).stdout
        p = pexpect.spawn(a[0], a[1:], encoding="utf8", timeout=70, dimensions=(50, 160)); out = ""
        try:
            for want, say in steps:
                p.expect(want); out += p.before + p.after
                if callable(say): say = say(out)
                p.sendline(say)
            p.expect(pexpect.EOF); out += p.before
        except (pexpect.TIMEOUT, pexpect.EOF) as e: out += p.before + f"\n!! waited for {want!r}"; bad.append(s.name + " stopped talking")
        p.close(); out = out.replace("\r", ""); print("   | " + out.strip().replace("\n", "\n   | ")); s.said = out; return out
    def get(s, url): return s(f"curl -sS -m 8 -o /dev/null -w '%{{http_code}}' '{url}'")
    def account(s, url):
        code = s("cat ~/.local/share/outtakarr/setup-code").strip(); o = re.match(r"https?://[^/]+", url)[0]
        return s(f"""curl -sS -m 9 -X POST -H 'X-Outtakarr: 1' -H 'Origin: {o}' -d '{{"Code":"{code}","Name":"me","Password":"made-up-password"}}' -D - '{url}api/first'""")
    def end(s): run("docker", "rm", "-f", s.name)
AT = "https://box.example.test"
NGINX = "worker_processes 1; pid /home/me/nginx.pid; error_log /home/me/err.log; events {} http { access_log off; client_body_temp_path /home/me/t; proxy_temp_path /home/me/t2; fastcgi_temp_path /home/me/t3; uwsgi_temp_path /home/me/t4; scgi_temp_path /home/me/t5; server { listen 443 ssl; server_name box.example.test; %s include /home/me/.apps/nginx/proxy.d/*.conf; } }"
def works(b, url, who="it"): check(who + " really opens there", b.get(url) == "200", b.get(url)); a = b.account(url); check("an account can be made there, with a cookie for https only", " 200" in a[:20] and ("Secure" in a) == url.startswith("https"), a)
def own():
    """a web server of my own, with a file for each program and a login in front"""
    b = Box("own"); b.radarr(); b.put("/home/me/.pw", "me:$apr1$x$y\n"); b.put("/home/me/.apps/nginx/nginx.conf", NGINX % CERT); f = "/home/me/.apps/nginx/proxy.d/radarr.conf"
    b.put(f, "location /radarr {\n    allow 172.16.0.0/12;\n    deny all;\n    proxy_pass http://127.0.0.1:7878;\n}\n"); b("nginx -c /home/me/.apps/nginx/nginx.conf"); old = b("cat " + f)
    o = b.talk(b.line, ("press Enter for 1", ""), (r"Shall I\?", "")); check("the first choice is the way Radarr goes", "the way Radarr is opened here" in o); check("it says the real address", AT + "/outtakarr/#code=" in o); check("the limits in front came along", "allow 172.16.0.0/12;" in o); works(b, AT + "/outtakarr/"); check("Radarr's file is untouched", b("cat " + f) == old)
    check("only this machine can reach its port", "0.0.0.0" not in b("cat ~/.local/share/outtakarr/run.json")); o = b.talk("outtakarr uninstall", ("Enter to keep them", "")); check("taking it away takes its lines along", "outtakarr" not in b("ls /home/me/.apps/nginx/proxy.d")); b.end()
def broken():
    """a web server of my own that will not work with it: everything goes back, and the next best way is offered"""
    b = Box("broken"); b.radarr(); c = NGINX.replace("include /home/me/.apps/nginx/proxy.d/*.conf;", "location /radarr { proxy_pass http://127.0.0.1:7878; } location ~ ^/outta { return 403; }") % CERT; b.put("/home/me/nginx/nginx.conf", c); b("nginx -c /home/me/nginx/nginx.conf")
    o = b.talk(b.line, ("press Enter for 1", ""), (r"Shall I\?", ""), ("press Enter to stop", ""), ("press Enter for 1", "2")); check("it says what is wrong", "does not work here: the web server answers, but does not allow it" in o); check("the file is as it was", b("cat /home/me/nginx/nginx.conf") == c); check("the next best way is the tunnel", "ssh -N -L 8787:127.0.0.1:8787 me@" in o); b.end()
def caddy():
    """Caddy, run by me"""
    b = Box("caddy"); b.radarr(); b.put("/home/me/caddy/Caddyfile", "{\n\tauto_https disable_redirects\n}\nbox.example.test {\n\ttls /etc/ssl/box.crt /etc/ssl/box.key\n\thandle /radarr/* {\n\t\treverse_proxy 127.0.0.1:7878\n\t}\n\thandle {\n\t\trespond \"my site\"\n\t}\n}\n"); b("cd /home/me/caddy && caddy start >/dev/null 2>&1")
    o = b.talk(b.line, ("press Enter for 1", ""), (r"Shall I\?", "y")); works(b, AT + "/outtakarr/"); b.end()
def folder(allowed=True):
    """a website folder where a small .htaccess file works"""
    b = Box("folder" if allowed else "nofolder"); b.put("/home/me/public_html/index.html", "my site"); b.put("/etc/apache2/sites-enabled/000-default.conf", f"<VirtualHost *:80>\nServerName box.example.test\n</VirtualHost>\n<VirtualHost *:443>\nServerName box.example.test\nDocumentRoot /home/me/public_html\nSSLEngine on\nSSLCertificateFile /etc/ssl/box.crt\nSSLCertificateKeyFile /etc/ssl/box.key\n<Directory /home/me/public_html>\nRequire all granted\nAllowOverride {'All' if allowed else 'None'}\n</Directory>\n</VirtualHost>\n", "root"); b("chmod 600 /etc/apache2/sites-enabled/*; apachectl start", "root")
    if allowed: b.talk(b.line, ("press Enter for 1", ""), (r"Shall I\?", "")); works(b, AT + "/outtakarr/")
    else: o = b.talk(b.line, ("press Enter for 1", ""), (r"Shall I\?", ""), ("press Enter to stop", ""), ("press Enter for 1", lambda o: re.findall(r"(\d)  A private tunnel", o)[-1])); check("its file is gone again", b("ls -A /home/me/public_html").split() == ["index.html"], b("ls -A /home/me/public_html"))
    b.end()
def nofolder(): folder(False)
nofolder.__doc__ = "a website folder where .htaccess is not allowed"
def host(b, port, name="me-app", at="127.0.0.1"): b.put(f"/etc/nginx/conf.d/{name}.conf", f"server {{ listen 443 ssl; server_name {name}.box.example.test; {CERT} location / {{ proxy_pass http://{at}:{port}; }} }}", "root"); b("pgrep nginx >/dev/null && nginx -s reload || nginx", "root"); time.sleep(1); return f"https://{name}.box.example.test"
def page():
    """a web server I may not change, a page to add apps on, and only some ports"""
    b = Box("page"); b.put("/etc/nginx/conf.d/main.conf", f"server {{ listen 80; listen 443 ssl; server_name box.example.test; {CERT} }}", "root"); b("rm /etc/nginx/sites-enabled/default; nginx", "root")
    def paste(o): port = re.findall(r"Port   (\d+)", o)[-1]; check("the port fits what the host allows", 20000 <= int(port) <= 20010, port); return host(b, port) 
    o = b.talk(b.line, ("adding your own app", "y"), ("only allows certain ports", "20000-20010"), ("paste the address", paste)); works(b, "https://me-app.box.example.test/"); b.end()
def apart():
    """a page to add apps on, whose web server is another machine on the internet"""
    run("docker", "network", "create", "--subnet", "198.18.5.0/24", "outtakarr-lab-apart"); b = Box("apart", net="outtakarr-lab-apart"); f = Box("front", net="outtakarr-lab-apart"); b(f"sed -i 's/.* me-app/{f.ip} me-app/' /etc/hosts.x 2>/dev/null; grep -v me-app /etc/hosts > /tmp/h; cat /tmp/h > /etc/hosts; echo {f.ip} me-app.box.example.test >> /etc/hosts", "root")
    o = b.talk(b.line, ("adding your own app", "y"), ("only allows certain ports", ""), ("paste the address", lambda o: host(f, re.findall(r"Port   (\d+)", o)[-1], at=b.ip)), (r"Do that\?", "")); works(b, "https://me-app.box.example.test/"); x = Box("stranger", net="outtakarr-lab-apart"); port = re.findall(r"Port   (\d+)", o)[-1]
    check("another machine on the internet is turned away", x.get(f"http://{b.ip}:{port}/") == "403"); run("docker", "network", "connect", "bridge", x.name); [y.end() for y in (b, f, x)]; run("docker", "network", "rm", "outtakarr-lab-apart")
def notmine():
    """a web server only the administrator may change, who then adds the lines"""
    b = Box("notmine"); b.radarr(); b("rm /etc/nginx/sites-enabled/default", "root"); s = f"server {{\n    listen 443 ssl;\n    server_name box.example.test;\n    {CERT}\n    location /radarr {{\n        proxy_pass http://127.0.0.1:7878;\n    }}\n%s}}\n"; b.put("/etc/nginx/conf.d/site.conf", s % "", "root"); b("nginx", "root")
    def add(o): t = b("cat ~/.local/share/outtakarr/for-the-web-server.txt"); check("it names the file", "/etc/nginx/conf.d/site.conf" in t, t); b.put("/etc/nginx/conf.d/site.conf", s % t, "root"); b("nginx -s reload", "root"); time.sleep(1); return "y"
    b.talk(b.line, ("adding your own app", ""), ("press Enter for 1", "1"), ("in place already", add), ("if that one is right", "")); works(b, AT + "/outtakarr/"); b.end()
def bare():
    """nothing but SSH"""
    b = Box("bare", cron=False); o = b.talk(b.line, ("adding your own app", "")); check("the tunnel is spelled out", re.search(r"ssh -N -L 8787:127.0.0.1:8787 me@\S+", o) and "looks frozen" in o); check("it says it will not start by itself", "offers no way to start it after a restart" in o); check("only this machine can reach it", "00000000:2253" not in b("cat /proc/net/tcp")); works(b, "http://127.0.0.1:8787/"); b.end()
def house():
    """a computer at home that I sign in to from the sofa"""
    b = Box("house", near=True); o = b.talk(b.line, ("press Enter for 1", "1")); check("nothing about hosts", "your host" not in o.lower()); works(b, f"http://{b.ip}:8787/"); check("it starts by itself", "@" in b("crontab -l") or "* * * * *" in b("crontab -l")); b.end()
def nobody():
    """nobody there to answer"""
    b = Box("nobody"); o = b.talk(b.line, tty=False); print("   | " + o.replace("\n", "\n   | ")); check("no questions, and private", "?" not in o and "127.0.0.1" in o and "00000000:2253" not in b("cat /proc/net/tcp")); check("it runs", b.get("http://127.0.0.1:8787/") == "200"); b.end()
ALL = [own, broken, caddy, folder, nofolder, page, apart, notmine, bare, house, nobody]
if __name__ == "__main__":
    r = run("docker", "build", "-q", "-t", IMG, str(ROOT / "lab/box")); assert r.returncode == 0, r.stderr
    for f in [f for f in ALL if not sys.argv[1:] or f.__name__ in sys.argv[1:]]: print("\n" + f.__name__ + ": " + f.__doc__); f()
    print("\nAll right." if not bad else f"\n{len(bad)} wrong: {bad}")
