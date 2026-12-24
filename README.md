<img src="brand/reclaimarr-banner.jpg" width="100%" alt="Reclaimarr. Delete it once. It's gone everywhere.">

**See what fills your drives, and safely get the space back.**

You delete a torrent, and your free space stays the same. The film in your Plex folder is the same data under a second name, so nothing was really removed. Then Radarr notices the download is gone and fetches it again.

Reclaimarr shows you everything you have on one shelf: who watched it, how much it has been shared, and how much room you would really get back. Pick what can go, look over what will happen, and delete it once. It is then gone everywhere: the torrent, the download, the copy in your library, and the list in Radarr or Sonarr that would bring it back.

![Your collection as a shelf of posters. Push the bookend along it to choose what goes](docs/pictures/shelf.png)

## Install

On the Linux server or seedbox that holds your media, signed in as yourself:

```sh
curl -fsSL https://github.com/ispacecase/reclaimarr/releases/latest/download/install.sh | sh
```

You do not need to be root, and you do not need Docker. It prints an address to open and a code for making your account.

To see it first on a made-up collection, without touching anything of yours:

```sh
curl -fsSL https://github.com/ispacecase/reclaimarr/releases/latest/download/install.sh | sh -s -- demo
```

[More about setting it up](docs/setup.md)

## What it does

- **Tells you the real number.** A film that is stored under three names is counted once, and its space only counts when the last name goes.
- **Keeps what people care about.** Favorites, half-watched shows, open requests, torrents that still have to be shared, and any rule you add.
- **Has a recycle bin.** If you change your mind, it puts back the files, the torrent, and the entry in Radarr or Sonarr together.
- **Finds smaller versions.** Trade a huge film for a smaller one. The old file is kept until the new one has arrived and plays.
- **Finds what was left behind.** Downloads that belong to nothing, the same film twice, and titles that keep coming back.
- **Cleans up by itself, if you want.** It starts by only suggesting. You set the limits, and anyone in the house can object.
- **Is for the whole household.** Others can sign in, see what is leaving soon, and ask to keep it.

| | |
|---|---|
| ![Everything that will happen, shown before it happens](docs/pictures/review.png) | ![One film, and everything that is tied to it](docs/pictures/title.png) |

## What it works with

- **Torrents and Usenet:** qBittorrent, Transmission, Deluge, rTorrent, ruTorrent, µTorrent, BiglyBT, SABnzbd, NZBGet
- **Collection managers:** Radarr, Sonarr, Lidarr, Readarr, Whisparr
- **Media servers:** Plex, Jellyfin, Emby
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
| `reclaimarr status` | is it running, and how to open it |
| `reclaimarr stop` and `start` | turn it off and on |
| `reclaimarr update` | get the newest version and keep your settings |
| `reclaimarr backup` and `restore` | save everything to one file, or bring it back |
| `reclaimarr uninstall` | remove it; your media stays where it is |

## Getting help

[When something does not work](docs/setup.md#when-something-does-not-work) covers the common problems. For anything else, [open an issue](https://github.com/ispacecase/reclaimarr/issues) and say what you expected and what happened. Leave out passwords and keys.

You can also [use it from your own scripts](docs/api.md).

Reclaimarr is free software under the [GPL-3.0 license](LICENSE).
