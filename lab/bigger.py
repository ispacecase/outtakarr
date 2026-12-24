"""Gives the lab's Sonarr a bigger copy of one episode, so a smaller one can come from the news server."""
import sys, os, subprocess, time; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__))); import lab
a = lab.arr("sonarr"); d = "/data/library/tv/The Lucy Show/Season 2"; here = d.replace("/data", lab.D + "/media", 1)
big = "The.Lucy.Show.S02E01.1080p.BluRay.x264-BIG.mkv"
one = next(os.path.join(p, f) for p, _, fs in os.walk(here) for f in fs if f.endswith(".mkv") and ".reclaimarr" not in p)
if big not in one:
    # the same episode with a second, uncompressed sound track
    subprocess.run(["docker", "exec", "reclaimarr-lab-jellyfin-1", "/usr/lib/jellyfin-ffmpeg/ffmpeg", "-v", "error", "-y", "-i", one.replace(lab.D + "/media", "/data", 1), "-map", "0", "-map", "0:a:0", "-c", "copy", "-c:a:1", "pcm_s16le", "-ar:a:1", "8000", "-ac:a:1", "1", "/data/library/tv/big.mkv"], check=True)
    subprocess.run(["docker", "exec", "reclaimarr-lab-jellyfin-1", "chown", f"{os.getuid()}:{os.getgid()}", "/data/library/tv/big.mkv"], check=True); os.rename(lab.D + "/media/library/tv/big.mkv", here + "/" + big); os.remove(one)
s = next(x for x in a("series") if "Lucy" in x["title"])
a("command", {"name": "RescanSeries", "seriesId": s["id"]})
lab.wait(lambda: any(big in f["path"] for f in a(f"episodefile?seriesId={s['id']}")), 60, 2, "sonarr to see it")
print(os.path.getsize(here + "/" + big))
