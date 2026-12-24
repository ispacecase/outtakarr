#!/usr/bin/env python3
"""Drives the disposable lab: `lab.py up radarr qbittorrent`, `lab.py setup radarr`, `lab.py down`.
Connection details land in lab/.data/lab.json. Every password here is a made-up lab password."""
import base64, http.cookiejar as cookies, json, os, re, subprocess, sys, time, urllib.error, urllib.parse as u, urllib.request as r
HERE = os.path.dirname(os.path.abspath(__file__)); D = HERE + "/.data"; PW = "lab-password-1"
LAB = D + "/lab.json"
def dc(*a, **k): return subprocess.run(["docker", "compose", "--progress", "quiet", *a], cwd=HERE, check=True, text=True, **k)
def logs(s): return subprocess.run(["docker", "compose", "logs", "--no-color", s], cwd=HERE, text=True, capture_output=True).stdout
def save(name, **c):
    d = json.load(open(LAB)) if os.path.exists(LAB) else {}; d[name] = c; json.dump(d, open(LAB, "w"), indent=1); print("ready:", name)
def conn(n): return json.load(open(LAB))[n]
def http(url, data=None, headers={}, method=None, opener=None, form=False, raw=False):
    h = dict(headers); b = None
    if data is not None:
        b = u.urlencode(data).encode() if form else json.dumps(data).encode()
        h.setdefault("Content-Type", "application/x-www-form-urlencoded" if form else "application/json")
    q = r.Request(url, b, h, method=method)
    try: x = (opener or r.build_opener()).open(q, timeout=90).read()
    except urllib.error.HTTPError as e: raise RuntimeError(f"{method or ''} {url} -> {e.code} {e.read()[:600]}")
    if raw: return x
    try: return json.loads(x) if x else None
    except ValueError: return x.decode("utf8", "replace")
def wait(f, secs=180, every=2, what=""):
    end = time.time() + secs; err = None
    while time.time() < end:
        try:
            v = f()
            if v: return v
        except Exception as e: err = e
        time.sleep(every)
    raise SystemExit(f"timed out waiting for {what or f}: {err}")
MAP = [{"remote": "/data", "local": D + "/media"}]
# ---- qBittorrent
def qb(base="http://127.0.0.1:19080", pw=PW):
    o = r.build_opener(r.HTTPCookieProcessor(http_jar()))
    x = http(base + "/api/v2/auth/login", {"username": "admin", "password": pw}, {"Referer": base}, opener=o, form=True, raw=True)
    if x not in (b"Ok.", b""): raise RuntimeError(x)
    return lambda p, d=None, **k: http(base + "/api/v2/" + p, d, {"Referer": base}, opener=o, form=True, **k)
def http_jar(): return cookies.CookieJar()
def setup_qbittorrent():
    try: q = qb()
    except Exception:
        pw = wait(lambda: re.findall(r"session: (\S+)", logs("qbittorrent")), what="qb password")[-1]; q = qb(pw=pw)
    q("app/setPreferences", {"json": json.dumps({"web_ui_password": PW, "save_path": "/data/downloads", "dht": False, "pex": False, "lsd": False, "max_ratio_enabled": False, "bypass_local_auth": False, "torrent_content_layout": "Original", "queueing_enabled": False})})
    q = qb()
    if "radarr" not in q("torrents/categories"):
        for c in ("radarr", "sonarr", "lidarr", "readarr", "whisparr"): q("torrents/createCategory", {"category": c, "savePath": f"/data/downloads/{c}"})
    save("qbittorrent", kind="qbittorrent", url="http://127.0.0.1:19080", username="admin", password=PW, mappings=MAP)
# ---- seeder
def tr(method, base="http://127.0.0.1:19090", auth=None, **args):
    h = {} if not auth else {"Authorization": "Basic " + base64.b64encode(auth.encode()).decode()}
    for _ in range(2):
        try: return json.loads(r.urlopen(r.Request(base + "/transmission/rpc", json.dumps({"method": method, "arguments": args}).encode(), h), timeout=30).read())
        except urllib.error.HTTPError as e:
            if e.code != 409: raise
            h["X-Transmission-Session-Id"] = e.headers["X-Transmission-Session-Id"]
