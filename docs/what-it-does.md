# What Reclaimarr does

This is everything asked for so far. It describes results. How to build them and how they look is open.

## The everyday question

"I need 50 GiB tonight. Which movies have we finished, which torrents have met my rules, and what will I lose?"

Answering that should be quick, on a computer or a phone.

## See the library

- Show free space per storage pool, when each source last updated, and which sources are having trouble.
- For each title, make available: size, who has watched it, ratio, age since completion, what protects it, and estimated space back. Also seeding time, upload activity, seeders, tracker, quality, resolution, manager status, who requested it, last watched, percent watched and link count.
- Search, sort, group, filter and select by title, episode, release or download. Unknown values sort last. Selections survive moving between pages, and selecting this page is distinct from selecting everything that matches.
- Combine filters with and/or, filter for unknowns, and save named views.
- Support "everyone has watched it" and "anyone has watched it" as separate choices.
- The library list is the main screen. A separate map screen shows what one title is connected to.
- Choose which columns to show, and their order.
- Selecting any piece of a title updates the space that would come back and shows what else is affected.
- Trace a title to its editions, files, paths, downloads, tracker rules, requests and viewers, with the evidence behind each match.
- Work without a media server. Torrent-only setups simply have no watch information.

## Finish what was started somewhere else

This is the problem that started the project. Someone deletes a torrent in their torrent client, but the library copy stays, the manager still lists it, and it downloads again.

When that happens, show it and offer to finish the job in one reviewed step: the library file, the manager entry, and stopping it from downloading again. Never do it automatically just because the torrent vanished.

## Protect things

- The owner chooses in Settings which folders Reclaimarr can touch, and can protect folders inside those. Protected folders are never changed.
- Favorites, active streams, things being watched and manual keeps are protected by default. Keeps can expire.
- Rare torrents with few seeders can be protected.
- Track freeleech torrents separately, using the tracker's own evidence or the owner's mark. Otherwise it is unknown.
- Movies, shows, seasons, episodes, music and books can each have their own keep rules.
- Set seeding rules per tracker, and who counts as a viewer.
- An optional, explainable score helps rank candidates. The owner can change its weights. Protections always beat the score, and unknown facts earn nothing.

## Review and clean up

Each of these is a separate choice:

- Stop seeding, or remove the download job, while keeping the data.
- Remove the download copy and keep the library copy.
- Remove the library copy and keep seeding.
- Remove or stop monitoring the title in its manager, and optionally stop it from being added again.
- Clean up both sides and refresh the affected part of the media library.

Always show what will happen, what will survive, what is blocked and why, and what could bring the title back. Let people narrow the choice. Permanent deletion is never preselected, and "delete everything" is never the only easy option.

## Recycle bin

Removed files can wait in a recycle bin for as long as the owner chooses before they are really gone. Show what is in it, when each item expires, and that its space has not come back yet. Restore from it, or empty it as a separate step.

## Reach a target

Enter an amount to free, or a percentage per pool. Suggest what to remove, recalculate after each pick, and handle titles that only free space together. If the target can't be reached safely, show the shortfall.

## Look for trouble

Find orphans, duplicates, failed imports, abandoned downloads and downloads that vanished outside Reclaimarr. Let the owner investigate or dismiss them. Offer to turn identical copies back into one shared file.

## Households

Respect who requested something. Show whether the person who asked for it has watched it. Give notice before removal and allow requests to keep it. A request can have an end date, after which it is suggested for removal.

## Smaller versions

Suggest smaller replacements, and extra editions, resolutions or audio tracks to review. When the owner approves a replacement, have whichever manager handles that title get it. Confirm the new file imported and plays before suggesting the old one goes. Never quietly give up language tracks, editions or active seeds.

## Automation

Manual first, suggestions next, schedules last and only when turned on. Include limits, a waiting period, a way to veto, and an emergency stop.

## History and notices

- Show every action, who did it, what succeeded or failed, how to recover, and the space actually gained.
- Save the record of any cleanup as a file.
- Show storage trends, upload efficiency and forecasts, with how much data they rest on.
- Offer webhooks, Discord, Telegram, Gotify and email. Keep personal watch history out of notices by default.

## Services

This is the starting list, not the limit. The aim is any Arr app and any torrent program, and several of each at once.

- **Downloads:** rTorrent, ruTorrent, qBittorrent, Transmission, Deluge, BiglyBT, µTorrent, SABnzbd, NZBGet
- **Managers:** Radarr, Sonarr, Lidarr, Readarr, Whisparr (both its series and movie versions)
- **Media servers:** Plex, Jellyfin, Emby
- **Requests:** Seerr, Overseerr, Jellyseerr
- **Optional extras:** Tautulli and Jellystat history, TMDB streaming availability

An optional extra being down must never block anything unrelated. Provide a documented way for others to add a service, and CSV or JSON import for ones that aren't supported.

## Living on someone's server

- Install in one simple step that also works over SSH from a phone. No root, Docker, compiling or programming language needed. Starting, stopping, updating and uninstalling are just as simple.
- Provide an API so other tools can work with it.
- Run without root, behind a reverse proxy subpath if needed. Containers are optional.
- Work with a remote seedbox, including when file access is limited or missing. If a helper runs on the remote machine, it can only reach folders and actions the owner allowed.
- Guided setup that tests a connection and explains what works. Setup never tests deletion.
- Local sign-in with viewer, operator and admin access. Private to the machine by default.
- Keep passwords, tokens, tracker keys and private paths out of logs, exports and the browser.
- Manage several servers from one place.
- Backup, restore and upgrades that keep settings.
- Share a setup with someone else as a file, with no passwords, tokens or private paths in it.
- Usable by keyboard and on a phone, with clear text alongside any color.
- A demo that runs on the sample data and can never touch real files.
- Plain setup help for a seedbox, a home server and a remote server.
