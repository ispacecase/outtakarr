"""Puts the movie lab back to its starting point between test runs."""
import sys, os, time; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__))); import lab, shutil
for n in ("radarr", "radarr4k", "sonarr", "lidarr", "readarr", "whisparr", "whisparr3"):
    try: a = lab.arr(n)
    except Exception: continue
    try:
        x = {"radarr": "exclusions", "whisparr3": "exclusions", "radarr4k": "exclusions"}.get(n, "importlistexclusion")
        for e in a(x): a(f"{x}/{e['id']}", None, "DELETE")
    except Exception as e: print(n, e)
for d, _, _ in os.walk(lab.D + "/media"):
    if d.endswith("/.reclaimarr-recycle"): shutil.rmtree(d)
a, q = lab.arr("radarr"), lab.qb()
want = {t for t, _ in lab.MOV}
jobs = {t["name"] for t in q("torrents/info?category=radarr")}
for m in a("movie"):
    f = (m.get("movieFile") or {}).get("path", ""); name = os.path.splitext(os.path.basename(f))[0]
    small = "-SMALL" in f or bool(f) and name not in jobs  # or its download went to another program
    if small and "-SMALL" not in f: shutil.rmtree(f"{lab.D}/media/downloads/{name}", ignore_errors=True)
    if small: shutil.rmtree(m["path"].replace("/data", lab.D + "/media", 1), ignore_errors=True)
    if m["title"] in want and (small or not m["hasFile"]): a(f"movie/{m['id']}?deleteFiles=false", None, "DELETE")
# a job left without its library copy is fetched again from scratch, like a real download
have = " ".join(os.path.basename(f) for d, _, fs in os.walk(lab.D + "/media/library") for f in fs)
for t in q("torrents/info?category=radarr"):
    if t["name"] not in have or "-SMALL" in t["name"]: q("torrents/delete", {"hashes": t["hash"], "deleteFiles": "true"})
time.sleep(1); lab.setup_radarr()
names = {"Night of the Living Dead", "Charade", "His Girl Friday"}
k = lab.conn("jellyfin")["apiKey"]; lab.jf("/Library/Refresh", {}, "POST", k)
def ready():
    u = lab.jf("/Users", token=k)[0]["Id"]; i = lab.jf(f"/Items?userId={u}&recursive=true&includeItemTypes=Movie&fields=Path", token=k)["Items"]
    return want <= {x["Name"] for x in i if os.path.exists(x["Path"].replace("/data", lab.D + "/media", 1))}
lab.wait(ready, 120, 3, "jellyfin to notice"); lab.jf_watch(names=names); lab.jf_watch(users=("alice",), names=("Detour",)); print("refilled")
