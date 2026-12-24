"""Lab stand-ins on one container: BitTorrent tracker, Torznab/Newznab indexer, NNTP server and
notification sinks. The real apps (Radarr, qBittorrent, SABnzbd...) talk to this instead of the internet's
indexers. Everything it serves was made by lab/make_media.py."""
import http.server, json, os, re, socket, socketserver, struct, threading, time, urllib.parse as u, zlib
from xml.sax.saxutils import escape
ROOT = "/lab"
IDX = ROOT + "/index.json"
peers, sink = {}, []
def index():
    try: return json.load(open(IDX))
    except Exception: return []
def benc(o):
    if isinstance(o, int): return b"i%de" % o
    if isinstance(o, bytes): return b"%d:%s" % (len(o), o)
    if isinstance(o, str): return benc(o.encode())
    if isinstance(o, list): return b"l" + b"".join(map(benc, o)) + b"e"
    return b"d" + b"".join(benc(k) + benc(o[k]) for k in sorted(o)) + b"e"
norm = lambda s: re.sub(r"[^a-z0-9]+", " ", s.lower()).strip()
class H(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    def log_message(self, *a): pass
    def out(self, b, ct="application/json", code=200):
        if isinstance(b, str): b = b.encode()
        self.send_response(code); self.send_header("Content-Type", ct); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_POST(self):
        n = int(self.headers.get("Content-Length") or 0); body = self.rfile.read(n).decode("utf8", "replace")
        sink.append({"t": time.time(), "path": self.path, "headers": dict(self.headers), "body": body})
        if "/fail" in self.path: return self.out("{}", code=500)
        self.out(json.dumps({"ok": True, "id": len(sink), "result": {}}))
    def do_GET(self):
        p = u.urlparse(self.path); raw = p.query; q = dict(u.parse_qsl(raw))
        host = self.headers.get("Host", "hub:6969")
        if p.path.endswith("/announce") or p.path.endswith("/scrape"):
            pairs = [x.split("=", 1) for x in raw.split("&") if "=" in x]
            hashes = [u.unquote_to_bytes(v) for k, v in pairs if k == "info_hash"]
            if p.path.endswith("/scrape"):
                f = {}
                for h in hashes or list(peers):
                    t = peers.get(h, {}); s = sum(1 for v in t.values() if v[1])
                    f[h] = {"complete": s, "incomplete": len(t) - s, "downloaded": s}
                return self.out(benc({"files": f}), "text/plain")
            h = hashes[0]; t = peers.setdefault(h, {})
            me = (self.client_address[0], int(q.get("port", 0)))
            if q.get("event") == "stopped": t.pop(me, None)
            else: t[me] = (time.time(), q.get("left") == "0")
            for k in [k for k, v in t.items() if time.time() - v[0] > 300]: t.pop(k)
            s = sum(1 for v in t.values() if v[1])
            pl = b"".join(socket.inet_aton(k[0]) + struct.pack(">H", k[1]) for k in t if k != me)
            return self.out(benc({"interval": 20, "min interval": 10, "complete": s, "incomplete": len(t) - s, "peers": pl}), "text/plain")
        if p.path == "/sink": return self.out(json.dumps(sink))
        if p.path.startswith("/dl/"):
            f = os.path.join(ROOT, "dl", os.path.basename(p.path))
            if not os.path.exists(f): return self.out("no", code=404)
            return self.out(open(f, "rb").read(), "application/x-bittorrent" if f.endswith(".torrent") else "application/x-nzb")
        if p.path.endswith("/api"):
            kind = "nzb" if "newznab" in p.path else "torrent"
            if q.get("t") == "caps":
                return self.out('<?xml version="1.0"?><caps><limits max="100" default="100"/><searching><search available="yes" supportedParams="q"/><tv-search available="yes" supportedParams="q,season,ep"/><movie-search available="yes" supportedParams="q"/><music-search available="yes" supportedParams="q"/><audio-search available="yes" supportedParams="q"/><book-search available="yes" supportedParams="q"/></searching><categories><category id="2000" name="Movies"/><category id="3000" name="Audio"/><category id="5000" name="TV"/><category id="6000" name="XXX"/><category id="7000" name="Books"/></categories></caps>', "application/xml")
            want = norm(q.get("q", ""))
            if "season" in q: want += " s%02d" % int(q["season"])
            if "ep" in q and q["ep"].isdigit(): want += "e%02d" % int(q["ep"])
            cats = {c[:1] for c in q.get("cat", "").split(",") if c}
            items = ""
            for r in index():
                if r["kind"] != kind or (cats and str(r["cat"])[:1] not in cats): continue
                if want and not all(w in norm(r["title"]) for w in want.split()): continue
                link = "http://%s/dl/%s" % (host, r["file"])
                x = "newznab" if kind == "nzb" else "torznab"
                attrs = "" if kind == "nzb" else '<torznab:attr name="seeders" value="5"/><torznab:attr name="peers" value="6"/><torznab:attr name="downloadvolumefactor" value="%s"/>' % ("0" if r["title"].startswith(("Nosferatu", "One.Step")) else "0.5" if r["title"].startswith("Detour") else "1")
                items += '<item><title>%s</title><guid>%s</guid><link>%s</link><size>%d</size><pubDate>%s</pubDate><category>%s</category><enclosure url="%s" length="%d" type="%s"/><%s:attr name="category" value="%s"/>%s</item>' % (escape(r["title"]), link, link, r["size"], time.strftime("%a, %d %b %Y %H:%M:%S +0000", time.gmtime(time.time() - 86400)), r["cat"], link, r["size"], "application/x-nzb" if kind == "nzb" else "application/x-bittorrent", x, r["cat"], attrs)
            return self.out('<?xml version="1.0" encoding="UTF-8"?><rss version="2.0" xmlns:torznab="http://torznab.com/schemas/2015/feed" xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/"><channel><title>lab</title>%s</channel></rss>' % items, "application/rss+xml")
        self.out('{"ok":true}')
class NNTP(socketserver.StreamRequestHandler):
    """Article id is <file.offset.length@lab>; the body is yEnc built on demand from /lab/nzb/file."""
    def handle(self):
        w = self.wfile.write; w(b"200 lab\r\n")
        for line in self.rfile:
            c = line.decode("latin1").strip().split(); v = c[0].upper() if c else ""
            if v == "AUTHINFO": w(b"381 more\r\n" if c[1].upper() == "USER" else b"281 ok\r\n")
            elif v == "QUIT": w(b"205 bye\r\n"); return
            elif v == "MODE": w(b"200 ok\r\n")
            elif v == "GROUP": w(b"211 1 1 1 lab\r\n")
            elif v == "CAPABILITIES": w(b"101 list\r\nVERSION 2\r\nREADER\r\n.\r\n")
            elif v in ("BODY", "ARTICLE", "STAT", "HEAD"):
                mid = c[1].strip("<>"); m = re.match(r"(.+)\.(\d+)\.(\d+)@lab$", mid)
                f = m and os.path.join(ROOT, "nzb", os.path.basename(m[1]))
                if not m or not os.path.exists(f): w(b"430 no\r\n"); continue
                off, ln = int(m[2]), int(m[3])
                code = {"BODY": 222, "ARTICLE": 220, "STAT": 223, "HEAD": 221}[v]
                w(b"%d 0 <%s>\r\n" % (code, mid.encode()))
                if v == "STAT": continue
                if v in ("ARTICLE", "HEAD"): w(b"Message-ID: <%s>\r\nSubject: lab\r\n" % mid.encode())
                if v == "HEAD": w(b".\r\n"); continue
                if v == "ARTICLE": w(b"\r\n")
                with open(f, "rb") as fh: fh.seek(off); d = fh.read(ln)
                size = os.path.getsize(f); name = m[1].encode()
                parts = (size + 499999) // 500000
                w(b"=ybegin part=%d total=%d line=128 size=%d name=%s\r\n=ypart begin=%d end=%d\r\n" % (off // 500000 + 1, parts, size, name, off + 1, off + len(d)))
                enc = d.translate(bytes((i + 42) % 256 for i in range(256)))
                out = bytearray()
                for i in range(0, len(enc), 128):
                    l = enc[i:i+128].replace(b"=", b"=}").replace(b"\0", b"=@").replace(b"\n", b"=J").replace(b"\r", b"=M")
                    if l.startswith(b"."): l = b"." + l
                    out += l + b"\r\n"
                w(bytes(out) + b"=yend size=%d part=%d pcrc32=%08x\r\n.\r\n" % (len(d), off // 500000 + 1, zlib.crc32(d)))
            else: w(b"500 what\r\n")
class SMTP(socketserver.StreamRequestHandler):
    def handle(self):
        w = self.wfile.write; w(b"220 lab\r\n"); data = False; buf = ""
        for l in self.rfile:
            s = l.decode("utf8", "replace")
            if data:
                if s.strip() == ".": data = False; sink.append({"t": time.time(), "path": "smtp", "body": buf}); buf = ""; w(b"250 ok\r\n")
                else: buf += s
                continue
            v = s[:4].upper()
            if v == "EHLO": w(b"250-lab\r\n250 8BITMIME\r\n")
            elif v == "DATA": data = True; w(b"354 go\r\n")
            elif v == "QUIT": w(b"221 bye\r\n"); return
            else: w(b"250 ok\r\n")
class T(socketserver.ThreadingTCPServer): allow_reuse_address = True; daemon_threads = True
for port, h in ((1119, NNTP), (1025, SMTP)): threading.Thread(target=T(("", port), h).serve_forever, daemon=True).start()
class S(http.server.ThreadingHTTPServer): allow_reuse_address = True
S(("", 6969), H).serve_forever()
