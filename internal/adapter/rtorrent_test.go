package adapter

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const historyHook = `execute.nothrow={sh,-c,\"$0\" \"$@\" &lt;/dev/null &gt;/dev/null 2&gt;&amp;1 &amp;,php,/var/www/rutorrent/plugins/history/update.php,3,$d.name=,"$t.multicall=$d.hash=,t.url=,cat=#",rtorrent}`

// Removing a download must be refused whenever it could take the data with it.
func TestRTorrentErase(t *testing.T) {
	for _, c := range []struct {
		name, hook, five string
		ok, trust        bool
	}{
		{name: "standard ruTorrent", hook: historyHook, ok: true},
		{name: "nothing", hook: "cat=", ok: true},
		{name: "rm script", hook: "execute={rm,-rf,--,$d.base_path=}"},
		{name: "unlink helper", hook: "execute2={/home/x/bin/unlink-data.sh,$d.base_path=}"},
		{name: "chained onto a known one", hook: strings.Replace(historyHook, ",3,", ",3;execute={rm},", 1)},
		{name: "marked for data deletion", hook: "cat=", five: "1"},
		{name: "mark cannot be read", hook: "cat=", five: "FAULT"},
		{name: "server will not say", hook: "FAULT"},
		{name: "odd answer", hook: "RAW<array><data><value><string>cat=</string></value></data></array>"},
		{name: "odd part inside", hook: "RAW<struct><member><name>x</name><value><base64>cm0=</base64></value></member></struct>"},
		{name: "server will not say, owner confirms", hook: "FAULT", trust: true, ok: true},
		{name: "owner confirms but marked", hook: "FAULT", trust: true, five: "2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			erased := false
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				say := func(v string) {
					if v == "FAULT" {
						io.WriteString(w, `<methodResponse><fault><value><struct><member><name>faultString</name><value><string>rejected</string></value></member></struct></value></fault></methodResponse>`)
						return
					}
					io.WriteString(w, `<?xml version="1.0"?><methodResponse><params><param><value>`+v+`</value></param></params></methodResponse>`)
				}
				switch s := string(b); {
				case strings.Contains(s, "method.get"):
					if c.hook == "FAULT" {
						say("FAULT")
					} else if raw, ok := strings.CutPrefix(c.hook, "RAW"); ok {
						say(raw)
					} else {
						say(`<struct><member><name>x</name><value><string>` + c.hook + `</string></value></member></struct>`)
					}
				case strings.Contains(s, "d.custom5"):
					if c.five == "FAULT" {
						say("FAULT")
					} else {
						say("<string>" + c.five + "</string>")
					}
				case strings.Contains(s, "d.erase"):
					erased = true
					say("<i4>0</i4>")
				}
			}))
			defer ts.Close()
			o := map[string]string{}
			if c.trust {
				o["keepsData"] = "yes"
			}
			err := Find("rtorrent").New(Conn{URL: ts.URL, Options: o}).(Downloads).RemoveJob(context.Background(), "ABC", false)
			if erased != c.ok || (err == nil) != c.ok {
				t.Fatalf("erased=%v err=%v", erased, err)
			}
		})
	}
}
