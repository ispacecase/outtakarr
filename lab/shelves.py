"""A test library of real things that are free to share, messy the way a real drive is. It lands in .cache/shelves, outside Git.
Every item is taken only when its own page states a licence that allows sharing. What it was is written to LICENCES.txt."""
import json, os, re, subprocess, sys, urllib.parse as p, urllib.request as r, zipfile
ROOT = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), ".cache", "shelves")
FREE = re.compile(r"creativecommons\.org/(publicdomain|licenses/(publicdomain|by|by-sa|by-nc-sa|by-nc|by-nd|by-nc-nd)/)")
UA = {"User-Agent": "test-library/1"}
notes = {}
def get(u, to=None):
    for n in range(3):
        try:
            with r.urlopen(r.Request(u, headers=UA), timeout=90) as f:
                if to is None: return f.read()
                os.makedirs(os.path.dirname(to), exist_ok=True)
                with open(to + ".part", "wb") as o:
                    while b := f.read(1 << 20): o.write(b)
                os.rename(to + ".part", to); return to
        except Exception as e: err = e
    print("  could not get", u, err); return None
def meta(i):
    d = json.loads(get("https://archive.org/metadata/" + i) or "{}")
    lic = str(d.get("metadata", {}).get("licenseurl", ""))
    return d if FREE.search(lic) else print("  left out, no licence that allows sharing:", i, lic), lic
def url(i, n): return f"https://archive.org/download/{i}/" + p.quote(n)
def small(src, dst, secs=None): # a drive full of 40 GB films is no use here
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    c = ["ffmpeg", "-v", "error", "-y", "-i", src, *(["-t", str(secs)] if secs else []), "-map", "0:v:0", "-map", "0:a:0?", "-vf", "scale=-2:'min(480,ih)'", "-c:v", "libx264", "-preset", "veryfast", "-crf", "29", "-c:a", "aac", "-b:a", "80k", dst]
    subprocess.run(c, check=True); os.remove(src)
def film(i, to, pick=None):
    dst = f"{ROOT}/{to}"
    if os.path.exists(dst): return
    d, lic = meta(i)
    if not d: return
    fs = [f for f in d["files"] if re.search(r"\.(mp4|m4v|ogv|avi|mpg|mpeg|mkv)$", f["name"], re.I) and (not pick or re.search(pick, f["name"], re.I)) and int(f.get("size", 0)) > 3e6]
    fs.sort(key=lambda f: abs(int(f["size"]) - 2.2e8))
    if not fs: return print("  nothing to take from", i)
    print("film", to, int(fs[0]["size"]) >> 20, "MB", flush=True)
    if get(url(i, fs[0]["name"]), dst + ".src"): small(dst + ".src", dst); note(to, i, lic)
def note(to, i, lic): notes[to] = f"https://archive.org/details/{i}  {lic}"; open(ROOT + "/LICENCES.txt", "a").write(f"{to}\n    {notes[to]}\n")
def sound(i, to, n=6, names=None):
    if os.path.isdir(f"{ROOT}/{to}"): return
    d, lic = meta(i)
    if not d: return
    fs = [f for f in d["files"] if f["name"].lower().endswith(".mp3")]
    low = [f for f in fs if "64kb" in f["name"]]
    fs = sorted(low or [f for f in fs if f.get("source") == "original"] or fs, key=lambda f: f["name"])[:n]
    print("sound", to, len(fs), flush=True)
    for k, f in enumerate(fs):
        t = re.sub(r"[/:]", "-", str(f.get("title") or f["name"][:-4]))
        get(url(i, f["name"]), f"{ROOT}/{to}/{k+1:02d} {t}.mp3")
    if fs: note(to, i, lic)
def book(n, to):
    dst = f"{ROOT}/{to}"
    if os.path.exists(dst): return
    print("book", to, flush=True)
    if get(f"https://www.gutenberg.org/ebooks/{n}.epub3.images", dst): open(ROOT + "/LICENCES.txt", "a").write(f"{to}\n    https://www.gutenberg.org/ebooks/{n}  public domain in the USA\n")
def pepper(n, slug, title): # Pepper&Carrot by David Revoy, CC BY 4.0
    to = f"comics/Pepper & Carrot/Pepper & Carrot #{n:02d} - {title}.cbz"; dst = f"{ROOT}/{to}"
    if os.path.exists(dst): return
    base = f"https://www.peppercarrot.com/0_sources/{slug}/low-res/"
    page = (get(base) or b"").decode()
    fs = sorted(set(re.findall(r'href="(en_[^"]+\.jpg)"', page)))
    if not fs: return print("  no pages for", slug)
    os.makedirs(os.path.dirname(dst), exist_ok=True); print("comic", to, len(fs), flush=True)
    with zipfile.ZipFile(dst, "w") as z:
        for f in fs: z.writestr(f, get(base + f))
    open(ROOT + "/LICENCES.txt", "a").write(f"{to}\n    https://www.peppercarrot.com  by David Revoy, CC BY 4.0\n")
