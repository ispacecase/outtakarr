"""Makes the lab's made-up media: test-pattern video and noise audio under real public-domain titles, so the
managers can find metadata. Also writes .torrent and .nzb files for the stand-in indexer."""
import hashlib, json, os, shutil, subprocess, sys, xml.sax.saxutils as xs
D = os.environ.get("LAB_DATA") or os.path.join(os.path.dirname(os.path.abspath(__file__)), ".data")
FF = ["ffmpeg"] if shutil.which("ffmpeg") else ["docker", "run", "--rm", "--network", "none", "-u", f"{os.getuid()}:{os.getgid()}", "-v", f"{D}:{D}", "--entrypoint", "/usr/lib/jellyfin-ffmpeg/ffmpeg", "lscr.io/linuxserver/jellyfin:latest"]
SEED, HUB = D + "/media/seed", D + "/hub"
for p in (SEED, HUB + "/dl", HUB + "/nzb", D + "/media/downloads", D + "/media/usenet", *(f"{D}/media/library/{x}" for x in ("movies", "tv", "music", "books"))): os.makedirs(p, exist_ok=True)
from importlib.machinery import SourceFileLoader
def benc(o):
    if isinstance(o, int): return b"i%de" % o
    if isinstance(o, bytes): return b"%d:%s" % (len(o), o)
    if isinstance(o, str): return benc(o.encode())
    if isinstance(o, list): return b"l" + b"".join(map(benc, o)) + b"e"
    return b"d" + b"".join(benc(k) + benc(o[k]) for k in sorted(o)) + b"e"
def video(path, minutes, h=720, langs=("eng",), kbps=32):
    if os.path.exists(path): return
    os.makedirs(os.path.dirname(path), exist_ok=True); w = h * 16 // 9
    seed = int(hashlib.md5(path.encode()).hexdigest()[:6], 16)
    cmd = [*FF, "-v", "error", "-y", "-f", "lavfi", "-i", f"color=c=0x{seed:06x}:s={w}x{h}:r=1:d={minutes*60}"]
    for i, _ in enumerate(langs): cmd += ["-f", "lavfi", "-i", f"anoisesrc=d={minutes*60}:seed={seed+i}:r=16000:a=0.05"]
    cmd += ["-map", "0:v"] + sum((["-map", f"{i+1}:a"] for i in range(len(langs))), [])
    for i, l in enumerate(langs): cmd += [f"-metadata:s:a:{i}", f"language={l}"]
    subprocess.run(cmd + ["-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", "-b:a", f"{kbps}k", path], check=True)
def audio(path, secs, **tags):
    if os.path.exists(path): return
    os.makedirs(os.path.dirname(path), exist_ok=True)
    seed = int(hashlib.md5(path.encode()).hexdigest()[:6], 16)
    t = sum((["-metadata", f"{k}={v}"] for k, v in tags.items()), [])
    subprocess.run([*FF, "-v", "error", "-y", "-f", "lavfi", "-i", f"anoisesrc=d={secs}:seed={seed}:a=0.05", *t, path], check=True)
index = []
def files_of(name):
    p = f"{SEED}/{name}"
    if os.path.isfile(p): return [(p, [os.path.basename(p)])]
    return [(os.path.join(r, f), os.path.relpath(os.path.join(r, f), p).split("/")) for r, d, fs in sorted(os.walk(p)) for f in sorted(fs)]
def torrent(name, cat, source="", out=None, announce="http://hub:6969/PASSKEYfake0123456789abcdef/announce"):
    pl, buf, pieces, fs = 262144, b"", b"", files_of(name)
    for p, _ in fs:
        with open(p, "rb") as f:
            while c := f.read(pl - len(buf)):
                buf += c
                if len(buf) == pl: pieces += hashlib.sha1(buf).digest(); buf = b""
    if buf: pieces += hashlib.sha1(buf).digest()
    info = {"name": name, "piece length": pl, "pieces": pieces, "private": 1}
    if source: info["source"] = source
    if os.path.isfile(f"{SEED}/{name}"): info["length"] = os.path.getsize(f"{SEED}/{name}")
    else: info["files"] = [{"length": os.path.getsize(p), "path": r} for p, r in fs]
    fn = (out or name) + ".torrent"
    open(f"{HUB}/dl/{fn}", "wb").write(benc({"announce": announce, "info": info}))
    h = hashlib.sha1(benc(info)).hexdigest()
    index.append({"kind": "torrent", "title": name.rsplit(".mkv", 1)[0], "file": fn, "cat": cat, "size": sum(os.path.getsize(p) for p, _ in fs), "hash": h, "cross": bool(source)})
    return h
def nzb(name, cat):
    segs = ""
    for p, r in files_of(name):
        fn = r[-1].replace(" ", "_"); dst = f"{HUB}/nzb/{fn}"
        if not os.path.exists(dst): os.link(p, dst) if os.stat(p).st_dev == os.stat(HUB).st_dev else None
        size = os.path.getsize(p); n = (size + 499999) // 500000
        segs += f'<file poster="lab" date="1700000000" subject="{xs.escape(name)} [1/1] - &quot;{xs.escape(fn)}&quot; yEnc (1/{n})"><groups><group>lab</group></groups><segments>' + "".join(f'<segment bytes="{min(500000,size-i*500000)}" number="{i+1}">{xs.escape(fn)}.{i*500000}.500000@lab</segment>' for i in range(n)) + "</segments></file>"
    open(f"{HUB}/dl/{name}.nzb", "w").write(f'<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE nzb PUBLIC "-//newzBin//DTD NZB 1.1//EN" "http://www.newzbin.com/DTD/nzb/nzb-1.1.dtd"><nzb xmlns="http://www.newzbin.com/DTD/2003/nzb">{segs}</nzb>')
    index.append({"kind": "nzb", "title": name, "file": name + ".nzb", "cat": cat, "size": sum(os.path.getsize(p) for p, _ in files_of(name))})
