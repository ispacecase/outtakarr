#!/usr/bin/env python3
"""Drives the disposable lab: `lab.py up radarr qbittorrent`, `lab.py setup radarr`, `lab.py down`.
Connection details land in lab/.data/lab.json. Every password here is a made-up lab password."""
import base64, http.cookiejar as cookies, json, os, re, shutil, subprocess, sys, time, urllib.error, urllib.parse as u, urllib.request as r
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
# ---- the other download programs: each gets its own copy of two made-up releases, already complete
TWO = ("D.O.A.1949.1080p.BluRay.x264-LAB", "Night.of.the.Living.Dead.1968.720p.WEB-DL.x264-SMALL")
def own(c):
    d = f"{D}/media/clients/{c}"; os.makedirs(d, exist_ok=True); out = []
    for n in TWO:
        if not os.path.isdir(f"{d}/{n}"): shutil.copytree(f"{D}/media/seed/{n}", f"{d}/{n}")
        out.append((n, open(f"{D}/hub/dl/{n}.torrent", "rb").read()))
    return out
def b64(b): return base64.b64encode(b).decode()
def trlike(name, port, user, kind):
    base = f"http://127.0.0.1:{port}"; auth = f"{user}:{PW}" if user else None; wait(lambda: tr("session-get", base, auth), what=name)
    for n, t in own(name): tr("torrent-add", base, auth, metainfo=b64(t), **{"download-dir": f"/data/clients/{name}", "labels": ["movies"]})
    save(name, kind=kind, url=base, username=user, password=PW if user else "", mappings=MAP)
def setup_transmission(): trlike("transmission", 19091, "lab", "transmission")
def setup_biglybt(): trlike("biglybt", 19092, "lab", "biglybt")
def rx(method, *a, url="http://127.0.0.1:19000/RPC2"):
    import xmlrpc.client as x
    return x.loads(http(url, None, raw=True) if 0 else r.urlopen(r.Request(url, x.dumps(a, method).encode(), {"Content-Type": "text/xml"}), timeout=30).read())[0][0]
def setup_rtorrent():
    import xmlrpc.client as x
    wait(lambda: rx("system.client_version"), what="rtorrent")
    for n, t in own("rtorrent"): rx("load.raw_start_verbose", "", x.Binary(t), 'd.directory.set="/downloads/clients/rtorrent"', 'd.custom1.set="movies"')
    m = [{"remote": "/downloads", "local": D + "/media"}]
    save("rtorrent", kind="rtorrent", url="http://127.0.0.1:19000/RPC2", mappings=m); save("rutorrent", kind="rutorrent", url="http://127.0.0.1:19001", mappings=m, options={"keepsData": "yes"})
def setup_deluge():
    o = r.build_opener(r.HTTPCookieProcessor(http_jar())); base = "http://127.0.0.1:19112"
    def d(m, *a):
        x = http(base + "/json", {"id": 1, "method": m, "params": list(a)}, opener=o)
        if x["error"]: raise RuntimeError(x["error"])
        return x["result"]
    wait(lambda: d("auth.login", "deluge"), what="deluge")
    if not d("web.connected"): d("web.connect", wait(lambda: d("web.get_hosts"))[0][0])
    wait(lambda: d("web.connected"))
    d("core.enable_plugin", "Label")
    have = d("core.get_torrents_status", {}, ["name"])
    for n, t in own("deluge"):
        if not any(v["name"] == n for v in have.values()):
            i = d("core.add_torrent_file", n + ".torrent", b64(t), {"download_location": "/data/clients/deluge"})
            try: d("label.add", "movies")
            except RuntimeError: pass
            d("label.set_torrent", i, "movies")
    save("deluge", kind="deluge", url=base, password="deluge", mappings=MAP)
