# Setting up Outtakarr

Install it **on the machine that holds the files**. That is the only place that can tell which files are really the same data.

```sh
curl -fsSL https://github.com/ispacecase/outtakarr/releases/latest/download/install.sh | sh
```

At the end it prints an address and a setup code. Open the address, type the code, make your account. Lost the code? `outtakarr code` shows it again.

After that, setup asks three things: which programs you use, which folders it may touch, and how long torrents have to be shared. It suggests folders from what your programs say, so you rarely type a path.

- [On a seedbox](#on-a-seedbox)
- [On a server at home](#on-a-server-at-home)
- [Files on another machine](#files-on-another-machine)
- [Behind your own web address](#behind-your-own-web-address)
- [Where to find addresses and keys](#where-to-find-addresses-and-keys)
- [When something does not work](#when-something-does-not-work)

## On a seedbox

1. Sign in with SSH. From a phone, an app such as Termius works too.
2. Paste the install line above.
3. Outtakarr only listens to the seedbox itself, so nobody else on it or on the internet sees it. The install prints a line that starts with `ssh -N -L`. Run that on your own computer, keep it open, and open the address it shows.

Prefer a normal web address? See [behind your own web address](#behind-your-own-web-address). Many seedboxes let you add a small file for that.

Your programs' addresses are usually the ones you already open in the browser, with your seedbox login. If a login window appears before the program's own page, fill in *Extra login in front of it* under *More*. For rTorrent, use the address of ruTorrent if you do not know the other one.

If the seedbox has no cron and no systemd for users, the install says so. Run `outtakarr start` after a restart then.

## On a server at home

The same line. To open it from other computers in the house:

```sh
outtakarr stop
outtakarr start --listen 0.0.0.0:8787
```

Then open `http://your-server:8787`. That is fine inside your home. Do not open that port to the internet; put a web server with https in front instead.

**Your programs run in Docker?** Nothing special is needed. Outtakarr runs next to them, not in a container. A container often calls a folder something else, `/data` instead of `/srv/media`. Setup notices, looks for the same files under the real name, and asks if that is right.

Run it as the user that owns the media files. If that is another user, looking works, but cleaning up may be refused by the system. Outtakarr tells you before it starts.

## Files on another machine

Two ways, and you can mix them.

**A helper.** Say Outtakarr runs at home and the files are on a seedbox. On the seedbox:

```sh
curl -fsSL https://github.com/ispacecase/outtakarr/releases/latest/download/install.sh | sh -s -- helper --allow /home/me/media --stay
```

It prints a key. In Outtakarr, go to Settings, Folders, *Add a machine*, and enter the address and the key. The helper only ever touches the folders named there, whatever Outtakarr asks. `--look /folder` allows looking only, and `--never-delete` allows the recycle bin but nothing permanent.

The helper listens to its own machine only. Reach it through SSH, on the machine where Outtakarr runs:

```sh
ssh -N -L 8790:127.0.0.1:8790 me@my-seedbox
```

and use `http://127.0.0.1:8790` as its address.

**No helper.** Without access to the files, Outtakarr can still show everything your programs know and remove things through them. It cannot see which files are the same data then, so it says how much space is *unsure* instead of promising.

## Behind your own web address

Give it a path:

```sh
outtakarr stop
outtakarr start --base /outtakarr
```

nginx:

```nginx
location /outtakarr/ {
    proxy_pass http://127.0.0.1:8787;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

Caddy:

```caddy
reverse_proxy /outtakarr/* 127.0.0.1:8787
```

Apache, also in a `.htaccess` where the seedbox allows it:

```apache
RewriteEngine On
RewriteRule ^outtakarr/(.*)$ http://127.0.0.1:8787/outtakarr/$1 [P,L]
```

Use https there, since you sign in with a password.

## Where to find addresses and keys

| Program | What it needs |
|---|---|
| Radarr, Sonarr, Lidarr, Readarr, Whisparr | Settings, General, API key |
| Plex | Your token, from the address of “View XML” under a film's “Get info” |
| Jellyfin | Dashboard, API keys, + |
| Emby | Settings, Advanced, API keys |
| Audiobookshelf | Settings, API Keys, as an administrator |
| Kavita | Your account settings, the API key, as an administrator |
| Komga | My account, API Keys, as an administrator |
| Calibre | The library folder, the one with `metadata.db`. With Calibre-Web, its `app.db` too |
| qBittorrent, Transmission, Deluge, ruTorrent | What you sign in with. Deluge needs the web password |
| rTorrent | Its XML-RPC address, often ending in `/RPC2`, or its socket |
| µTorrent | Preferences, Advanced, Web UI has to be on |
| BiglyBT | The plugin *Vuze Web Remote* (xmwebui) |
| SABnzbd | Config, General, API key. Not the “NZB key” |
| NZBGet | The control user and password |
| Seerr, Overseerr, Jellyseerr | Settings, General, API key |
| Tautulli | Settings, Web interface, API key |
| Jellystat | Settings, API keys |
| Where a film can be streamed | A free key from themoviedb.org |

Press *Test* before you save. The test only reads and says what the program can and cannot do.

## If you had Reclaimarr

That is what Outtakarr was called until version 1.0.3. Run `reclaimarr update`, or the install line above. Your settings, history, accounts and recycle bin come along, and it keeps the address it had. From then on the command is `outtakarr`; the old one still works.

## When something does not work

**It says a page answered instead of data.** The address opens a login page. Use the program's own address, or fill in *Extra login in front of it*.

**It does not find the files.** Settings, Folders shows for each program whether its names for folders match yours.

**It will not clean something up.** The reason is on the title's page and in the preview. Usually it is a rule, a favorite, a torrent that still has to seed, or a program that is not answering. Outtakarr never clears something it is unsure about.

**The space did not come back.** With the recycle bin on, it comes back when the bin is emptied, by itself after two weeks or when you do it. The history shows what was measured on the drive.

**Forgot a password.** `outtakarr password` on the server.

**Move to another server.** `outtakarr backup` on the old one, install on the new one, then `outtakarr restore` with the file.
