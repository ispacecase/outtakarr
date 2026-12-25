"""A house somebody could live in: the public-domain library from lab/shelves.py on a real Jellyfin with two made-up people
who have been at it for two years, and on the real book programs from lab/books.py up. Nothing about it is tidy.
    python3 lab/house.py up      start it, and Outtakarr next to it on 127.0.0.1:18794
    python3 lab/house.py down    take it all away again"""
import datetime as D, http.cookiejar as J, json, os, pathlib, random, secrets, shutil, signal, subprocess, sys, time, urllib.error, urllib.parse as U, urllib.request as r
ROOT = pathlib.Path(__file__).resolve().parent.parent; CACHE = ROOT / ".cache"; HOUSE = CACHE / "house"; FILMS = CACHE / "shelves"; SHELVES = CACHE / "books" / "shelves"; BOX = "outtakarr-lab-house"; JF = "http://127.0.0.1:19602"
def http(u, d=None, h={}, m=None):
    q = r.Request(u, None if d is None else json.dumps(d).encode(), {"Content-Type": "application/json", **h}, method=m)
    with r.urlopen(q, timeout=120) as x: b = x.read(); return json.loads(b) if b else None
def jf(p, d=None, m=None, t=None): return http(JF + p, d, {"Authorization": 'MediaBrowser Client="lab", Device="lab", DeviceId="lab", Version="1"' + (f', Token="{t}"' if t else "")}, m)
def till(f, what, n=120):
    for _ in range(n):
        try:
            if x := f(): return x
        except Exception as e: last = e
        time.sleep(1)
    raise SystemExit(f"gave up on {what}")
def jelly():
    (HOUSE / "jf").mkdir(parents=True, exist_ok=True)
    if subprocess.run(["docker", "start", BOX], capture_output=True).returncode:
        subprocess.run(["docker", "run", "-d", "--name", BOX, "-e", f"PUID={os.getuid()}", "-e", f"PGID={os.getgid()}", "-p", "127.0.0.1:19602:8096", "-v", f"{HOUSE}/jf:/config", "-v", f"{FILMS}:/data:ro", "lscr.io/linuxserver/jellyfin"], check=True, stdout=subprocess.DEVNULL)
    till(lambda: jf("/System/Info/Public"), "jellyfin"); pw = HOUSE / "pw"
    if not pw.exists(): pw.write_text(secrets.token_hex(12))
    pw = pw.read_text()
    if not jf("/System/Info/Public").get("StartupWizardCompleted"):
        jf("/Startup/Configuration", {"UICulture": "en-US", "MetadataCountryCode": "US", "PreferredMetadataLanguage": "en"}, "POST"); till(lambda: jf("/Startup/User"), "first user")
        jf("/Startup/User", {"Name": "Vera", "Password": pw}, "POST"); jf("/Startup/Complete", {}, "POST")
    t = jf("/Users/AuthenticateByName", {"Username": "Vera", "Pw": pw})["AccessToken"]
    if not jf("/Library/VirtualFolders", t=t):
        for n, k, d in [("Movies", "movies", "movies"), ("Shows", "tvshows", "tv"), ("Music", "music", "music")]: jf(f"/Library/VirtualFolders?name={n}&collectionType={k}&refreshLibrary=true", {"LibraryOptions": {"PathInfos": [{"Path": "/data/" + d}]}}, "POST", t)
        jf("/Users/New", {"Name": "Ben", "Password": pw}, "POST", t); jf("/Auth/Keys?app=outtakarr", {}, "POST", t); time.sleep(5)
        till(lambda: not any(x["State"] != "Idle" for x in jf("/ScheduledTasks", t=t) if x["Key"] == "RefreshLibrary"), "the library", 400)
        rnd = random.Random(3); now = D.datetime.now()
        for who, films in [("Vera", ["Charade", "The General", "His Girl Friday", "Sherlock", "One Week", "A Trip to the Moon"]), ("Ben", ["Nosferatu", "Night of the Living Dead", "Charade", "Detour"])]:
            a = jf("/Users/AuthenticateByName", {"Username": who, "Pw": pw}); w, uid = a["AccessToken"], a["User"]["Id"]
            xs = jf(f"/Users/{uid}/Items?Recursive=true&IncludeItemTypes=Movie,Episode,Audio", t=w)["Items"]
            for i in xs:
                n = i["Name"]; d = now - D.timedelta(days=rnd.randint(2, 640), hours=rnd.randint(0, 5))
                if n.startswith("Charade") and who == "Vera": d = now.replace(year=now.year - 1)
                if any(n.startswith(f) for f in films) or i["Type"] == "Episode" and i.get("IndexNumber", 9) < 3 or i["Type"] == "Audio" and rnd.random() < .4: jf(f"/Users/{uid}/PlayedItems/{i['Id']}?datePlayed={d:%Y%m%d%H%M%S}", {}, "POST", w)
                elif n.startswith(("Tears", "Sintel")): jf(f"/UserItems/{i['Id']}/UserData?userId={uid}", {"PlaybackPositionTicks": int(i.get("RunTimeTicks", 6e9) * .4), "LastPlayedDate": f"{now - D.timedelta(days=9):%Y-%m-%dT%H:%M:%SZ}"}, "POST", w)
                if n.startswith("The General") and who == "Vera": jf(f"/Users/{uid}/FavoriteItems/{i['Id']}", {}, "POST", w)
    t = jf("/Users/AuthenticateByName", {"Username": "Vera", "Pw": pw})["AccessToken"] # one device, one sign-in
    return next(k["AccessToken"] for k in jf("/Auth/Keys", t=t)["Items"])