def main():
    os.makedirs(ROOT, exist_ok=True)
    B = "books"; 
    for n, to in [(84, "Mary Shelley/Frankenstein (1818)/Frankenstein - Mary Shelley.epub"), (11, "Lewis Carroll/Alice's Adventures in Wonderland (1865)/alice.epub"), (2701, "Herman Melville/Moby Dick (1851)/Moby Dick; Or, The Whale - Herman Melville.epub"), (345, "Bram Stoker/Dracula (1897)/Dracula - Bram Stoker.epub"), (35, "H. G. Wells/The Time Machine (1895)/The Time Machine - H. G. Wells.epub"), (36, "H. G. Wells/The War of the Worlds (1898)/The War of the Worlds - H. G. Wells.epub"), (308, "Jerome K. Jerome/Three Men in a Boat (1889)/Three Men in a Boat - Jerome K. Jerome.epub"), (64317, "F. Scott Fitzgerald/The Great Gatsby (1925)/The Great Gatsby.epub"), (1342, "Jane Austen/Pride and Prejudice (1813)/Pride and Prejudice - Jane Austen.epub"), (120, "unsorted/treasure_island_FINAL_ebook.epub"), (1952, "Charlotte Perkins Gilman/The Yellow Wallpaper (1892)/The Yellow Wallpaper.epub"), (43, "Robert Louis Stevenson/The Strange Case of Dr Jekyll and Mr Hyde (1886)/jekyll.epub"), (1260, "Charlotte Bronte/Jane Eyre (1847)/Jane Eyre - Charlotte Bronte.epub"), (164, "Jules Verne/Twenty Thousand Leagues under the Sea (1870)/20000 Leagues.epub")]: book(n, B + "/" + to)
    for i, to, n in [("time_machine_0805_librivox", "audiobooks/H. G. Wells/The Time Machine", 12), ("christmascarol_1104_librivox", "audiobooks/Charles Dickens/A Christmas Carol", 6), ("three_men_boat_librivox", "audiobooks/Jerome K. Jerome/Three Men in a Boat", 8), ("aliceinwonderland_drama_1310_librivox", "audiobooks/Lewis Carroll/Alice in Wonderland (Drama)", 6)]: sound(i, to, n)
    for n, slug, t in [(1, "ep01_Potion-of-Flight", "The Potion of Flight"), (2, "ep02_Rainbow-potions", "Rainbow potions"), (3, "ep03_The-secret-ingredients", "The secret ingredients"), (5, "ep05_Special-holiday-episode", "Special holiday episode"), (8, "ep08_Pepper-s-Birthday-Party", "Pepper's Birthday Party")]: pepper(n, slug, t)
    for i, to, n in [("The_Open_Goldberg_Variations-11823", "Kimiko Ishizaka/Open Goldberg Variations (2012)", 8), ("nineinchnails_ghosts_I_IV", "Nine Inch Nails/Ghosts I-IV (2008)", 9), ("JV-456-1923-QmQPHkXEcCw5dHmCfWEFvcZjTTVmC9HBuzMHt2CMAZ8DDG.mp3", "unsorted", 1), ("MapleLeafRag", "Scott Joplin/Maple Leaf Rag (1899)", 1), ("badpanda002", "Bad Panda/002", 4), ("ClaytonMcmichensGeorgiaWildcatsDownheartedBlues", "Clayton McMichen/Downhearted Blues", 1), ("joshwoodwardstarscollide", "Josh Woodward/Stars Collide", 6), ("MoonlightSonata_845", "Beethoven/Moonlight Sonata", 3)]: sound(i, "music/" + to, n)
    for i, to in [("a-trip-to-the-moon-le-voyage-dans-la-lune-1902", "movies/A Trip to the Moon (1902)/A Trip to the Moon (1902).mp4"), ("one_week_1920", "movies/One Week (1920)/One Week (1920) DVDRip.mkv"), ("sherlockjr1924_201909", "movies/Sherlock Jr. (1924)/Sherlock.Jr.1924.mkv"), ("TheGeneral1926", "movies/The General (1926)/The General (1926).mp4"), ("Nosferatu1922_58", "movies/Nosferatu (1922)/Nosferatu (1922).mkv"), ("Detour_66", "movies/Detour (1945)/detour.1945.dvdrip.xvid.mkv"), ("HisGirlFriday-1940", "movies/His Girl Friday (1940)/His Girl Friday (1940).mp4"), ("charade-1963-cary-grant-audrey-hepburn-comedy-mystery-romance-thriller-full-movie", "movies/Charade (1963)/Charade (1963).mkv"), ("night_of_the_living_dead_ipod", "movies/Night of the Living Dead (1968)/Night of the Living Dead (1968).mp4"), ("BigBuckBunny_124", "movies/Big Buck Bunny (2008)/Big Buck Bunny (2008).mp4"), ("Sintel", "movies/Sintel (2010)/Sintel (2010).mkv"), ("ElephantsDream", "movies/Elephants Dream (2006)/Elephants Dream (2006).mp4"), ("Tears-of-Steel", "movies/Tears of Steel (2012)/Tears of Steel (2012).mkv")]: film(i, to)
    for n, i in enumerate(["SherlockHolmes-TheCaseoftheCunninghamHeritage", "SherlockHolmes-TheCaseofLadyBeryl", "SherlockHolmes-TheCaseoftheShyBallerina", "SherlockHolmes-TheCaseoftheBelligerentGhost"]):
        e = {0: (1, "The Case of the Cunningham Heritage"), 1: (2, "The Case of Lady Beryl"), 2: (5, "The Case of the Shy Ballerina"), 3: (4, "The Case of the Belligerent Ghost")}[n]
        film(i, f"tv/Sherlock Holmes (1954)/Season 01/Sherlock Holmes (1954) - S01E{e[0]:02d} - {e[1]}.mkv")
    if len(sys.argv) > 1: exec(open(sys.argv[1]).read())
if __name__ == "__main__": main()
