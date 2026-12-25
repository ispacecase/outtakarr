"""Two real copies of Outtakarr that belong together, on the real test programs (python3 lab/books.py up, and the test Plex).
One is next to the files; the other has an empty folder and nothing else. The road between them can be closed.
    python3 lab/two.py          prove it
    python3 lab/two.py stay     and leave both open to look at"""
import http.cookiejar as J, http.server, json, os, pathlib, re, secrets, shutil, socketserver, subprocess, sys, tempfile, threading, time, urllib.error, urllib.parse as U, urllib.request as r
ROOT = pathlib.Path(__file__).resolve().parent.parent; CACHE = ROOT / ".cache"; SHELVES = CACHE / "books" / "shelves"; FILMS = CACHE / "shelves"
S = tempfile.mkdtemp(prefix="outtakarr-two-"); bad = []; road = {"open": True, "bytes": 0, "paths": []}
def check(what, good, said=""): print("ok   " if good else "WRONG", what, said if not good or len(str(said)) < 90 else ""); good or bad.append(what)
class Road(http.server.BaseHTTPRequestHandler): # what a web server in front of home would do
    protocol_version = "HTTP/1.1"
    def log_message(self, *a): pass
    def go(self):
        n = int(self.headers.get("Content-Length") or 0); b = self.rfile.read(n) if n else None
        if not road["open"]: self.send_response(502); self.send_header("Content-Length", "0"); self.end_headers(); return
        road["paths"].append(self.path)
        q = r.Request("http://127.0.0.1:18791" + self.path, b, {k: v for k, v in self.headers.items() if k.lower() not in ("host", "connection")}, method=self.command)
        try: x = r.urlopen(q, timeout=240)
        except urllib.error.HTTPError as e: x = e
        except OSError: self.send_response(502); self.send_header('Content-Length', '0'); self.end_headers(); return
        d = x.read(); road["bytes"] += len(d); self.send_response(x.status)
        for k, v in x.headers.items():
            if k.lower() not in ("connection", "content-length", "transfer-encoding", "date"): self.send_header(k, v)
        self.send_header("Content-Length", str(len(d))); self.end_headers(); self.wfile.write(d)
    do_GET = do_POST = go
class Copy:
    def __init__(self, name, port, user):
        self.at, self.dir = f"http://127.0.0.1:{port}", f"{S}/{name}"; os.makedirs(self.dir)
        self.port, self.log = port, open(self.dir + "/log", "a"); self.o = r.build_opener(r.HTTPCookieProcessor(J.CookieJar())); self.start()
        for _ in range(50):
            if os.path.exists(self.dir + "/data/setup-code"): break
            time.sleep(.2)
        time.sleep(1); self("first", {"Code": open(self.dir + "/data/setup-code").read().strip(), "Name": user, "Password": secrets.token_hex(12)})
    def start(self): self.p = subprocess.Popen([str(ROOT / "outtakarr"), "serve", "--data", self.dir + "/data", "--listen", f"127.0.0.1:{self.port}"], stdout=self.log, stderr=subprocess.STDOUT, env={**os.environ, "HOME": self.dir, "OUTTAKARR_SEEK": self.dir})
    def stop(self): self.p.terminate(); self.p.wait()
    def raw(self, p, b=None, **h):
        q = r.Request(self.at + "/api/" + p, None if b is None else json.dumps(b).encode(), {"X-Outtakarr": "1", "Content-Type": "application/json", **h})
        try:
            with self.o.open(q, timeout=240) as x: return x.status, x.read(), x.headers
        except urllib.error.HTTPError as e: return e.code, e.read(), e.headers
    def __call__(self, p, b=None):
        c, d, _ = self.raw(p, b)
        try: x = json.loads(d or b"null")
        except ValueError: x = {"error": d[:200]}
        return x if c == 200 else {"error": (x or {}).get("error", c)}
    def rows(self): return sorted((x["title"], x["size"], x.get("form", "")) for x in self("rows", {"level": "title", "limit": 500})["rows"])