def setup_utorrent():
    base = "http://127.0.0.1:19081/gui/"; o = r.build_opener(r.HTTPCookieProcessor(http_jar())); h = {"Authorization": "Basic " + b64(b"admin:")}
    tok = wait(lambda: re.search(r">([^<]+)</div>", http(base + "token.html", headers=h, opener=o))[1], what="utorrent")
    for n, t in own("utorrent"):
        b = b"--lab\r\nContent-Disposition: form-data; name=\"torrent_file\"; filename=\"a.torrent\"\r\nContent-Type: application/x-bittorrent\r\n\r\n" + t + b"\r\n--lab--\r\n"
        print(o.open(r.Request(base + f"?token={u.quote(tok)}&action=add-file", b, {**h, "Content-Type": "multipart/form-data; boundary=lab"}), timeout=30).read()[:200])
    save("utorrent", kind="utorrent", url="http://127.0.0.1:19081/gui/", username="admin", password="", mappings=MAP)
KID = "The.Kid.1921.1080p.WEB-DL.x264-LAB"
def setup_sabnzbd():
    ini = D + "/sabnzbd/sabnzbd.ini"; wait(lambda: "api_key" in open(ini).read(), what="sab ini"); key = re.search(r"^api_key = (\w+)", open(ini).read(), re.M)[1]; base = "http://127.0.0.1:19082"
    s = lambda **k: http(base + "/api?" + u.urlencode({"output": "json", "apikey": key, **k}))
    wait(lambda: s(mode="version"), what="sab")
    s(mode="set_config", section="servers", name="hub", host="hub", port=1119, connections=4, ssl=0, enable=1)
    for k, v in (("download_dir", "/data/usenet/sab-incomplete"), ("complete_dir", "/data/usenet/sab")): s(mode="set_config", section="misc", keyword=k, value=v)
    for c in ("movies", "tv", "radarr", "sonarr"): s(mode="set_config", section="categories", name=c, dir=c)
    s(mode="set_config", section="misc", keyword="host_whitelist", value="sabnzbd,127.0.0.1,localhost")
    if not s(mode="history")["history"]["slots"]: print(s(mode="addurl", name="http://hub:6969/dl/" + KID + ".nzb", cat="movies", nzbname=KID))
    wait(lambda: any(x["status"] == "Completed" for x in s(mode="history")["history"]["slots"]), 60, what="sab download")
    save("sabnzbd", kind="sabnzbd", url=base, apiKey=key, mappings=MAP)
def setup_nzbget():
    base = "http://127.0.0.1:19789"; h = {"Authorization": "Basic " + b64(f"lab:{PW}".encode())}
    n = lambda m, *a: http(base + "/jsonrpc", {"method": m, "params": list(a), "id": 1}, h)["result"]
    wait(lambda: n("version"), what="nzbget"); cfg = {x["Name"]: x["Value"] for x in n("loadconfig")}
    if cfg.get("Server1.Host") != "hub":
        cfg.update({"DestDir": "/data/usenet/nzbget", "InterDir": "/data/usenet/nzbget-incomplete", "Server1.Active": "yes", "Server1.Host": "hub", "Server1.Port": "1119", "Server1.Encryption": "no", "Server1.Connections": "4", "Server1.Level": "0", "Server1.Username": "", "Server1.Password": ""})
        n("saveconfig", [{"Name": k, "Value": v} for k, v in cfg.items()]); n("reload"); time.sleep(5); wait(lambda: n("version"), what="nzbget again")
    if not n("history", False): print("added", n("append", KID + ".nzb", b64(open(f"{D}/hub/dl/{KID}.nzb", "rb").read()), "movies", 0, False, False, "", 0, "SCORE", []))
    print(wait(lambda: [x["Status"] for x in n("history", False)], 60, what="nzbget download"))
    save("nzbget", kind="nzbget", url=base, username="lab", password=PW, mappings=MAP)
