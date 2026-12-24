"""Real book, audiobook and comic servers with the test library in them (see shelves.py), and two people who read.
    python3 lab/books.py up      start, fill and read a little
    python3 lab/books.py down    stop them and forget everything
Keys and throwaway passwords go to .cache/books.json, which stays on this machine."""
import json, os, pathlib, secrets, subprocess, sys, time, urllib.error, urllib.request as r
ROOT = pathlib.Path(__file__).resolve().parent.parent; CACHE = ROOT / ".cache"; DATA = CACHE / "books"; SHELVES = DATA / "shelves"; KEEP = CACHE / "books.json"
RUN = {"audiobookshelf": ("ghcr.io/advplyr/audiobookshelf", 19501, 80, ["-v", f"{DATA}/abs/config:/config", "-v", f"{DATA}/abs/metadata:/metadata"]),
       "kavita": ("jvmilazz0/kavita", 19502, 5000, ["-v", f"{DATA}/kavita:/kavita/config"]),
       "komga": ("gotson/komga", 19503, 25600, ["-v", f"{DATA}/komga:/config", "--user", f"{os.getuid()}:{os.getgid()}"])}
def sh(*a): return subprocess.run(a, capture_output=True, text=True)
def ask(n, path, body=None, method=None, **h):
    d = None if body is None else json.dumps(body).encode()
    q = r.Request(f"http://127.0.0.1:{RUN[n][1]}{path}", data=d, method=method or ("POST" if d is not None else "GET"), headers={"Content-Type": "application/json", **{k.replace("_", "-"): v for k, v in h.items()}})
    try:
        with r.urlopen(q, timeout=60) as f: b = f.read()
    except urllib.error.HTTPError as e: raise SystemExit(f"{n} {path}: {e.code} {e.read()[:300]}")
    try: return json.loads(b)
    except ValueError: return b.decode(errors="replace")
def ready(n, path):
    for _ in range(120):
        try: r.urlopen(f"http://127.0.0.1:{RUN[n][1]}{path}", timeout=3); return
        except urllib.error.HTTPError as e:
            if e.code < 500: return
        except OSError: pass
        time.sleep(1)
    raise SystemExit(n + " did not start")
def till(what, f):
    for _ in range(90):
        x = f()
        if x: return x
        time.sleep(1)
    raise SystemExit("still waiting for " + what)
