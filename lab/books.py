"""Real book, audiobook and comic servers with the test library in them (see shelves.py), and two people who read.
    python3 lab/books.py up      start, fill and read a little
    python3 lab/books.py down    stop them and forget everything
Keys and throwaway passwords go to .cache/books.json, which stays on this machine."""
import json, os, pathlib, secrets, subprocess, sys, time, urllib.error, urllib.request as r
ROOT = pathlib.Path(__file__).resolve().parent.parent; CACHE = ROOT / ".cache"; SHELVES = CACHE / "shelves"; DATA = CACHE / "books"; KEEP = CACHE / "books.json"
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
    KEEP.write_text(json.dumps(out)); KEEP.chmod(0o600); print("Up:", ", ".join(out))
def down():
    for n in RUN: sh("docker", "rm", "-f", "outtakarr-lab-" + n)
    if DATA.exists(): sh("docker", "run", "--rm", "-v", f"{CACHE}:/c", "alpine", "rm", "-rf", "/c/books")
    KEEP.unlink(missing_ok=True); print("Gone.")
{"up": up, "down": down}[sys.argv[1]]()