class App:
    def __init__(self): self.o = r.build_opener(r.HTTPCookieProcessor(J.MozillaCookieJar(HOUSE / "jar")))
    def __call__(self, p, b=None):
        try:
            with self.o.open(r.Request("http://127.0.0.1:18794/api/" + p, None if b is None else json.dumps(b).encode(), {"X-Outtakarr": "1", "Content-Type": "application/json"}), timeout=240) as x: return json.loads(x.read() or b"null")
        except urllib.error.HTTPError as e: return {"error": e.read()[:300].decode()}
def up():
    os.umask(0o077); HOUSE.mkdir(parents=True, exist_ok=True); HOUSE.chmod(0o700) # passwords and a sign-in lie in it
    key = jelly(); pid = HOUSE / "pid"
    if pid.exists():
        try: os.kill(int(pid.read_text()), signal.SIGTERM); time.sleep(1)
        except OSError: pass
    p = subprocess.Popen([str(ROOT / "outtakarr"), "serve", "--data", f"{HOUSE}/data", "--listen", "127.0.0.1:18794"], stdout=open(HOUSE / "log", "a"), stderr=subprocess.STDOUT, env={**os.environ, "HOME": str(HOUSE), "OUTTAKARR_SEEK": str(HOUSE)}, start_new_session=True); pid.write_text(str(p.pid)); time.sleep(2)
    a = App(); pw = (HOUSE / "pw").read_text(); code = HOUSE / "data/setup-code"
    if code.exists():
        print(a("first", {"Code": code.read_text().strip(), "Name": "vera", "Password": pw}))
        a("settings", {"roots": [{"path": str(SHELVES), "purpose": "library", "label": "Shelves"}, {"path": str(FILMS), "purpose": "library", "label": "Films"}], "setupDone": True, "seeding": [{"tracker": "", "none": True}]})
        print("jellyfin", a("conn", {"Kind": "jellyfin", "URL": JF, "Secret": {"apiKey": key}, "Mappings": [{"remote": "/data", "local": str(FILMS)}]}).get("error", "connected"))
        for n, c in json.loads((CACHE / "books.json").read_text()).items(): print(n, a("conn", {"Kind": n, "URL": c["url"], "Secret": {"apiKey": c["apiKey"]}, "Mappings": [{"remote": "/data", "local": str(SHELVES)}]}).get("error", "connected"))
        a("sync", {}); time.sleep(10)
    else: a("login", {"Name": "vera", "Password": pw})
    (HOUSE / "cookie").write_text("; ".join(f"{c.name}={c.value}" for c in next(h for h in a.o.handlers if hasattr(h, "cookiejar")).cookiejar)); print(len(a("rows", {"level": "title", "limit": 500}).get("rows", [])), "things on http://127.0.0.1:18794")
def down():
    try: os.kill(int((HOUSE / "pid").read_text()), signal.SIGTERM)
    except (OSError, ValueError): pass
    subprocess.run(["docker", "rm", "-f", BOX], capture_output=True); shutil.rmtree(HOUSE, ignore_errors=True)
if __name__ == "__main__": {"up": up, "down": down}[sys.argv[1]]()