def up():
    if not SHELVES.exists(): # a copy of its own, so that things can really be let go
        SHELVES.mkdir(parents=True); [subprocess.run(["cp", "-r", str(CACHE / "shelves" / d), str(SHELVES)], check=True) for d in ("books", "audiobooks", "comics")]
    for n, (image, port, inside, more) in RUN.items():
        for m in more:
            if ":" in m and m.startswith("/"): pathlib.Path(m.split(":")[0]).mkdir(parents=True, exist_ok=True)
        sh("docker", "rm", "-f", "outtakarr-lab-" + n); x = sh("docker", "run", "-d", "--name", "outtakarr-lab-" + n, "-p", f"127.0.0.1:{port}:{inside}", "-v", f"{SHELVES}:/data:ro", *more, image)
        if x.returncode: raise SystemExit(x.stderr)
    out, pw = {}, secrets.token_urlsafe(16) + "aA1!"
    ready("audiobookshelf", "/ping"); ask("audiobookshelf", "/init", {"newRoot": {"username": "vera", "password": pw}})
    u = ask("audiobookshelf", "/login", {"username": "vera", "password": pw})["user"]; T = {"Authorization": "Bearer " + (u.get("accessToken") or u["token"])}
    libs = [ask("audiobookshelf", "/api/libraries", {"name": n, "mediaType": "book", "folders": [{"fullPath": p}]}, **T) for n, p in (("Audiobooks", "/data/audiobooks"), ("Books", "/data/books"))]
    for l in libs: ask("audiobookshelf", f"/api/libraries/{l['id']}/scan", {}, **T)
    items = till("audiobookshelf's scan", lambda: (lambda x: x if len(x) >= 4 else None)(ask("audiobookshelf", f"/api/libraries/{libs[0]['id']}/items?limit=0", **T)["results"]))
    ask("audiobookshelf", "/api/users", {"username": "ben", "password": pw, "type": "user", "isActive": True, "permissions": {"download": True, "accessAllLibraries": True, "accessAllTags": True, "accessExplicitContent": True}, "librariesAccessible": []}, **T)
    b = ask("audiobookshelf", "/login", {"username": "ben", "password": pw})["user"]; B = {"Authorization": "Bearer " + (b.get("accessToken") or b["token"])}
    for i, (who, part, done) in enumerate([(T, 1, True), (T, .42, False), (B, .2, False)]):
        d = items[i]["media"]["duration"]; ask("audiobookshelf", f"/api/me/progress/{items[i]['id']}", {"duration": d, "currentTime": d * part, "progress": part, "isFinished": done}, "PATCH", **who)
    out["audiobookshelf"] = {"url": "http://127.0.0.1:19501", "apiKey": ask("audiobookshelf", "/api/api-keys", {"name": "outtakarr", "userId": u["id"], "isActive": True}, **T)["apiKey"]["apiKey"]}
    ready("komga", "/api/v1/claim"); ask("komga", "/api/v1/claim", {}, X_Komga_Email="vera@example.org", X_Komga_Password=pw)
    import base64; K = {"Authorization": "Basic " + base64.b64encode(f"vera@example.org:{pw}".encode()).decode()}
    for n, p in (("Comics", "/data/comics"), ("Books", "/data/books")): ask("komga", "/api/v1/libraries", {"name": n, "root": p, "importComicInfoBook": True, "importComicInfoSeries": True, "importComicInfoCollection": True, "importComicInfoReadList": True, "importComicInfoSeriesAppendVolume": False, "importEpubBook": True, "importEpubSeries": True, "importMylarSeries": False, "importLocalArtwork": True, "importBarcodeIsbn": False, "scanForceModifiedTime": False, "scanInterval": "DISABLED", "scanOnStartup": False, "scanCbx": True, "scanPdf": True, "scanEpub": True, "scanDirectoryExclusions": [], "repairExtensions": False, "convertToCbz": False, "emptyTrashAfterScan": False, "seriesCover": "FIRST", "hashFiles": False, "hashPages": False, "hashKoreader": False, "analyzeDimensions": False}, **K)
    bs = till("komga's scan", lambda: (lambda x: x if len(x) >= 18 and all(y["media"]["status"] == "READY" for y in x) else None)(ask("komga", "/api/v1/books/list?unpaged=true", {}, **K)["content"]))
    cs = sorted((b for b in bs if "Pepper" in b["seriesTitle"]), key=lambda b: b["name"])
    ask("komga", f"/api/v1/books/{cs[0]['id']}/read-progress", {"completed": True}, "PATCH", **K); ask("komga", f"/api/v1/books/{cs[1]['id']}/read-progress", {"page": 3}, "PATCH", **K)
    ask("komga", "/api/v2/users", {"email": "ben@example.org", "password": pw, "roles": ["PAGE_STREAMING"]}, **K)
    out["komga"] = {"url": "http://127.0.0.1:19503", "apiKey": ask("komga", "/api/v2/users/me/api-keys", {"comment": "outtakarr"}, **K)["key"]}
    ready("kavita", "/api/health"); ask("kavita", "/api/Account/register", {"username": "vera", "password": pw, "email": "vera@example.org"})
    v = ask("kavita", "/api/Account/login", {"username": "vera", "password": pw}); V = {"Authorization": "Bearer " + v["token"]}
    out["kavita"] = {"url": "http://127.0.0.1:19502", "apiKey": v.get("apiKey") or next(k["key"] for k in v["authKeys"])}
    for n, t, p in (("Comics", 1, "/data/comics"), ("Books", 2, "/data/books")): ask("kavita", "/api/Library/create", {"id": 0, "name": n, "type": t, "folders": [p], "folderWatching": False, "includeInDashboard": True, "includeInSearch": True, "manageCollections": False, "manageReadingLists": False, "allowScrobbling": False, "allowMetadataMatching": False, "enableMetadata": True, "removePrefixForSortName": False, "fileGroupTypes": [1, 2, 3], "excludePatterns": [], "inheritWebLinksFromFirstChapter": False, "defaultLanguage": "", "metadataProvider": 2 if t == 2 else 4}, **V)
    F = {"statements": [], "combination": 1, "limitTo": 0, "sortOptions": {"isAscending": True, "sortField": 1}}
    def seen(): return ask("kavita", "/api/Series/all-v2?PageNumber=1&PageSize=100", F, **V)
    till("kavita's scan of the comics", lambda: any(s["libraryId"] == 1 for s in seen())); ask("kavita", "/api/Library/scan?libraryId=2&force=true", {}, **V)
    till("kavita's scan of the books", lambda: sum(s["libraryId"] == 2 for s in seen()) >= 13); time.sleep(3)
    pc = next(s for s in seen() if s["libraryId"] == 1); d = ask("kavita", f"/api/Series/series-detail?seriesId={pc['id']}", **V)
    for c, n in zip(d["chapters"], (d["chapters"][0]["pages"], 3)): ask("kavita", "/api/Reader/progress", {"volumeId": c["volumeId"], "chapterId": c["id"], "pageNum": n, "seriesId": pc["id"], "libraryId": 1}, **V)
    KEEP.write_text(json.dumps(out)); KEEP.chmod(0o600); print("Up:", ", ".join(out))
def down():
    for n in RUN: sh("docker", "rm", "-f", "outtakarr-lab-" + n)
    if DATA.exists(): sh("docker", "run", "--rm", "-v", f"{CACHE}:/c", "alpine", "rm", "-rf", "/c/books")
    KEEP.unlink(missing_ok=True); print("Gone.")
