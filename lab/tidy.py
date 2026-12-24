"""Clears what the swap and manager tests leave behind: small downloads, their files, and an emptied Whisparr."""
import sys, os, time; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__))); import lab
q = lab.qb()
for t in q("torrents/info"):
    if "-SMALL" in t["name"]: q("torrents/delete", {"hashes": t["hash"], "deleteFiles": "true"})
for d, _, fs in os.walk(lab.D + "/media/library/tv"):
    for f in fs:
        if "-SMALL" in f and ".reclaimarr" not in d: os.remove(f"{d}/{f}")
a = lab.arr("sonarr")
for s in a("series"):
    for f in a(f"episodefile?seriesId={s['id']}"):
        if "-SMALL" in f["path"]: a(f"episodefile/{f['id']}", None, "DELETE")
    a("command", {"name": "RescanSeries", "seriesId": s["id"]})
w = lab.arr("whisparr")
if w:
    for s in w("series"):
        if not w(f"episodefile?seriesId={s['id']}"): w(f"series/{s['id']}?deleteFiles=false", None, "DELETE")
time.sleep(5); print({s["title"]: len(a(f"episodefile?seriesId={s['id']}")) for s in a("series")})
