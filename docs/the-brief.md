# Reclaimarr

> This is what Cody asked for, kept as it was written. The front page is now for people who use the app.

A self-hosted app for deciding which media to keep, which downloads can stop seeding, and how much disk space a cleanup would really give back.

## The problem

Someone with a seedbox removes a torrent and its data. The file in the Plex library survives, because it is another hardlink to the same data, so no space comes back. The manager (Radarr, in the case that started this) still lists the movie and may download it again. The same thing happens with shows, music and books, whichever apps they use. Nothing shows them how those pieces connect.

Reclaimarr should let them sort by what has been watched, how well it has seeded, how old it is and how much room it takes, then choose exactly what disappears and see the true result before anything happens.

## What using it is like

Open it and see everything you have in one list, with how big it is, whether it was watched, how well it has seeded and how old it is. Sort and filter it, pick what should go, and see how much space really comes back. Delete it once, and it is gone everywhere you chose: the torrent, the download, the library copy and the manager entry. It is useful the first day, because the media server and torrent client already have this information.

A separate map screen shows how one title connects to its files, torrents, manager, viewers and requests. It is another way to look at the same things, not the main screen.

## What the owner requires

1. **Works with any Arr app and any torrent program**, including more than one of each. No app is the main one. Radarr, rTorrent and Plex are only where the idea came from.
2. **Collects its own data.** No required stats service, cloud account, AI, telemetry or outside database.
3. **The owner stays in control.** Finding, previewing and doing are separate steps, and each system is its own choice.
4. **Runs on a seedbox** as a normal user, with limited access to files and no need for Docker.
5. **Installs in one simple step**, with nothing to compile and no programming language to install first.

## What is up to you

The language, framework, database, architecture, code layout, build order, screen layout, look, colors, icons and artwork. Nothing about those has been decided. Design the interface yourself, and make it something people enjoy using.

You also have creative freedom over what the product is. This brief is where it starts, not the edge of it. See CLAUDE.md.

## Documents

| File | How to use it |
|---|---|
| [docs/what-it-does.md](what-it-does.md) | Everything the finished app should be able to do. It says what, not how. |
| [docs/safety.md](safety.md) | Rules for deleting, restoring and counting space. **These are firm.** This app deletes people's files. |
| [docs/services.md](services.md) | Research notes on each service's API. Leads to check, not a build order. |
| [docs/checks.md](checks.md) | Situations the app must get right, with expected answers for [the sample data](../fixtures/demo.json). |

The sample titles, policies and numbers are made up.