# ---- Arr apps
ARR = {"radarr": (19078, "v3"), "radarr4k": (19079, "v3"), "sonarr": (19089, "v3"), "lidarr": (19086, "v1"), "readarr": (19087, "v1"), "whisparr": (19069, "v3"), "whisparr3": (19071, "v3")}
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
    s.update(name=name, enable=True, **top); s.pop("presets", None)
    try: return a(res + "?forceSave=true", s)
    except RuntimeError as e: print("not added:", name, str(e)[-200:].replace("\n", " "))  # Readarr is retired and cannot sign in to new qBittorrent versions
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
def add_series(a, title, year, root="/data/library/tv", search=True):
    m = next(x for x in a("series/lookup?term=" + u.quote(title)) if x["title"] == title and x["year"] == year)
    if any(x["tvdbId"] == m["tvdbId"] for x in a("series")): return
    prof = next(p for p in a("qualityprofile") if p["name"] == "HD-1080p")["id"]
    m.update(qualityProfileId=prof, languageProfileId=1, rootFolderPath=root, monitored=True, seasonFolder=True, addOptions={"searchForMissingEpisodes": search, "monitor": "all"}); a("series", m)
def setup_sonarr():
    a = setup_arr("sonarr", "sonarr", "/data/library/tv", "sonarr", "tvCategory", [5000])
    if not any(x["name"] == "nzb" for x in a("indexer")):
        fill(a, "indexer", "Newznab", "nzb", {"baseUrl": "http://hub:6969/newznab", "apiPath": "/api", "categories": [5000]}, enableRss=True, enableAutomaticSearch=True, enableInteractiveSearch=True, protocol="usenet", priority=2)
        k = conn("sabnzbd")["apiKey"] if "sabnzbd" in json.load(open(LAB)) else ""
        if k: fill(a, "downloadclient", "Sabnzbd", "sab", {"host": "sabnzbd", "port": 8080, "apiKey": k, "tvCategory": "sonarr"}, protocol="usenet", priority=1, removeCompletedDownloads=False, removeFailedDownloads=False)
    add_series(a, "One Step Beyond", 1959); add_series(a, "The Lucy Show", 1962)
    n = lambda: sum(x["statistics"]["episodeFileCount"] for x in a("series")); wait(lambda: n() >= 7, 300, 5, "sonarr imports"); print("sonarr files", n())
def make(*parts): subprocess.run([sys.executable, HERE + "/make_media.py", *parts], check=True)
def into_qb(name, cat, lib):
    """Adds a finished release to qBittorrent and links its files into the library, as an import would."""
    dl = f"{D}/media/downloads/{cat}/{name}"
    if not os.path.isdir(dl): os.makedirs(os.path.dirname(dl), exist_ok=True); shutil.copytree(f"{D}/media/seed/{name}", dl)
    b = b"--lab\r\nContent-Disposition: form-data; name=\"torrents\"; filename=\"a.torrent\"\r\nContent-Type: application/x-bittorrent\r\n\r\n" + open(f"{D}/hub/dl/{name}.torrent", "rb").read() + b"".join(f"\r\n--lab\r\nContent-Disposition: form-data; name=\"{k}\"\r\n\r\n{v}".encode() for k, v in {"savepath": f"/data/downloads/{cat}", "category": cat}.items()) + b"\r\n--lab--\r\n"
    o = r.build_opener(r.HTTPCookieProcessor(http_jar())); B = "http://127.0.0.1:19080"; http(B + "/api/v2/auth/login", {"username": "admin", "password": PW}, {"Referer": B}, opener=o, form=True, raw=True)
    try: o.open(r.Request(B + "/api/v2/torrents/add", b, {"Referer": B, "Content-Type": "multipart/form-data; boundary=lab"})).read()
    except urllib.error.HTTPError as e:
        if e.code != 409: raise
    for q, _, fs in os.walk(dl):
        for f in fs:
            t = lib(os.path.relpath(os.path.join(q, f), dl)); t = f"{D}/media/library/{t}"; os.makedirs(os.path.dirname(t), exist_ok=True)
            if not os.path.exists(t): os.link(os.path.join(q, f), t)
