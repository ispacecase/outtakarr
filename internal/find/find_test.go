package find

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLook(t *testing.T) {
	h := t.TempDir()
	for p, b := range map[string]string{
		".config/Radarr/config.xml":                                     "<Config><Port>7879</Port><UrlBase>/radarr</UrlBase><ApiKey>k1</ApiKey></Config>",
		".apps/radarr-4k/config.xml":                                    "<Config><Port>7880</Port><ApiKey>k2</ApiKey></Config>",
		".config/Sonarr/config.xml":                                     "<Config><ApiKey>k3</ApiKey></Config>",
		".config/other/config.xml":                                      "<Config><ApiKey>no</ApiKey></Config>",
		".sabnzbd/sabnzbd.ini":                                          "[misc]\nport = 8085\napi_key = k4\nnzb_key = x\n",
		"apps/sab4/sabnzbd.ini":                                         "[misc]\nport = 8086\nenable_https = 0\napi_key = k8\nurl_base = \"\"\n[servers]\n[[news]]\nhost = news\nport = 1119\n", // as SABnzbd 4 writes it
		"nzbget/nzbget.conf":                                            "# ControlPort=1\nControlPort=6790\nControlUsername=me\nControlPassword=p1\n",
		".config/transmission-daemon/settings.json":                     `{"rpc-enabled":true,"rpc-port":9092,"rpc-url":"/transmission/","rpc-username":"me","rpc-authentication-required":true,"rpc-password":"{hash"}`,
		".config/qBittorrent/qBittorrent.conf":                          "[Preferences]\nWebUI\\Port=8099\nWebUI\\Username=me\n",
		".config/deluge/web.conf":                                       "{\"file\": 2, \"format\": 1}{\"port\": 8113, \"base\": \"/deluge/\"}",
		".rtorrent.rc":                                                  "# scgi_port = 1.1.1.1:1\nnetwork.scgi.open_port = 127.0.0.1:5001\n",
		".config/Tautulli/config.ini":                                   "[General]\nhttp_port = 8182\napi_key = k5\nhttp_root = \"/tautulli\"\n",
		".config/overseerr/settings.json":                               `{"main":{"apiKey":"k6"}}`,
		"Library/Application Support/Plex Media Server/Preferences.xml": `<?xml version="1.0"?><Preferences PlexOnlineToken="k7"/>`,
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(h, p)), 0o755)
		os.WriteFile(filepath.Join(h, p), []byte(b), 0o600)
	}
	got := map[string]string{}
	for _, f := range Look(h) {
		s := ""
		for _, v := range f.Secret {
			s += v
		}
		got[f.ID+" "+f.User+" "+s] = f.From
		t.Logf("%-14s %-36s user %-4q has %v, from %s", f.Kind, f.URL, f.User, f.Has, f.From)
	}
	for _, w := range []string{"radarr http://127.0.0.1:7879/radarr  k1", "radarr http://127.0.0.1:7880  k2", "sonarr http://127.0.0.1:8989  k3", "sabnzbd http://127.0.0.1:8085/sabnzbd  k4", "sabnzbd http://127.0.0.1:8086  k8", "nzbget http://127.0.0.1:6790 me p1", "transmission http://127.0.0.1:9092/transmission/rpc me ", "qbittorrent http://127.0.0.1:8099 me ", "deluge http://127.0.0.1:8113/deluge  ", "rtorrent scgi://127.0.0.1:5001  ", "tautulli http://127.0.0.1:8182/tautulli  k5", "overseerr http://127.0.0.1:5055  k6", "plex http://127.0.0.1:32400  k7"} {
		if got[w] == "" {
			t.Error("missed", w)
		}
	}
	if len(got) != 13 {
		t.Error("found too much", got)
	}
}