def prove():
    """The app itself, on all of these at once: does it see one library, and can it let a book go and get it back?"""
    import http.cookiejar as J, shutil, tempfile
    S = tempfile.mkdtemp(prefix="outtakarr-books-"); at = "http://127.0.0.1:18798"
    P = subprocess.Popen([str(ROOT / "outtakarr"), "serve", "--data", S + "/data", "--listen", "127.0.0.1:18798"], stdout=open(S + "/log", "w"), stderr=subprocess.STDOUT, env={**os.environ, "HOME": S, "OUTTAKARR_SEEK": S})
    o = r.build_opener(r.HTTPCookieProcessor(J.CookieJar())); bad = []
    def a(p, b=None):
        try: return json.loads(o.open(r.Request(at + "/api/" + p, None if b is None else json.dumps(b).encode(), {"X-Outtakarr": "1", "Content-Type": "application/json"}), timeout=120).read() or "null")
        except urllib.error.HTTPError as e: return {"error": e.read().decode()[:300]}
    def check(what, good, said=""): print("ok   " if good else "WRONG", what, said); good or bad.append(what)
    try:
        for _ in range(50):
            if os.path.exists(S + "/data/setup-code"): break
            time.sleep(.2)
        time.sleep(1); a("first", {"Code": open(S + "/data/setup-code").read().strip(), "Name": "vera", "Password": secrets.token_hex(12)})
        x = a("conn", {"Kind": "books", "Options": {"folder": str(SHELVES / "books")}}); check("a folder nobody allowed is refused", "error" in x, x.get("error", ""))
        print(a("settings", {"roots": [{"path": str(SHELVES), "purpose": "library", "label": "Shelves"}, {"path": str(CACHE / "calibre"), "purpose": "library", "label": "Calibre"}], "setupDone": True, "seeding": [{"tracker": "", "none": True}]}) or "")
        for n, c in json.loads(KEEP.read_text()).items():
            x = a("conn", {"Kind": n, "URL": c["url"], "Secret": {"apiKey": c["apiKey"]}, "Mappings": [{"remote": "/data", "local": str(SHELVES)}]}); check(n + " connects", "error" not in x, x.get("error", ""))
        x = a("conn", {"Kind": "books", "Name": "Folder", "Options": {"folder": str(SHELVES)}}); check("the plain folder connects", "error" not in x, x.get("error", ""))
        x = a("conn", {"Kind": "calibre", "Options": {"folder": str(CACHE / "calibre")}}); check("Calibre connects", "error" not in x, x.get("error", ""))
        a("sync", {}); time.sleep(6)
        rows = a("rows", {"level": "title", "limit": 200})["rows"]
        for x in sorted(rows, key=lambda x: x["title"]): print("  ", x["title"], "|", x.get("form", ""), x["size"], "| played", x.get("watchedBy"), x.get("percent"), "| copies", x.get("copies"), "| ready", x.get("ready"))
        if "stay" in sys.argv: input(f"{at} is up. Enter to stop.")
        comic = next(x for x in rows if x["title"] == "Pepper & Carrot"); p = a("preview", {"rows": [comic["key"]], "copies": ["library", "other"], "jobs": "keep", "manager": "leave"})
        check("a comic somebody is in the middle of stays", bool(p.get("blocks")), [b.get("text") for b in p.get("blocks") or []])
        for name in ("Dracula", "Alice in Wonderland (Drama)"):
            t = next((x for x in rows if x["title"] == name and any("Shelves" in s.get("text", "") for s in a("preview", {"rows": [x["key"]], "copies": ["library", "other"], "jobs": "keep", "manager": "leave"}).get("steps") or [])), None); check(name + " is there", bool(t))
            if not t: continue
            files = lambda: sorted(str(f) for d in ("books/Bram Stoker", "audiobooks/Lewis Carroll") for f in (SHELVES / d).rglob("*") if f.is_file() and name.split()[0] in str(f))
            before = files(); p = a("preview", {"rows": [t["key"]], "copies": ["library", "other"], "jobs": "keep", "manager": "leave", "refresh": True})
            print("   steps:", [s["kind"] + " " + s.get("text", "")[:70] for s in p.get("steps") or []], "blocks:", [b.get("text") for b in p.get("blocks") or []], p.get("error", ""))
            if p.get("blocks") or "error" in p: check("letting go of " + name, False); continue
            a("run", {"plan": p["id"], "sure": True}); time.sleep(5); check(name + " is gone", not files(), str(files()))
            b = a("bin"); its = b.get("items", b) if isinstance(b, dict) else b; print("   bin:", len(its))
            p = a("preview/bin", {"kind": "restore", "rows": [i["id"] for i in its]}); a("run", {"plan": p["id"], "sure": True})
            time.sleep(3); check(name + " is back", bool(before) and files() == before, str(len(files())))
    finally:
        P.terminate(); P.wait(); print(open(S + "/log").read()[-600:]); shutil.rmtree(S)
    print("All right." if not bad else f"{len(bad)} wrong: {bad}")
{"up": up, "down": down, "prove": prove}[sys.argv[1]]()