def setup_lidarr():
    os.makedirs(D + "/media/library/music", exist_ok=True); a = setup_arr("lidarr", "lidarr", "/data/library/music", "lidarr", "musicCategory", [3000])
    for p in a("metadataprofile"):
        for k in ("primaryAlbumTypes", "secondaryAlbumTypes", "releaseStatuses"):
            for x in p[k]: x["allowed"] = True
        if p["name"] != "None": a(f"metadataprofile/{p['id']}", p, "PUT")
    if not a("artist"):
        m = next(x for x in a("artist/lookup?term=" + u.quote("Original Dixieland Jazz Band")) if x["foreignArtistId"].startswith("6e3d6e70"))
        m.update(qualityProfileId=1, metadataProfileId=1, rootFolderPath="/data/library/music", monitored=True, addOptions={"monitor": "all", "searchForMissingAlbums": False}); a("artist", m)
    ar = a("artist")[0]; al = wait(lambda: [x for x in a(f"album?artistId={ar['id']}") if x["statistics"]["totalTrackCount"] == 2], what="albums")[:2]; out = []
    for x in al:
        ts = wait(lambda: a(f"track?albumId={x['id']}")); rel = next(q for q in x["releases"] if q["monitored"])
        out.append({"title": x["title"], "year": x["releaseDate"][:4], "id": x["foreignAlbumId"], "release": rel["foreignReleaseId"], "artist": ar["foreignArtistId"], "tracks": [(t["title"], t["duration"]) for t in ts], "ids": [t["foreignTrackId"] for t in ts]})
    json.dump(out, open(D + "/music.json", "w")); make("music")
    into_qb("Original.Dixieland.Jazz.Band-Singles.FLAC-LAB", "lidarr", lambda f: "music/Original Dixieland Jazz Band/" + f)
    cmd(a, name="RescanFolders", folders=["/data/library/music"], filter="matched", addNewArtists=False); wait(lambda: len(a(f"trackfile?artistId={ar['id']}")) >= 4, 90, what="lidarr files"); print("lidarr files", len(a(f"trackfile?artistId={ar['id']}")))
def setup_readarr():
    os.makedirs(D + "/media/library/books", exist_ok=True); a = wait(lambda: (lambda a: a and a("system/status") and a)(arr("readarr")), what="readarr")
    c = a("config/development"); c["metadataSource"] = "https://api.bookinfo.pro"; a("config/development", c, "PUT")
    a = setup_arr("readarr", "readarr", "/data/library/books", "readarr", "musicCategory", [7000]); make("books")
    if not a("author"):
        m = next(x for x in a("author/lookup?term=" + u.quote("Mary Shelley")) if x["foreignAuthorId"] == "11139")
        m.update(qualityProfileId=1, metadataProfileId=1, rootFolderPath="/data/library/books", monitored=True, addOptions={"monitor": "none", "searchForMissingBooks": False}); a("author", m)
    wait(lambda: any(x["title"].startswith("Frankenstein") for x in a("book")), 200, 5, "readarr book")
    into_qb("Mary.Shelley-Frankenstein.EPUB.MOBI-LAB", "readarr", lambda f: "books/Mary Wollstonecraft Shelley/Frankenstein/" + f)
    aid = wait(lambda: a("author"))[0]["id"]; cmd(a, name="RescanFolders", folders=["/data/library/books"], filter="matched", addNewAuthors=False)
    print("readarr files", wait(lambda: [f["path"] for f in a(f"bookfile?authorId={aid}")], 120, what="readarr files"))