MOVIES = {"Night.of.the.Living.Dead.1968": 96, "His.Girl.Friday.1940": 92, "Charade.1963": 113, "Detour.1945": 68, "The.General.1926": 79, "Nosferatu.1922": 95, "D.O.A.1949": 83}
def movies():
    for m, mins in MOVIES.items():
        n = f"{m}.1080p.BluRay.x264-LAB"
        video(f"{SEED}/{n}/{n}.mkv", mins, 1080, ("eng", "spa") if "Charade" in m else ("eng",))
        torrent(n, 2000)
        if "Charade" in m or "Detour" in m: torrent(n, 2000, source="OTHER", out=n + ".cross", announce="http://hub:6969/PASSKEYother999/announce"); index[-1]["cat"] = 8000
    n = "Night.of.the.Living.Dead.1968.720p.WEB-DL.x264-SMALL"; video(f"{SEED}/{n}/{n}.mkv", 96, 720, kbps=16); torrent(n, 2000)
def tv():
    for show, s, eps, mins in (("One.Step.Beyond", 1, 4, 25), ("The.Lucy.Show", 1, 2, 25)):
        n = f"{show}.S{s:02d}.1080p.WEB-DL.x264-LAB"
        for e in range(1, eps + 1): video(f"{SEED}/{n}/{show}.S{s:02d}E{e:02d}.1080p.WEB-DL.x264-LAB.mkv", mins, 1080)
        torrent(n, 5000)
    n = "The.Lucy.Show.S01.720p.WEB-DL.x264-SMALL"
    for e in (1, 2): video(f"{SEED}/{n}/The.Lucy.Show.S01E{e:02d}.720p.WEB-DL.x264-SMALL.mkv", 25, 720, kbps=16)
    torrent(n, 5000)
    n = "One.Step.Beyond.S02E01E02.1080p.WEB-DL.x264-LAB"; video(f"{SEED}/{n}/{n}.mkv", 50, 1080); torrent(n, 5000)
    n = "The.Lucy.Show.S02E01.1080p.WEB-DL.x264-LAB"; video(f"{SEED}/{n}/{n}.mkv", 25, 1080); nzb(n, 5000)
def usenet():
    for m in ("The.Kid.1921", "Safety.Last.1923"):
        n = f"{m}.1080p.WEB-DL.x264-LAB"; video(f"{SEED}/{n}/{n}.mkv", 60, 1080); nzb(n, 2000)
ODJB = "Original Dixieland Jazz Band"
def music():
    n = "Original.Dixieland.Jazz.Band-Singles.FLAC-LAB"; alb = json.load(open(D + "/music.json"))
    for a in alb:
        for i, (t, ms) in enumerate(a["tracks"]): audio(f"{SEED}/{n}/{a['title'].replace('/', '+')}/{i+1:02d} {t.replace('/', '+')}.flac", ms // 1000 or 170, title=t, artist=ODJB, album_artist=ODJB, album=a["title"], track=f"{i+1}/{len(a['tracks'])}", date=a["year"], MUSICBRAINZ_ALBUMID=a["release"], MUSICBRAINZ_RELEASEGROUPID=a["id"], MUSICBRAINZ_ARTISTID=a["artist"], MUSICBRAINZ_ALBUMARTISTID=a["artist"], MUSICBRAINZ_RELEASETRACKID=a["ids"][i])
    torrent(n, 3000)
def books():
    import zipfile
    n = "Mary.Shelley-Frankenstein.EPUB.MOBI-LAB"; d = f"{SEED}/{n}"; os.makedirs(d, exist_ok=True); p = d + "/Mary Shelley - Frankenstein.epub"
    if not os.path.exists(p):
        with zipfile.ZipFile(p, "w") as z:
            z.writestr("mimetype", "application/epub+zip"); z.writestr("META-INF/container.xml", '<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="c.opf" media-type="application/oebps-package+xml"/></rootfiles></container>')
            z.writestr("c.opf", '<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="2.0" unique-identifier="i"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf"><dc:title>Frankenstein</dc:title><dc:creator opf:role="aut">Mary Wollstonecraft Shelley</dc:creator><dc:language>en</dc:language><dc:identifier id="i">lab</dc:identifier></metadata><manifest><item id="a" href="a.html" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/></spine></package>')
            z.writestr("a.html", "<html><body>made up</body></html>"); z.writestr("pad", os.urandom(3 << 20))
        open(d + "/Mary Shelley - Frankenstein.mobi", "wb").write(b"made up" + os.urandom(2 << 20))
    torrent(n, 7000)
if __name__ == "__main__":
    if os.path.exists(HUB + "/index.json"): index = [r for r in json.load(open(HUB + "/index.json"))]
    for part in sys.argv[1:] or ["movies"]: globals()[part]()
    seen = {}; [seen.__setitem__(r["file"], r) for r in index]
    json.dump(list(seen.values()), open(HUB + "/index.json", "w"), indent=1)
    print(len(seen), "releases")
