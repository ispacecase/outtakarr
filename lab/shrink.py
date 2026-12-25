"""Makes films you already have smaller, with the real programs around them: qBittorrent, Radarr and Jellyfin. The two films
are public domain (python3 lab/shelves.py), blown up here to the size a careless release would have.
    python3 lab/shrink.py up       start everything and let Radarr fetch them, through a real download
    python3 lab/shrink.py prove    then: wait for seeding, pause, make, check, put back, a batch, and for good"""
import json, os, pathlib, shutil, subprocess, sys, time
sys.path.insert(0, str(pathlib.Path(__file__).parent)); import lab
D = lab.D; ROOT = pathlib.Path(__file__).resolve().parent.parent; FILMS = ROOT / ".cache/shelves/movies"
TWO = {"One Week": (1920, 1340, "9M"), "Sherlock Jr.": (1924, 2674, "6M")}
rel = lambda t: f"{t.replace('.', '').replace(' ', '.')}.{TWO[t][0]}.1080p.BluRay.x264-HEAVY"
def up():
    lab.make()  # the folders, and an index to add to
    sys.argv = ["x"]; import make_media as m; m.index = json.load(open(D + "/hub/index.json"))
    for t, (y, secs, rate) in TWO.items():
        n = rel(t); p = f"{D}/media/seed/{n}/{n}.mkv"; os.makedirs(os.path.dirname(p), exist_ok=True)
        if not os.path.exists(p):
            srt = p[:-4] + ".tmp.srt"; open(srt, "w").write("".join(f"{i+1}\n00:{i:02d}:05,000 --> 00:{i:02d}:09,000\nCard number {i+1}\n\n" for i in range(secs // 60)))
            src = next((FILMS / f"{t} ({y})").iterdir()); print("blowing up", t, flush=True)
            subprocess.run(["ffmpeg", "-v", "error", "-y", "-i", src, "-i", srt, "-map", "0:v", "-map", "0:a", "-map", "0:a", "-map", "1:s", "-vf", "scale=1440:1080,setsar=1,noise=alls=6:allf=t", "-r", "25", "-c:v", "libx264", "-preset", "ultrafast", "-b:v", rate, "-maxrate", rate, "-bufsize", "20M", "-c:a", "aac", "-b:a", "192k", "-metadata:s:a:0", "language=eng", "-metadata:s:a:1", "language=spa", "-metadata:s:s:0", "language=eng", "-c:s", "srt", p + ".part.mkv"], check=True); os.rename(p + ".part.mkv", p); os.remove(srt)
        m.torrent(n, 2000)
    seen = {r["file"]: r for r in m.index}; json.dump(list(seen.values()), open(D + "/hub/index.json", "w"), indent=1)
    S = ["hub", "seeder", "qbittorrent", "radarr", "jellyfin"]
    for s in S: os.makedirs(f"{D}/{s}", exist_ok=True)
    lab.dc("up", "-d", "--quiet-pull", *S); lab.setup_seeder(); lab.setup_qbittorrent()
    a = lab.setup_arr("radarr", "radarr", "/data/library/movies", "radarr", "movieCategory", [2000]); lab.add_movies(a, [(t, y) for t, (y, *_) in TWO.items()])
    lab.wait(lambda: sum(1 for m in a("movie") if m["hasFile"]) >= 2, 420, 5, "radarr imports"); lab.setup_jellyfin(); print("Up.")
def mend():
    a = lab.arr("radarr"); shutil.rmtree(D + "/media/library/.outtakarr-recycle", ignore_errors=True); shutil.rmtree(D + "/media/downloads/.outtakarr-recycle", ignore_errors=True)
    q = lab.qb(); q("torrents/delete", {"hashes": "all", "deleteFiles": "true"}, raw=True); time.sleep(3)
    for n in map(rel, TWO): shutil.rmtree(f"{D}/media/downloads/{n}", ignore_errors=True)
    for m in a("movie"):
        t = m["title"]; n = rel(t)
        for old in pathlib.Path(D, "media/library/movies", f"{t} ({TWO[t][0]})").glob("*.mkv"): old.unlink()
        lab.into_qb(n, "radarr", lambda f, t=t: f"movies/{t} ({TWO[t][0]})/{f}"); m["monitored"] = True; a(f"movie/{m['id']}", m, "PUT"); lab.cmd(a, name="RescanMovie", movieId=m["id"])
    token = lab.conn("jellyfin")["apiKey"]; lab.jf("/Library/Refresh", {}, "POST", token); time.sleep(8); print("As it was.")
def prove():
    mend(); import two; bad = two.bad; check = two.check; L = f"{D}/media"
    files = lambda t: sorted(p for p in pathlib.Path(L, "library/movies").rglob("*.mkv") if t.split()[0] in str(p)); size = lambda t: sum(p.stat().st_size for p in files(t))
    tracks = lambda p: subprocess.run(["ffprobe", "-v", "error", "-show_entries", "stream=codec_type,codec_name:stream_tags=language:format=duration", "-of", "csv=p=0", str(p)], capture_output=True, text=True).stdout.split()
    radarr = lab.arr("radarr"); movie = lambda t: next(m for m in radarr("movie") if m["title"] == t); torrents = lambda: [x["name"] for x in lab.qb()("torrents/info")]
    c = two.Copy("home", 18791, "vera")
    def settings(seed): x = c("settings", {**c("settings")["settings"], "roots": [{"path": L + "/library", "purpose": "library", "label": "Library"}, {"path": L + "/downloads", "purpose": "download", "label": "Downloads"}], "setupDone": True, "seeding": seed}); assert "error" not in x, x
    def ended(t, want, secs=1500):
        last = ""; end = time.time() + secs
        while time.time() < end:
            x = next((i for i in c("press")["items"] if i["name"] == t), None)
            now = f"{x['state']} {x.get('doing', '')} {x['share']:.0%} {x.get('note', '')}" if x else "over"
            if now.split("%")[0][:-2] != last.split("%")[0][:-2]: print("     ", t, now, flush=True)
            last = now
            if (x["state"] if x else "over") in want: return x
            if x and x["state"] in ("stuck", "worse"): return x
            time.sleep(1)
        return x
    try:
        settings([{"tracker": "", "minRatio": 5}])
        for n in ("qbittorrent", "radarr", "jellyfin"):
            k = lab.conn(n); x = c("conn", {"Kind": n, "URL": k["url"], "Secret": {i: k[i] for i in ("password", "apiKey") if i in k}, "User": k.get("username", ""), "Mappings": k["mappings"]}); check(n + " connects", "error" not in x, x.get("error", ""))
        c("sync", {}); time.sleep(5); c("sync", {}); rows = {x["title"]: x["key"] for x in c("rows", {"level": "title", "limit": 50})["rows"]}; print("  ", list(rows), torrents())
        st = c("press/studio"); print("   this machine:", {k: (v["ready"], v.get("with"), v.get("card")) for k, v in st.items()}); t = "One Week"; was = size(t); ino = files(t)[0].stat().st_ino; free = lambda: shutil.disk_usage(L).free
        ask = lambda ts, **k: c("preview/press", {"Rows": [rows[x] for x in ts], "Level": "same", **k})
        p = ask([t]); check("it can be looked over", "id" in p and not p.get("blocks"), p.get("error") or p.get("blocks")); f = p["press"][0]; check("the wait for seeding is said", bool(f.get("waits")), f.get("waits")); print("   guess:", f["alloc"] >> 20, "to", f["likely"] >> 20, "MB")
        a = time.time(); y = c("press/try", {"Row": f["row"], "Level": "same"}); check("a few seconds are made for real", "size" in y and not y.get("refuse"), y if "size" not in y else y.get("refuse", "")); print(f"   tried in {time.time()-a:.0f} s: {y['size'] >> 20} MB, {y['secs']:.0f} s, alike {y['like']:.3f}, {y['with']}; pictures {bool(y.get('before'))} {bool(y.get('after'))}; loses {y.get('loses')}")
        p = ask([t]); [print("     ", s["text"]) for s in p["steps"]]
        x = c("press/begin", {"Plan": p["id"]}); check("a yes lines it up", isinstance(x, list), x); time.sleep(8); x = c("press")["items"][0]; check("it waits for the seeding, and says so", x["state"] == "seeding" and x["note"], x.get("note")); check("the torrent is still shared", rel(t) in torrents())
        c("press/off", {"ID": x["id"]}); check("calling it off leaves everything", size(t) == was and not c("press")["items"])
        settings([{"tracker": "", "none": True}]); time.sleep(2); p = ask([t]); check("without that rule nothing waits", not p["press"][0].get("waits"), p["press"][0].get("waits")); c("press/begin", {"Plan": p["id"]}); ended(t, ["working"]); time.sleep(6)
        c("press/pause", {"On": True}); time.sleep(5); s1 = c("press")["items"][0]["share"]; time.sleep(5); x = c("press")["items"][0]; check("paused means paused", x["paused"] and x["share"] == s1, (s1, x["share"])); check("and it is still the old file", files(t)[0].stat().st_ino == ino)
        c("press/pause", {"On": False}); time.sleep(3); x = ended(t, ["working"]); c("press/off", {"ID": x["id"]}); time.sleep(2); left = [p for p in pathlib.Path(L).rglob("*") if ".outtakarr" in str(p) and p.is_file() and p.stat().st_size > 1e6]; check("calling it off halfway leaves nothing behind", not left and size(t) == was, left)
        p = ask([t]); c("press/begin", {"Plan": p["id"]}); before = tracks(files(t)[0]); a = time.time(); x = ended(t, ["ready"]); print(f"   made in {time.time()-a:.0f} s:", x and x.get("note")); check("it took its place", x and x["state"] == "ready", x)
        now = files(t); check("smaller", size(t) < was * .7 and len(now) == 1, (was >> 20, size(t) >> 20)); after = tracks(now[0]); print("   tracks:", before, after); check("both sound tracks and the subtitle are there", [z.split(",", 1)[1] for z in after if z.count(",")] == [z.split(",", 1)[1] for z in before if z.count(",")]); check("just as long", abs(float(before[-1]) - float(after[-1])) < 1)
        m = movie(t); check("Radarr has the new one", m.get("movieFile", {}).get("size") == size(t), m.get("movieFile", {}).get("size")); check("and stopped watching for a bigger one", not m["monitored"]); check("the torrent is gone", rel(t) not in torrents(), torrents())
        jf = lambda t: [i["MediaSources"][0]["Size"] for i in lab.jf("/Items?Recursive=true&IncludeItemTypes=Movie&Fields=MediaSources", token=lab.conn("jellyfin")["apiKey"])["Items"] if i["Name"] == t]; check("Jellyfin has the new one, once", jf(t) == [size(t)], jf(t))
        op = x["op"]; p = c("preview/bin", {"kind": "restore", "op": op, "jobs": "remove", "manager": "remove"}); check("the way back can be looked over", not p.get("blocks"), p.get("blocks")); x = c("run", {"plan": p["id"]}); [print("     ", s["text"]) for s in p["steps"]]
        for _ in range(90):
            if c("op?id=" + x["id"])["state"] != "running": break
            time.sleep(1)
        o = c("op?id=" + x["id"]); check("and the original is back", o["state"] == "done" and size(t) == was, (o["state"], [s["note"] for s in o["steps"] if s.get("note")])); check("with its torrent", rel(t) in torrents()); time.sleep(5); m = movie(t); check("and Radarr knows", m.get("movieFile", {}).get("size") == was and m["monitored"], (m.get("movieFile", {}).get("size"), m["monitored"]))
        c("sync", {}); time.sleep(20); both = list(TWO); all0 = sum(map(size, both)); f0 = free(); p = ask(both, Forever=True); check("both at once, for good", not p.get("blocks"), p.get("blocks")); print("   promise:", p["totals"], [(z["name"], z.get("logical")) for z in p["pools"]]); c("press/begin", {"Plan": p["id"]})
        for t in both: x = ended(t, ["over"], 2400); check(t + " is done", x is None, x)
        all1 = sum(map(size, both)); print(f"   {all0 >> 20} MB became {all1 >> 20} MB; the drive has {(free() - f0) >> 20} MB more"); check("and the space is really back", free() - f0 > (all0 - all1) * .85); check("nothing is shared any more", not [n for n in torrents() if "HEAVY" in n]); time.sleep(70); check("Radarr did not fetch them again", not [n for n in torrents() if "HEAVY" in n] and all(movie(t)["hasFile"] for t in both))
    finally:
        c.stop(); print(open(c.dir + "/log").read()[-900:]); shutil.rmtree(two.S)
    print("All right." if not bad else f"{len(bad)} wrong: {bad}")
if __name__ == "__main__": {"up": up, "prove": prove}[sys.argv[1]]()