def wait(): # until .cache/two-road is taken away; anything but "open" in it closes the road
    f = CACHE / "two-road"; f.write_text("open")
    while f.exists(): road["open"] = f.read_text().strip() == "open"; time.sleep(.5)
def main():
    socketserver.ThreadingMixIn.daemon_threads = True
    srv = http.server.ThreadingHTTPServer(("127.0.0.1", 18793), Road); threading.Thread(target=srv.serve_forever, daemon=True).start()
    home = Copy("home", 18791, "vera"); away = None
    try:
        home("settings", {"roots": [{"path": str(SHELVES), "purpose": "library", "label": "Shelves"}, {"path": str(FILMS), "purpose": "library", "label": "Films"}], "setupDone": True, "seeding": [{"tracker": "", "none": True}]})
        for n, c in json.loads((CACHE / "books.json").read_text()).items():
            x = home("conn", {"Kind": n, "URL": c["url"], "Secret": {"apiKey": c["apiKey"]}, "Mappings": [{"remote": "/data", "local": str(SHELVES)}]}); check(n + " connects at home", "error" not in x, x.get("error", ""))
        prefs = subprocess.run(["docker", "exec", "outtakarr-test-plex", "cat", "/config/Library/Application Support/Plex Media Server/Preferences.xml"], capture_output=True, text=True).stdout
        key = re.search(r'PlexOnlineToken="([^"]+)"', prefs)[1]
        x = home("conn", {"Kind": "plex", "URL": "http://127.0.0.1:19401", "Secret": {"token": key}, "Mappings": [{"remote": "/data", "local": str(FILMS)}]}); check("Plex connects at home", "error" not in x, x.get("error", ""))
        home("sync", {}); time.sleep(8); home("sync", {}); time.sleep(3)
        accts = home("street?zone=UTC")["unlit"]; print("   can be lit:", [a["name"] for a in accts])
        away = Copy("away", 18792, "cody")
        k = home("link/code", {"URL": "http://127.0.0.1:18793"}); check("home makes a code", "code" in k, k.get("error", ""))
        t = time.time(); x = away("link/join", {"Code": k["code"], "Name": "laptop"}); check("the other copy takes it", "error" not in x, x.get("error", "")); print(f"   together in {time.time() - t:.1f} s, {road['bytes'] / 1e6:.1f} MB came over")
        want = home.rows(); check("both show the same library", want and away.rows() == want, len(want))
        print("  ", [x[0] for x in want]); print("  ", [(s["name"], s.get("trouble"), s.get("items")) for s in home("home")["sources"]], road["bytes"])
        film = next(x for x in want if x[0] in ("The General", "Charade", "Nosferatu"))
        def bits(c, body): return c("game", body)
        g = bits(away, {"Line": "look", "Zone": "UTC"}); check("the town can be walked there", "error" not in g, g.get("error", ""))
        away.key = [x for x in away("rows", {"level": "title", "limit": 500})["rows"]]
        art = next((x["key"] for x in away.key if away.raw("art?row=" + U.quote(x["key"]))[0] == 200), None); check("a cover comes from home", bool(art))
        n = road["bytes"]; away.raw("art?row=" + U.quote(art or "")); check("and only once", road["bytes"] == n)
        row = next(x["key"] for x in away.key if x["title"] == film[0])
        n = road["bytes"]; c, clip, h = away.raw("game/media?kind=clip&seed=1&row=" + U.quote(row)); print("   clip:", c, h.get("Content-Type"), len(clip) >> 10, "KB")
        check("a clip of a film that is only at home plays there", c in (200, 206) and len(clip) > 20000, clip[:200]); check("and the film itself did not come along", road["bytes"] - n < 40e6)
        if c in (200, 206): open(S + "/clip", "wb").write(clip); p = subprocess.run(["ffprobe", "-v", "error", "-show_entries", "stream=codec_type:format=duration", "-of", "csv=p=0", S + "/clip"], capture_output=True, text=True); check("it is a real clip", "video" in p.stdout or "audio" in p.stdout, p.stdout.split() + [p.stderr[:80]])
        song = next((x["key"] for x in away.key if x.get("form") == "audiobook"), None)
        if song: c, d, h = away.raw("game/media?kind=song&seed=1&row=" + U.quote(song)); print("   a voice from an audiobook:", c, len(d) >> 10, "KB")
        # Nothing secret came over.
        raw = b"".join(f.read_bytes() for f in pathlib.Path(away.dir + "/data").rglob("*") if f.is_file()); check("no key of any program came over", key.encode() not in raw and not any(c["apiKey"].encode() in raw for c in json.loads((CACHE / "books.json").read_text()).values()))
        # Closed road: both go on by themselves.
        road["open"] = False; home("game", {"Line": "inventory", "Zone": "UTC"}); away("game", {"Line": "wait", "Zone": "UTC"})
        check("the library is still there without home", away.rows() == want); book = next(x for x in away.key if x["title"] == "Dracula")
        ch = {"rows": [book["key"]], "copies": ["library", "other"], "jobs": "keep", "manager": "leave", "refresh": True}
        files = lambda: sorted(str(f) for f in (SHELVES / "books/Bram Stoker").rglob("*") if f.is_file()); before = files()
        p = away("preview", ch); check("a cleanup can be looked over without home", p.get("asOf") and p["plan"]["steps"] is not None and not p["plan"].get("blocks"), p.get("error", "") or [b["text"] for b in p["plan"].get("blocks") or []])
        x = away("wish", ch); check("and said yes to", "error" not in x, x.get("error", "")); check("nothing has happened yet", files() == before and before)
        away.stop(); away.start(); time.sleep(2); check("it all survives a restart without home", away.rows() == want and len(away("wishes")) == 1)
        road["open"] = True; x = away("link/now", {}); check("they meet again", "error" not in x, x.get("error", ""))
        for _ in range(40):
            if not files(): break
            time.sleep(.5)
        for _ in range(60):
            if all(o["state"] != "running" for o in home("ops")): break
            time.sleep(.5)
        check("the book went, at home, where the files are", not files(), files()); ops = home("ops"); check("once", len([o for o in ops if o["state"] == "done"]) == 1, [o["state"] for o in ops])
        away("link/now", {}); away("link/now", {}); check("and stays once", len(home("ops")) == 1)
        said = lambda c: [l.get("in") for l in c("game")["log"] if l.get("in")] if "log" in c("game") else c("game"); print("   the story here and there:", said(home), said(away)); check("the story is the same in both", said(home) == said(away))
        its = away("bin"); its = its.get("items", its) if isinstance(its, dict) else its; p = away("preview/bin", {"kind": "restore", "rows": [i["id"] for i in its]}); x = away("run", {"plan": p.get("id"), "sure": True}); time.sleep(3)
        check("putting it back works from there too", files() == before, x); time.sleep(6)
        home.stop(); away.rows(); check("with home itself switched off it still answers", away.rows() == want); home.start(); time.sleep(3)
        if "stay" in sys.argv: [open(f"{CACHE}/two-{n}", "w").write("; ".join(f"{k.name}={k.value}" for h in c.o.handlers if isinstance(h, r.HTTPCookieProcessor) for k in h.cookiejar)) for n, c in (("home", home), ("away", away))]; print("Home:", home.at, " Away:", away.at, flush=True); wait(); road["open"] = True
        x = away("link/leave", {}); check("they can go separate ways", x.get("told") and not away("rows", {"level": "title"}).get("rows"), x); check("the story stays", bool(away("game").get("log")))
        print("   asked over the road:", len(road["paths"]), "times,", f"{road['bytes'] / 1e6:.1f} MB")
    finally:
        for c in (home, away):
            if c: c.stop(); t = open(c.dir + "/log").read(); print("--", c.dir.split("/")[-1], t[-700:])
        srv.shutdown(); shutil.rmtree(S)
    print("All right." if not bad else f"{len(bad)} wrong: {bad}")
if __name__ == "__main__": main()