def whisparr_row(name, dbfile, sqls):
    """Whisparr gets one made-up entry written straight into its own database, so no adult catalogue is ever contacted."""
    import sqlite3
    a = setup_arr(name, name, "/data/library/" + name, name, "tvCategory" if name == "whisparr" else "movieCategory", [6000])
    if not a("series" if name == "whisparr" else "movie"):
        dc("stop", name); f = f"{D}/media/library/{name}/Lab Studio/Lab.Studio.24.01.02.Made.Up.1080p-LAB.mkv"; os.makedirs(os.path.dirname(f), exist_ok=True)
        if not os.path.exists(f): shutil.copy(f"{D}/media/seed/{TWO[1]}/{TWO[1]}.mkv", f)
        c = sqlite3.connect(f"{D}/{name}/{dbfile}"); size = os.path.getsize(f)
        for t in ("Series", "Episodes", "EpisodeFiles", "Movies", "MovieFiles", "MovieMetadata"):
            if c.execute("select 1 from sqlite_master where name=?", (t,)).fetchone(): c.execute(f"delete from {t}"); c.execute("delete from sqlite_sequence where name=?", (t,))
        for t, row in sqls(size): c.execute(f"insert into {t} ({','.join(row)}) values ({','.join('?' * len(row))})", list(row.values()))
        c.commit(); c.close(); dc("start", name); a = wait(lambda: (lambda a: a and a("system/status") and a)(arr(name)), what=name)
    print(name, [(x["title"], (x.get("statistics") or {}).get("sizeOnDisk")) for x in a("series" if name == "whisparr" else "movie")])
Q = '{"quality": 3, "revision": {"version": 1, "real": 0, "isRepack": false}}'; T0 = "2026-01-02 00:00:00Z"
def setup_whisparr():
    os.makedirs(D + "/media/library/whisparr", exist_ok=True)
    whisparr_row("whisparr", "whisparr2.db", lambda n: [
        ("Series", dict(TvdbId=999999001, Title="Lab Studio", TitleSlug="lab-studio", CleanTitle="labstudio", Status=0, Images="[]", Path="/data/library/whisparr/Lab Studio", Monitored=1, QualityProfileId=1, Runtime=30, UseSceneNumbering=0, Year=2024, Seasons='[{"seasonNumber":2024,"monitored":true}]', Ratings="{}", Genres="[]", SortTitle="lab studio", Tags="[]", Added=T0, OriginalLanguage=1, LastInfoSync="2099-01-01 00:00:00Z")),
        ("EpisodeFiles", dict(SeriesId=1, Quality=Q, Size=n, DateAdded=T0, SeasonNumber=2024, RelativePath="Lab.Studio.24.01.02.Made.Up.1080p-LAB.mkv", Languages="[1]")),
        ("Episodes", dict(Monitored=1, SeriesId=1, SeasonNumber=2024, Title="Made Up", Runtime=30, EpisodeFileId=1, AirDate="2024-01-02", AirDateUtc=T0, Ratings="{}", Images="[]", Actors="[]", TvdbId=999999002))])
def setup_whisparr3():
    os.makedirs(D + "/media/library/whisparr3", exist_ok=True)
    whisparr_row("whisparr3", "whisparr3.db", lambda n: [
        ("MovieMetadata", dict(ForeignId="lab-0001", MetadataSource=1, StashId="lab-0001", TmdbId=0, Images="[]", Genres="[]", Title="Made Up", SortTitle="made up", CleanTitle="madeup", OriginalLanguage=1, Status=3, Runtime=30, ReleaseDate="2024-01-02", Year=2024, Ratings="{}", Recommendations="[]", ItemType=1, StudioTitle="Lab Studio", LastInfoSync="2099-01-01 00:00:00Z", PerformerNames="[]", PerformerForeignIds="[]")),
        ("MovieFiles", dict(MovieId=1, Quality=Q, Size=n, DateAdded=T0, RelativePath="Lab.Studio.24.01.02.Made.Up.1080p-LAB.mkv", Languages="[1]")),
        ("Movies", dict(Path="/data/library/whisparr3/Lab Studio", Monitored=1, QualityProfileId=1, Added=T0, Tags="[]", MovieFileId=1, MovieMetadataId=1))])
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
# ---- Plex, never signed in to plex.tv: it trusts this machine
def px(path, method=None, raw=False): return http("http://127.0.0.1:19400" + path, None, {"Accept": "application/json"}, method, raw=raw)
def setup_plex():
    wait(lambda: px("/identity"), what="plex")
    have = [d["title"] for d in px("/library/sections")["MediaContainer"].get("Directory", [])]
    for n, ty, ag, sc, p in (("Movies", "movie", "tv.plex.agents.movie", "Plex Movie", "movies"), ("Shows", "show", "tv.plex.agents.series", "Plex TV Series", "tv")):
        if n not in have: wait(lambda: px("/library/sections?" + u.urlencode({"name": n, "type": ty, "agent": ag, "scanner": sc, "language": "en-US", "location": "/data/library/" + p}), "POST", True) is not None, what="plex library")
    px("/library/sections/all/refresh", raw=True)
    wait(lambda: px("/library/sections/1/all")["MediaContainer"]["size"], what="plex movies")
    save("plex", kind="plex", url="http://127.0.0.1:19400", mappings=MAP)