def setup_seeder():
    wait(lambda: tr("session-get"), what="seeder"); tr("session-set", **{"dht-enabled": False, "pex-enabled": False, "download-dir": "/data/seed", "incomplete-dir-enabled": False})
    for x in json.load(open(D + "/hub/index.json")):
        if x["kind"] == "torrent" and not x["cross"]:
            tr("torrent-add", metainfo=base64.b64encode(open(f"{D}/hub/dl/{x['file']}", "rb").read()).decode(), **{"download-dir": "/data/seed"})
    print("seeding", len(tr("torrent-get", fields=["id"])["arguments"]["torrents"]))
# ---- Arr apps
ARR = {"radarr": (19078, "v3"), "radarr4k": (19079, "v3"), "sonarr": (19089, "v3"), "lidarr": (19086, "v1"), "readarr": (19087, "v1"), "whisparr": (19069 + 0, "v3"), "whisparr3": (19071, "v3")}
def arr(name):
    port, v = ARR[name]; key = re.search("<ApiKey>(.+?)<", open(f"{D}/{name}/config.xml").read())[1]
    f = lambda p, d=None, method=None: http(f"http://127.0.0.1:{port}/api/{v}/{p}", d, {"X-Api-Key": key}, method)
    f.key = key; f.url = f"http://127.0.0.1:{port}"; return f
def cmd(a, **c):
    x = a("command", c); return wait(lambda: (lambda s: s if s["status"] in ("completed", "failed", "aborted") else None)(a(f"command/{x['id']}")), what=c["name"])
def fill(a, res, impl, name, fields, **top):
    s = next(x for x in a(res + "/schema") if x["implementation"] == impl)
    for f in s["fields"]:
        if f["name"] in fields: f["value"] = fields[f["name"]]
    s.update(name=name, enable=True, **top); s.pop("presets", None); return a(res + "?forceSave=true", s)
def setup_arr(name, kind, root, cat, catfield, indexcats, client="qBittorrent"):
    a = wait(lambda: (lambda a: a and a("system/status") and a)(arr(name)), what=name)
    host = a("config/host"); host.update(authenticationMethod="forms", authenticationRequired="enabled", username="lab", password=PW, passwordConfirmation=PW, analyticsEnabled=False); a("config/host", host, "PUT")
    if name.startswith("lidarr") or name == "readarr":
        if not a("rootfolder"): a("rootfolder", {"path": root, "name": "lab", "defaultMetadataProfileId": 1, "defaultQualityProfileId": 1, "defaultMonitorOption": "all", "defaultNewItemMonitorOption": "all", "defaultTags": [], "isCalibreLibrary": False})
    elif not a("rootfolder"): a("rootfolder", {"path": root})
    if not a("downloadclient"):
        fill(a, "downloadclient", "QBittorrent", "qb", {"host": "qbittorrent", "port": 19080, "username": "admin", "password": PW, catfield: cat}, protocol="torrent", priority=1, removeCompletedDownloads=False, removeFailedDownloads=False)
    if not a("indexer"):
        f = {"baseUrl": "http://hub:6969/torznab", "apiPath": "/api", "categories": indexcats, "minimumSeeders": 1}
        if "sonarr" in name: f["animeCategories"] = []
        fill(a, "indexer", "Torznab", "lab", f, enableRss=True, enableAutomaticSearch=True, enableInteractiveSearch=True, protocol="torrent", priority=1)
    for q in a("qualitydefinition"):
        if q.get("minSize"): q["minSize"] = 0; a(f"qualitydefinition/{q['id']}", q, "PUT")
    save(name, kind=kind, url=a.url, apiKey=a.key, mappings=MAP); return a
