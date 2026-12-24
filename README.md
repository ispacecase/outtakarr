# Reclaimarr

**See what fills your drives, and safely get the space back.**

You delete a torrent and nothing happens to your free space, because the film in your Plex folder is the same data under a second name. Radarr still wants the film, so it downloads it again.

Reclaimarr knows how those pieces hang together. It puts everything you have on one shelf, with who watched it, how well it has seeded and how much room it *really* gives back. Pick what can go, look at exactly what will happen, and delete it once: the torrent, the download, the library copy and the manager's entry.

![The shelf, with a bookend you push to make room](docs/pictures/shelf.png)

## Install

On the Linux machine or seedbox that has your media, as your normal user:

```sh
curl -fsSL https://github.com/ispacecase/reclaimarr/releases/latest/download/install.sh | sh
```

No root, no Docker, nothing to compile. It starts right away and prints the address to open and a code for making your account. Setup then walks you through the rest. It only reads; nothing is ever deleted to test something.

Want to look first? This shows it on a made-up drive and touches nothing real:

```sh
curl -fsSL https://github.com/ispacecase/reclaimarr/releases/latest/download/install.sh | sh -s -- demo
```

**[Setup for a seedbox, a home server or a server far away](docs/setup.md)**

## What it works with

- **Downloads:** qBittorrent, Transmission, Deluge, rTorrent, ruTorrent, µTorrent, BiglyBT, SABnzbd, NZBGet
- **Managers:** Radarr, Sonarr, Lidarr, Readarr, Whisparr 2 and 3
- **Media servers:** Plex, Jellyfin, Emby
- **Requests and history:** Seerr, Overseerr, Jellyseerr, Tautulli, Jellystat
- **Anything else:** [a file you export, or a small bridge](docs/adding-a-service.md)

Use one or all of them, and more than one of each. None is required; a torrent program alone is enough to start.

## What it does

- **The shelf.** Your collection by its own posters. Push the bookend until enough room is free, and take back anything you want to keep.
- **One honest number.** A file with three names counts once, and only when its last name goes. What nobody can promise is called unsure.
- **Things people love stay.** Favorites, half-watched shows, open requests, rules you set, and torrents that still have to seed.
- **A recycle bin** that puts back the files, the torrent and the manager's entry together.
- **Smaller versions.** Swap a huge film for a smaller one. The old file waits until the new one has arrived and played.
- **Loose ends.** Downloads nobody claims, the same film twice, imports that got stuck, titles that keep coming back.
- **Automatic cleanup, if you want it.** It starts as suggestions only. You set the limits, everyone gets to object, and there is one button that stops it all.
- **For a household.** Others can sign in, see what is leaving soon and say “keep this”.

| | |
|---|---|
| ![What will happen, before it happens](docs/pictures/review.png) | ![One title and everything tied to it](docs/pictures/title.png) |

## Is it safe?

It deletes files, so this got the most work. [The rules](docs/safety.md) are short, and tests try to break each of them:

- Nothing happens without a preview, and every step is checked again right before it runs. If anything changed, it stops and shows you the new picture.
- It can only reach the folders you chose. Links that lead outside are never followed.
- What it does not know, it does not assume. Unknown is never a reason to delete.
- If it crashes halfway, it finds out what really happened before doing anything else.
- No account, no statistics, no cloud. Nothing leaves your server unless you turn on notices or streaming lookups yourself.

## Everyday commands

| | |
|---|---|
| `reclaimarr status` | is it running, and where |
| `reclaimarr stop`, `start` | also after a restart |
| `reclaimarr update` | the newest version, with your settings |
| `reclaimarr backup`, `restore` | everything in one file |
| `reclaimarr uninstall` | your media is not touched |

## More

[Setup](docs/setup.md), [Adding a service](docs/adding-a-service.md), [Using it from other tools](docs/api.md), [Safety rules](docs/safety.md)

Building on it? Start with [what the app should do](docs/what-it-does.md), [the brief it grew from](docs/the-brief.md), [decisions](DECISIONS.md) and [where things stand](STATUS.md). `./dev build` needs only Docker.