def plex_watch(*names):
    for t in (1, 4):
        for s in px("/library/sections")["MediaContainer"]["Directory"]:
            for m in px(f"/library/sections/{s['key']}/all?type={t}")["MediaContainer"].get("Metadata", []):
                if m["title"] in names: px(f"/:/scrobble?key={m['ratingKey']}&identifier=com.plexapp.plugins.library", raw=True)
# ---- Emby
def em(path, data=None, method=None, token=None):
    return http("http://127.0.0.1:19097" + path, data, {"X-Emby-Authorization": 'Emby Client="lab", Device="lab", DeviceId="lab1", Version="1"', **({"X-Emby-Token": token} if token else {})}, method)
def setup_emby():
    wait(lambda: em("/System/Info/Public"), what="emby")
    if not em("/System/Info/Public").get("StartupWizardCompleted", False):
        try:
            em("/Startup/Configuration", {"UICulture": "en-US", "MetadataCountryCode": "US", "PreferredMetadataLanguage": "en"}, "POST")
            em("/Startup/User"); em("/Startup/User", {"Name": "alice", "Password": PW}, "POST"); em("/Startup/Complete", {}, "POST")
        except RuntimeError as e: print("emby wizard:", str(e)[:200])
    a = em("/Users/AuthenticateByName", {"Username": "alice", "Pw": PW}); t = a["AccessToken"]
    if not em("/Library/VirtualFolders", token=t):
        for n, ty, p in (("Movies", "movies", "movies"), ("Shows", "tvshows", "tv")):
            em("/Library/VirtualFolders", {"Name": n, "CollectionType": ty, "RefreshLibrary": False, "Paths": ["/data/library/" + p], "LibraryOptions": {"PathInfos": [{"Path": "/data/library/" + p}]}}, "POST", t)
    if not any(x["Name"] == "bob" for x in em("/Users/Query", token=t)["Items"]): em("/Users/New", {"Name": "bob"}, "POST", t)
    if not em("/Auth/Keys", token=t)["Items"]: em("/Auth/Keys?App=reclaimarr", {}, "POST", t)
    key = em("/Auth/Keys", token=t)["Items"][0]["AccessToken"]
    em("/Library/Refresh", {}, "POST", t); save("emby", kind="emby", url="http://127.0.0.1:19097", apiKey=key, mappings=MAP)
    uid = a["User"]["Id"]; ms = wait(lambda: em(f"/Users/{uid}/Items?Recursive=true&IncludeItemTypes=Movie", token=t)["Items"], what="emby movies")
    em(f"/Users/{uid}/PlayedItems/{ms[0]['Id']}?DatePlayed=20261101120000", {}, "POST", t); em(f"/Users/{uid}/FavoriteItems/{ms[-1]['Id']}", {}, "POST", t)
