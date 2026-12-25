<img src="brand/outtakarr-banner.jpg" width="100%" alt="Outtakarr. Make room for the next one.">

**See what's filling your drives and safely get the space back.**

You delete a download, and your free space stays the same. The copy in your library is the same data under a second name, so nothing was really removed. You delete that one too, and the app that fetched it notices something is missing and fetches it again.

Outtakarr puts your movies, shows, music and books on one shelf, and shows who played them, how much they have been shared, and how much room you would really get back. Pick what can go, look over what will happen, and say yes. One yes takes it out of your downloads, your media server, and the apps that would grab it again.

![Your collection as a shelf of posters. Push the bookend along it to choose what goes](docs/pictures/shelf.png)

## Install

On the Linux server or seedbox that holds your media, paste this and press Enter:

```sh
curl -fsSL https://github.com/ispacecase/outtakarr/releases/latest/download/install.sh | sh
```

It sets itself up from there. It finds out how you can open it on that machine, then finds your programs and folders, and asks only what it cannot know. You do not need to be root, and you do not need Docker.

To see it first on a made-up collection, without touching anything of yours:

```sh
curl -fsSL https://github.com/ispacecase/outtakarr/releases/latest/download/install.sh | sh -s -- demo
```

[More about setting it up](docs/setup.md)

## What it does

- **Tells you the real number.** Something stored under three names is counted once, and its space only counts when the last name goes.
- **Keeps what people care about.** Favorites, anything somebody is part way through, open requests, torrents that still have to be shared, and any rule you add.
- **Has a recycle bin.** If you change your mind, it puts back the files, the torrent, and the entry in your collection manager together.
- **Finds smaller versions.** Trade something huge for a smaller copy of the same thing. The old file is kept until the new one has arrived and plays. Or it makes your own file smaller, on the graphics card if there is one.
- **Finds what was left behind.** Downloads that belong to nothing, the same thing twice, and titles that keep coming back.
- **Cleans up by itself, if you want.** It starts by only suggesting. You set the limits, and anyone in the house can object.
- **Is for the whole household.** Others can sign in, see what is leaving soon, and ask to keep it.

| | |
|---|---|
| ![Everything that will happen, shown before it happens](docs/pictures/review.png) | ![One title, and everything that is tied to it](docs/pictures/title.png) |

## What it works with

- **Torrents and Usenet:** qBittorrent, Transmission, Deluge, rTorrent, ruTorrent, µTorrent, BiglyBT, SABnzbd, NZBGet
- **Collection managers, for movies, shows, music and books:** Radarr, Sonarr, Lidarr, Readarr, Whisparr
- **Movies, shows and music:** Plex, Jellyfin, Emby
- **Books, audiobooks and comics:** Audiobookshelf, Kavita, Komga, Calibre and Calibre-Web, or just a folder
- **Requests and watch history:** Seerr, Overseerr, Jellyseerr, Tautulli, Jellystat
- **Something else?** [You can still connect it](docs/adding-a-service.md)

You do not need all of these. One of them is enough to start, and you can have more than one of each.

## Is it safe?

It deletes files, so it is careful with them. [How it keeps your files safe](docs/safety.md) has the details. In short:

- Nothing is deleted until you have seen exactly what will happen and said yes. If something changes in between, it stops and asks again.
- It only touches the folders you choose.
- When it is not sure about something, it leaves it alone and tells you.
- If the power goes out halfway, it checks what really happened before it goes on.
- It has no account to sign up for and collects nothing about you.

## Everyday commands

| | |
|---|---|
| `outtakarr status` | is it running, and how to open it |
| `outtakarr stop` and `start` | turn it off and on |
| `outtakarr update` | get the newest version and keep your settings |
| `outtakarr backup` and `restore` | save everything to one file, or bring it back |
| `outtakarr uninstall` | remove it; your media stays where it is |

## Getting help

[When something does not work](docs/setup.md#when-something-does-not-work) covers the common problems. For anything else, [open an issue](https://github.com/ispacecase/outtakarr/issues) and say what you expected and what happened. Leave out passwords and keys.

You can also [use it from your own scripts](docs/api.md).

Outtakarr is free software under the [GPL-3.0 license](LICENSE). The Two Readings, in [internal/tale/readings](internal/tale/readings), is © 2026 Cody Ellis, all rights reserved, and is not covered by the GPL.