def add_movies(a, titles, search=True, root="/data/library/movies"):
    have = {m["tmdbId"] for m in a("movie")}
    prof = next(p for p in a("qualityprofile") if p["name"] == "HD-1080p")["id"]
    for t, y in titles:
        m = next(x for x in a("movie/lookup?term=" + u.quote(f"{t} {y}")) if x["title"] == t and x["year"] == y)
        if m["tmdbId"] in have: continue
        m.update(qualityProfileId=prof, rootFolderPath=root, monitored=True, minimumAvailability="released", addOptions={"searchForMovie": search}); a("movie", m)
MOV = [("Night of the Living Dead", 1968), ("His Girl Friday", 1940), ("Charade", 1963), ("Detour", 1945), ("The General", 1926), ("Nosferatu", 1922)]
def setup_radarr():
    a = setup_arr("radarr", "radarr", "/data/library/movies", "radarr", "movieCategory", [2000]); add_movies(a, MOV)
    wait(lambda: sum(1 for m in a("movie") if m["hasFile"]) >= len(MOV), 420, 5, "radarr imports"); print("radarr imported", len(MOV))
# ---- Jellyfin
def jf(path, data=None, method=None, token=None, base="http://127.0.0.1:19096", raw=False):
    h = {"Authorization": 'MediaBrowser Client="lab", Device="lab", DeviceId="lab1", Version="1"' + (f', Token="{token}"' if token else "")}
    return http(base + path, data, h, method, raw=raw)
def setup_jellyfin():
    wait(lambda: jf("/System/Info/Public"), what="jellyfin")
    if not jf("/System/Info/Public").get("StartupWizardCompleted"):
        jf("/Startup/Configuration", {"UICulture": "en-US", "MetadataCountryCode": "US", "PreferredMetadataLanguage": "en"}, "POST")
        wait(lambda: jf("/Startup/User"), what="first user"); jf("/Startup/User", {"Name": "alice", "Password": PW}, "POST")
        jf("/Startup/Complete", {}, "POST")
    a = jf("/Users/AuthenticateByName", {"Username": "alice", "Pw": PW}); t = a["AccessToken"]
    if not jf("/Library/VirtualFolders", token=t):
        for n, ty in (("Movies", "movies"), ("Shows", "tvshows"), ("Music", "music")):
            p = {"Movies": "movies", "Shows": "tv", "Music": "music"}[n]
            jf(f"/Library/VirtualFolders?name={n}&collectionType={ty}&refreshLibrary=false&paths=" + u.quote("/data/library/" + p), {"LibraryOptions": {}}, "POST", t)
    if not any(x["Name"] == "bob" for x in jf("/Users", token=t)): jf("/Users/New", {"Name": "bob", "Password": PW}, "POST", t)
    if not jf("/Auth/Keys", token=t)["Items"]: jf("/Auth/Keys?app=reclaimarr", {}, "POST", t)
    key = jf("/Auth/Keys", token=t)["Items"][0]["AccessToken"]
    jf("/Library/Refresh", {}, "POST", t); save("jellyfin", kind="jellyfin", url="http://127.0.0.1:19096", apiKey=key, mappings=MAP)
def jf_watch(users=("alice", "bob"), names=(), date="20260901120000"):
    for n in users:
        a = jf("/Users/AuthenticateByName", {"Username": n, "Pw": PW}); t, uid = a["AccessToken"], a["User"]["Id"]
        for i in jf(f"/Users/{uid}/Items?Recursive=true&IncludeItemTypes=Movie,Episode", token=t)["Items"]:
            if i["Name"] in names: jf(f"/Users/{uid}/PlayedItems/{i['Id']}?datePlayed={date}", {}, "POST", t)
if __name__ == "__main__":
    c, *a = sys.argv[1:]
    if c == "up":
        for s in a: os.makedirs(f"{D}/{s}", exist_ok=True)
        dc("up", "-d", "--quiet-pull", *a)
    elif c == "setup":
        for s in a: globals()["setup_" + s]()
    elif c == "down":
        dc("down", "-v", "--remove-orphans"); import shutil
        if "--data" in a: shutil.rmtree(D)