# ---- Seerr and the two it grew from
def seerrlike(name, port, server="jellyfin", kind=2):
    base = f"http://127.0.0.1:{port}/api/v1"; o = r.build_opener(r.HTTPCookieProcessor(http_jar()))
    wait(lambda: http(base + "/status"), what=name)
    if not http(base + "/settings/public")["initialized"]:
        http(base + "/auth/jellyfin", {"username": "alice", "password": PW, "hostname": server, "port": 8096, "useSsl": False, "urlBase": "", "email": "alice@example.test", "serverType": kind}, opener=o)
        http(base + "/settings/initialize", {}, opener=o)
    else: http(base + "/auth/jellyfin", {"username": "alice", "password": PW}, opener=o)
    key = http(base + "/settings/main", opener=o)["apiKey"]; h = {"X-Api-Key": key}
    jfu = [x["id"] for x in http(base + "/settings/jellyfin/users", headers=h)]
    if len(http(base + "/user?take=50", headers=h)["results"]) < 2: http(base + "/user/import-from-jellyfin", {"jellyfinUserIds": jfu}, h)
    ask(base, h); save(name, kind=name, url=f"http://127.0.0.1:{port}", apiKey=key)
def ask(base, h):
    bob = [x for x in http(base + "/user?take=50", headers=h)["results"] if x["id"] != 1]
    want = [{"mediaType": "movie", "mediaId": m["tmdbId"], "is4k": i == 2, **({"userId": bob[0]["id"]} if bob and i == 1 else {})} for i, m in enumerate(http("http://127.0.0.1:19078/api/v3/movie", headers={"X-Api-Key": conn("radarr")["apiKey"]})[:3])]
    want += [{"mediaType": "tv", "mediaId": s["tmdbId"], "tvdbId": s["tvdbId"], "seasons": [1]} for s in http("http://127.0.0.1:19089/api/v3/series", headers={"X-Api-Key": conn("sonarr")["apiKey"]})[:1]]
    for w in want:
        try: http(base + "/request", w, h)
        except RuntimeError as e:
            if "-> 409" not in str(e): raise
def setup_seerr(): seerrlike("seerr", 19055)
def setup_jellyseerr(): seerrlike("jellyseerr", 19056, "emby", 3) # the old one cannot talk to a current Jellyfin
def setup_overseerr():
    # Its first setup only accepts a plex.tv account, so the lab writes the two made-up people into its database itself.
    import sqlite3
    base = "http://127.0.0.1:19057/api/v1"; wait(lambda: http(base + "/status"), what="overseerr"); f = D + "/overseerr/settings.json"
    c = json.load(open(f))
    if not c["public"]["initialized"]:
        dc("stop", "overseerr"); c = json.load(open(f)); c["public"]["initialized"] = True; json.dump(c, open(f, "w"))
        q = sqlite3.connect(D + "/overseerr/db/db.sqlite3")
        q.execute("insert into user(id,email,plexUsername,plexId,permissions,avatar,userType) values(1,'olive@example.test','olive',90001,2,'',1)")
        q.execute("insert into user(id,email,plexUsername,plexId,permissions,avatar,userType) values(2,'bob@example.test','bob',90002,32,'',1)"); q.commit(); q.close()
        dc("start", "overseerr"); wait(lambda: http(base + "/status"), what="overseerr")
    h = {"X-Api-Key": c["main"]["apiKey"]}; ask(base, h); save("overseerr", kind="overseerr", url="http://127.0.0.1:19057", apiKey=c["main"]["apiKey"])
