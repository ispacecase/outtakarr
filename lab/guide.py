#!/usr/bin/env python3
"""Does what docs/setup.md says, word for word, on an empty Debian machine with a real SSH login.
    ./dev release <version> && python3 lab/guide.py      the files come from dist/ instead of GitHub, the rest is as printed"""
import json, pathlib, re, shlex, subprocess, tempfile, time, urllib.request as U, http.cookiejar as J, secrets, pexpect, atexit
ROOT = pathlib.Path(__file__).resolve().parent.parent; N = "outtakarr-box-guide"; bad = []
T = tempfile.TemporaryDirectory(prefix="outtakarr-guide-"); D = pathlib.Path(T.name)
run = lambda *a, **k: subprocess.run(a, text=True, capture_output=True, **k)
def check(what, ok, more=""): print("  ok   " if ok else "  WRONG", what, "" if ok else str(more)[-700:], flush=True); ok or bad.append(what)
root = lambda c: run("docker", "exec", N, "sh", "-c", c)
run("docker", "rm", "-f", N); atexit.register(lambda: run("docker", "rm", "-f", N))
r = run("docker", "run", "-d", "--name", N, "-h", "my-seedbox", "-v", f"{ROOT}/dist:/dist:ro", "outtakarr-lab-box", "sleep", "infinity"); assert r.returncode == 0, r.stderr
r = root("apt-get update -qq && apt-get install -y -qq openssh-server >/dev/null 2>&1; mkdir -p /run/sshd /home/me/.ssh /home/me/media/films; dd if=/dev/urandom of=/home/me/media/films/a.mkv bs=1M count=3 2>/dev/null; chsh -s /bin/bash me; chown -R me /home/me; which sshd"); assert "sshd" in r.stdout, r
run("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", str(D / "key")); pub = (D / "key.pub").read_text().strip()
root(f"echo '{pub}' > /home/me/.ssh/authorized_keys; chown me /home/me/.ssh/authorized_keys; chmod 600 /home/me/.ssh/authorized_keys; /usr/sbin/sshd")
run("docker", "exec", "-d", N, "python3", "-m", "http.server", "9000", "--bind", "127.0.0.1", "-d", "/dist"); time.sleep(1)
ip = run("docker", "inspect", "-f", "{{range .NetworkSettings.Networks}} {{.IPAddress}}{{end}}", N).stdout.split()[0]
(D / "conf").write_text(f"Host my-seedbox {ip}\n  HostName {ip}\n  User me\n  IdentityFile {D}/key\n  IdentitiesOnly yes\n  StrictHostKeyChecking no\n  UserKnownHostsFile /dev/null\n  LogLevel ERROR\n")
clean = lambda s: re.sub(r"\x1b\[[0-9;?]*[A-Za-z]|\r", "", s)
def seed(cmd): r = run("ssh", "-F", str(D / "conf"), "my-seedbox", "bash -lc " + shlex.quote(cmd)); return clean(r.stdout + r.stderr)
print("== the install line, over SSH, with only Enter")
p = pexpect.spawn("ssh", ["-F", str(D / "conf"), "-tt", "my-seedbox"], encoding="utf8", timeout=60, dimensions=(50, 200)); p.expect(r"\$ ")
p.sendline("curl -fsSL http://127.0.0.1:9000/install.sh | OUTTAKARR_FROM=http://127.0.0.1:9000 sh; echo FIN''ISHED"); out = ""
for _ in range(12): # pressing Enter is always a fine answer
    i = p.expect(["FINISHED", pexpect.TIMEOUT], timeout=60 if not out else 8); out += p.before
    if i == 0: break
    p.sendline("")
