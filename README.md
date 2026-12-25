<img src="brand/outtakarr-banner.jpg" width="100%" alt="Outtakarr. Where everything goes after the credits. A small town by the sea at night, with a hotel, a cinema and lit windows.">

Outtakarr runs next to Plex, Jellyfin, Radarr, your torrent client and the rest, and does two things none of them do.

- **It safely gets your space back.** It shows what is really filling your drives. When you say something can go, it goes everywhere at once: the download, the library, and the app that would have fetched it again.
- **It remembers.** Every movie, show, album and book you have moves into a small town by the sea. The cinema shows what you own. Each lit window is an evening you spent. There is a whole text adventure in it, made out of your own shelves.

Self-hosted, one file, free.

## How this happened

I got mad because Radarr kept downloading movies I had already deleted. So I started a cleanup tool.

Then we noticed something. Radarr gets things. Plex plays things. Nothing *remembers* them.

Then it got out of hand. There is a lighthouse now. There is a Municipal Museum of Extremely Specific Things. The sea rises when the drive fills up. Four of us did this: me, Claude, another Claude in the app next door, and Jeeves, who is ChatGPT and knew exactly what he was doing.

It still stops Radarr from downloading the movie again.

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

## The town

![The town at night. The cinema shows what you own, and each window is an evening](docs/pictures/town.png)

- **Walk around in it, or type.** `LOOK`, `GO NORTH`, `TAKE THE UMBRELLA`. Clicking and typing are the same world. Everybody's game is different, because everybody's shelves are.
- **It uses the real thing.** A record in the game plays the record. A clip is from your film, and never from past where you stopped. Sound stays off until you turn it on.
- **It does not end.** Finishing the story is what opens the sea. There is always another island, and [you can write one](docs/islands.md).
- **It is complete without an AI.** If you want one, bring your own key from any company, or a model on your own machine. Then you can say anything at all, and it goes places nobody wrote. It only tells the story. It cannot touch a file or a setting.
- **Everyone in the house has their own.** What you watched is yours. Nobody sees it unless you say so.
- **Leave it on the TV.** The town drifts by, in the light of whatever hour it is.

Nothing in the town can delete anything, and nothing in it keeps score.

<img src="docs/pictures/books.png" width="620" alt="The bookshop. Books from Kavita, Komga, Calibre or a folder stand by author, and a book you finished has a creased back">

## Making room

![Your collection as a shelf. Push the bookend along it to choose what goes](docs/pictures/shelf.png)

- **Tells you the real number.** Something stored under three names is counted once, and its space only counts when the last name goes.
- **Keeps what people care about.** Favorites, anything somebody is part way through, open requests, torrents that still have to be shared, and any rule you add.
- **Has a recycle bin.** If you change your mind, it puts back the files, the torrent, and the entry in your collection manager together.
- **Finds smaller versions.** Trade something huge for a smaller copy of the same thing. The old file is kept until the new one has arrived and plays. Or it makes your own file smaller, on the graphics card if there is one.
- **Finds what was left behind.** Downloads that belong to nothing, the same thing twice, and titles that keep coming back.
- **Cleans up by itself, if you want.** It starts by only suggesting. You set the limits, and anyone in the house can object.
- **Is for the whole household.** Others can sign in, see what is leaving soon, and ask to keep it.
- **Can live in two places.** One copy next to the files, one on your own computer, and they feel like one. Only the one next to the files can clean up.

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
- It has no account to sign up for and collects nothing about you. If you connect an AI company, that company is sent what is in your library, and it says so before you do.

## Everyday commands

| | |
|---|---|
| `outtakarr status` | is it running, and how to open it |
| `outtakarr open` | choose another way to open it |
| `outtakarr stop` and `start` | turn it off and on |
| `outtakarr update` | get the newest version and keep your settings |
| `outtakarr backup` and `restore` | save everything to one file, or bring it back |
| `outtakarr uninstall` | remove it; your media stays where it is |

## Getting help

[When something does not work](docs/setup.md#when-something-does-not-work) covers the common problems. For anything else, [open an issue](https://github.com/ispacecase/outtakarr/issues) and say what you expected and what happened. Leave out passwords and keys.

You can also [use it from your own scripts](docs/api.md).

Outtakarr is free software under the [GPL-3.0 license](LICENSE). The Two Readings, in [internal/tale/readings](internal/tale/readings), is © 2026 Cody Ellis, all rights reserved, and is not covered by the GPL.