# ---- history keepers
def setup_tautulli():
    # Recording needs a plex.tv account, so the lab tells it which server it is about and writes viewings itself.
    import sqlite3
    f = D + "/tautulli/config.ini"; wait(lambda: os.path.exists(f) and os.path.exists(D + "/tautulli/tautulli.db"), what="tautulli")
    mid = px("/identity")["MediaContainer"]["machineIdentifier"]; dc("stop", "tautulli"); s = open(f).read()
    for k, v in (("first_run_complete", "1"), ("pms_identifier", mid), ("pms_ip", "plex"), ("api_enabled", "1")): s = re.sub(rf"(?m)^{k} = .*$", f"{k} = {v}", s)
    open(f, "w").write(s); key = re.search(r"(?m)^api_key = (\S+)", s)[1]; q = sqlite3.connect(D + "/tautulli/tautulli.db")
    if not q.execute("select count(*) from session_history").fetchone()[0]:
        q.execute("insert or ignore into users(user_id,username,friendly_name,is_admin,is_active) values(90001,'olive','olive',1,1)"); q.execute("insert or ignore into users(user_id,username,friendly_name,is_admin,is_active) values(90002,'bob','bob',0,1)")
        ms = px("/library/sections/1/all")["MediaContainer"]["Metadata"]
        for n, (m, who, pct) in enumerate(((ms[0], 90001, 97), (ms[0], 90002, 40), (ms[1], 90002, 100))):
            b = 1789000000 + n * 86400; d = m.get("duration", 60000)
            q.execute("insert into session_history(id,reference_id,started,stopped,rating_key,user_id,user,media_type,view_offset,section_id) values(?,?,?,?,?,?,?,?,?,1)", (n + 1, n + 1, b, b + 60, m["ratingKey"], who, "x", "movie", int(d * pct / 100)))
            q.execute("insert into session_history_metadata(id,rating_key,title,full_title,media_type,duration,year) values(?,?,?,?,'movie',?,?)", (n + 1, m["ratingKey"], m["title"], m["title"], d, m.get("year")))
            q.execute("insert into session_history_media_info(id,rating_key) values(?,?)", (n + 1, m["ratingKey"]))
        q.commit()
    q.close(); dc("start", "tautulli"); url = "http://127.0.0.1:19181"
    wait(lambda: http(url + f"/api/v2?cmd=get_tautulli_info&apikey={key}"), what="tautulli"); save("tautulli", kind="tautulli", url=url, apiKey=key)
def setup_jellystat():
    url = "http://127.0.0.1:19030"; wait(lambda: http(url + "/auth/isConfigured")["state"] is not None, what="jellystat")
    if http(url + "/auth/isConfigured")["state"] < 2:
        http(url + "/auth/createuser", {"username": "lab", "password": PW}); http(url + "/auth/configSetup", {"JF_HOST": "http://jellyfin:8096", "JF_API_KEY": conn("jellyfin")["apiKey"]})
    t = {"Authorization": "Bearer " + http(url + "/auth/login", {"username": "lab", "password": PW})["token"]}
    ks = http(url + "/api/keys", headers=t) or http(url + "/api/keys", {"name": "reclaimarr"}, t); key = ks[0]["key"]
    jf_play("bob", 0, .95); jf_play("alice", 1, .3); save("jellystat", kind="jellystat", url=url, apiKey=key)
    print("viewings:", len(wait(lambda: http(url + "/api/getHistory", headers={"x-api-token": key})["results"], what="jellystat history")))
def jf_play(name, nth, part, secs=20):
    a = jf("/Users/AuthenticateByName", {"Username": name, "Pw": PW}); t, uid = a["AccessToken"], a["User"]["Id"]
    m = jf(f"/Users/{uid}/Items?Recursive=true&IncludeItemTypes=Movie&SortBy=SortName", token=t)["Items"][nth]; at = int(m["RunTimeTicks"] * part)
    x = {"ItemId": m["Id"], "PlaySessionId": "lab" + name, "CanSeek": True, "PlayMethod": "DirectPlay", "PositionTicks": 0}
    jf("/Sessions/Playing", x, "POST", t); x["PositionTicks"] = at
    for _ in range(secs // 4): time.sleep(4); jf("/Sessions/Playing/Progress", x, "POST", t)
    jf("/Sessions/Playing/Stopped", x, "POST", t)
if __name__ == "__main__":
    c, *a = sys.argv[1:]
    if c == "up":
        for s in a: os.makedirs(f"{D}/{s}", exist_ok=True)
        dc("up", "-d", "--quiet-pull", *a)
    elif c == "setup":
        for s in a: globals()["setup_" + s]()
    elif c == "down":
        dc("down", "-v", "--remove-orphans")
        if "--data" in a:  # some containers write as a user of their own, so a container removes it too
            subprocess.run(["docker", "run", "--rm", "--network", "none", "-v", f"{D}:/d", "python:3.13-alpine", "find", "/d", "-mindepth", "1", "-delete"], check=True); os.rmdir(D)