out = clean(out); print("\n".join("    | " + l for l in out.strip().splitlines())); p.sendline("exit"); p.close()
home = re.search(r"http://[\d.]+:\d+/\S*", out[out.rfind("Open this"):]); check("only Enter ends at an address", bool(home), out)
check("and it opens from another machine", "Outtakarr" in U.urlopen(home[0].split("#")[0], timeout=9).read().decode())
print("== outtakarr open, after signing in again, and the tunnel this time")
p = pexpect.spawn("ssh", ["-F", str(D / "conf"), "-tt", "my-seedbox"], encoding="utf8", timeout=40, dimensions=(50, 200)); p.expect(r"\$ "); p.sendline("outtakarr open"); p.expect("press Enter for"); n = re.findall(r"(\d)  A private tunnel", clean(p.before))[-1]; p.sendline(n)
p.expect([r"\$ $", pexpect.TIMEOUT], timeout=15); out = clean(p.before); print("\n".join("    | " + l for l in out.strip().splitlines())); p.close()
line = re.search(r"ssh -N -L \S+ .*\S", out); url = re.search(r"http://127\.0\.0\.1:\d+/\S*", out); check("it prints the line for the tunnel and an address", bool(line and url), out)
print("== the tunnel, as printed")
tun = subprocess.Popen(["ssh", "-F", str(D / "conf")] + line[0].split()[1:], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True); atexit.register(tun.kill); time.sleep(3)
check("it keeps standing and says nothing", tun.poll() is None, tun.poll()); o = U.build_opener(U.HTTPCookieProcessor(J.CookieJar()))
page = o.open(url[0].split("#")[0], timeout=9).read().decode(); check("the address opens Outtakarr on this computer", "Outtakarr" in page, page[:200]); base = re.match(r"http://[^/]+", url[0])[0]
def api(path, body=None):
    try: return json.loads(o.open(U.Request(base + "/api/" + path, None if body is None else json.dumps(body).encode(), {"X-Outtakarr": "1", "Content-Type": "application/json"}), timeout=20).read() or b"null")
    except U.HTTPError as e: return {"error": e.read().decode()[:300]}
code = seed("outtakarr code"); print("    |", "(the setup code)" if code.strip() else "nothing"); want = re.findall(r"[A-Za-z0-9]{4,}(?:-[A-Za-z0-9]+)*", code)
check("the address has the setup code in it already", "#" in url[0] and any(w in url[0] for w in want if len(w) > 5), "no code in the address")
pw = secrets.token_hex(9); ok = any("error" not in (api("first", {"Code": w, "Name": "ann", "Password": pw}) or {}) for w in want if len(w) > 5); check("the code makes the first account", ok, "refused")
check("settings open", "roots" in (api("settings") or {}), api("settings"))
print("== later")
s = seed("outtakarr status"); print("\n".join("    | " + l for l in s.strip().splitlines())); check("status shows the address", "127.0.0.1" in s, s)
s = seed("outtakarr open --ports 10000-10100 </dev/null"); check("open --ports is understood", "unknown" not in s.lower() and "flag" not in s.lower(), s)
print("== a helper")
s = seed("curl -fsSL http://127.0.0.1:9000/install.sh | OUTTAKARR_FROM=http://127.0.0.1:9000 sh -s -- helper --allow /home/me/media --stay"); check("it prints a key", bool(re.search(r"[A-Za-z0-9_-]{24,}", s)), s); check("and listens on 8790 of its own machine only", "127.0.0.1:8790" in root("cat /proc/net/tcp >/dev/null; python3 -c \"\nfor l in open('/proc/net/tcp').read().splitlines()[1:]:\n    a,st=l.split()[1],l.split()[3]\n    if st=='0A': h,p=a.split(':'); print('.'.join(str(int(h[i:i+2],16)) for i in (6,4,2,0))+':'+str(int(p,16)))\n\"").stdout, s)
print("== backup, another server, a new path")
s = seed("cd ~ && outtakarr backup"); f = re.search(r"\S*backup\S*", " ".join(re.findall(r"\S+", s))); print("    |", s.strip().splitlines()[-1] if s.strip() else ""); files = seed("ls -t ~ | head -5"); check("backup makes a file", "outtakarr" in files or "backup" in files, s + files)
s = seed("outtakarr stop && outtakarr start --base /outtakarr"); time.sleep(2); port = re.search(r"127\.0\.0\.1:(\d+)", seed("outtakarr status")); got = seed(f"curl -s -o /dev/null -w '%{{http_code}}' http://127.0.0.1:{port[1] if port else 0}/outtakarr/"); check("stop, then start --base /outtakarr", got.strip().endswith("200"), s + got)
s = seed("outtakarr password --help 2>&1 | head -5; outtakarr help"); gone = [w for w in ("open", "status", "code", "password", "backup", "restore", "start", "stop", "update") if w not in s]; check("every command in the guide exists", not gone, gone)
print("\nAll right." if not bad else f"\n{len(bad)} wrong: " + "; ".join(bad)); raise SystemExit(len(bad))
