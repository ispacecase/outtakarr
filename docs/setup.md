# Setting up Outtakarr

**On the machine that holds your files** (your seedbox, or your server at home), paste this and press Enter:

```sh
curl -fsSL https://github.com/ispacecase/outtakarr/releases/latest/download/install.sh | sh
```

On a seedbox you sign in with SSH first. From a phone, an app such as Termius does that too.

## What you will see

**In the terminal.** It installs itself for you only, starts, and looks at what the machine can do. Then it offers the ways to open it that will really work there, the best one first:

- **A normal web address**, when your web server or your host allows one. If something has to be added to a web server, you see the lines first. It keeps the old file, tests the new one, opens the address to check it, and puts everything back if it does not work.
- **From any device in your house**, or through a private network such as Tailscale.
- **A private tunnel**, which always works. See below.

It asks a question or two, and pressing Enter is always a fine answer. At the end it shows an address. Open it.

**In the browser.** Make your account. The setup code is already filled in. From there it

1. finds your programs by itself and connects the ones it can. For the others it says where in that program the missing key is;
2. finds the folders they use, and asks which ones it may touch;
3. asks how long you have to keep sharing torrents;
4. checks that everything answers, and takes you to your shelf.

You can skip any of it and come back: Settings, Programs, *Look for programs again*. Nothing is removed or changed by setting it up.

## If you use the tunnel

A tunnel makes a page on your seedbox show up in the browser on your own computer, and nobody else can see it.

1. **On your own computer**, open a new terminal window, paste the line that starts with `ssh -N -L`, and sign in the way you always do.
2. It looks frozen after that. That is right: it is working. Leave the window open.
3. **On your own computer**, open the address it gave you, which starts with `http://127.0.0.1`.

Closing that window closes the page. Outtakarr itself keeps running on the seedbox. To open the page again, paste the same line again.

## To open it another way later

**On the seedbox or server:**

```sh
outtakarr open
```

It goes through the same choices again. `outtakarr status` shows the address you have now, and `outtakarr code` the setup code. If your host only allows certain ports, use `outtakarr open --ports 10000-10100`.

## Good to know

**Programs in Docker** need nothing special. Outtakarr runs next to them, not in a container. A container often calls a folder something else, `/data` instead of `/srv/media`. Setup notices, looks for the same files under the real name, and asks if that is right.

**Install it as the user that owns the media.** As somebody else you can look at everything, but cleaning up may be refused by the system. Outtakarr says so before it starts.

**After a restart** it comes back by itself. A few machines offer no way to do that. The install says so then, and you run `outtakarr start` yourself.

## Files on another machine

Two ways, and you can mix them.

**A helper.** Say Outtakarr runs at home and the files are on a seedbox. **On the seedbox:**

```sh
curl -fsSL https://github.com/ispacecase/outtakarr/releases/latest/download/install.sh | sh -s -- helper --allow /home/me/media --stay
```

It prints a key. In Outtakarr, go to Settings, Folders, *Add a machine*, and enter the address and the key. The helper only ever touches the folders named there, whatever Outtakarr asks. `--look /folder` allows looking only, and `--never-delete` allows the recycle bin but nothing permanent.

The helper listens to its own machine only. Reach it through SSH. **On the machine where Outtakarr runs:**

```sh
ssh -N -L 8790:127.0.0.1:8790 me@my-seedbox
```

and use `http://127.0.0.1:8790` as its address.

**No helper.** Without access to the files, Outtakarr can still show everything your programs know and remove things through them. It cannot see which files are the same data then, so it says how much space is *unsure* instead of promising.

## When something does not work

**The page does not open.** With the tunnel, the window with the `ssh` line has to stay open. Otherwise run `outtakarr open` on the seedbox or server and choose another way.

**It says a page answered instead of data.** The address opens a login page. Use the program's own address, or fill in *Extra login in front of it*.

**It does not find the files.** Settings, Folders shows for each program whether its names for folders match yours.

**It will not clean something up.** The reason is on the title's page and in the preview. Usually it is a rule, a favorite, a torrent that still has to seed, or a program that is not answering. Outtakarr never clears something it is unsure about.

**The space did not come back.** With the recycle bin on, it comes back when the bin is emptied, by itself after two weeks or when you do it. The history shows what was measured on the drive.

**Forgot a password.** `outtakarr password` on the server.

**Move to another server.** `outtakarr backup` on the old one, install on the new one, then `outtakarr restore` with the file.

## If you had Reclaimarr

That is what Outtakarr was called until version 1.0.3. Run `reclaimarr update`, or the install line above. Your settings, history, accounts and recycle bin come along, and it keeps the address it had. From then on the command is `outtakarr`; the old one still works.

---

The rest is for doing it by hand.

## Your own web server

`outtakarr open` adds these lines for you when it can, and gives you the finished ones when it cannot. By hand, tell Outtakarr its path first, **on the seedbox or server:**

```sh
outtakarr stop
outtakarr start --base /outtakarr
```

Then add this to the web server and have it read its settings again. Use the port from `outtakarr status` if it is not 8787.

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

Only do this where the address starts with https, since you sign in with a password.

## Where to find addresses and keys

| Program | What it needs |
|---|---|
| Radarr, Sonarr, Lidarr, Readarr, Whisparr | Settings, General, API key |
| Plex | Nothing: press *Sign in with Plex* and choose your server |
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
