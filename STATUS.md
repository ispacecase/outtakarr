# Status

Updated 24 December 2026. The app is **not finished**. Read DECISIONS.md next.

## Works
- Safe cleanup engine: preview, recheck, run, recycle bin, restore, recovery after a crash. Proven on the demo's made-up drive.
- All nine download programs, on real software. Radarr, Sonarr, Lidarr and both Whisparrs, on real software. Jellyfin, in the first full path.
- Screens, in the demo only: shelf, title page, review, cleanup, library, loose ends, recycle bin, history.

## Owed checks
- Covers: real Radarr gave all five of its posters. Not yet proven from Jellyfin, Emby or the other managers.
- Rerun after engine changes: `TestLabRTorrentThatDeletesFiles`, `TestLabFirstPath`, Readarr and Whisparr. Run `python3 lab/lab.py setup <name>` first.
- "Does not download again" while an indexer still offers it.
- Loose ends and history have not been looked at since the redesign.

## Missing, in this order
1. Settings, sign-in and guided setup screens, and the real `serve` command. Today only `reclaimarr demo` runs.
2. Plex, Emby, Seerr, Overseerr, Jellyseerr, Tautulli, Jellystat, TMDB, CSV/JSON import, a way to add a service.
3. Remote helper, automation, notices, smaller versions, trends, households.
4. One-step install, guides, releases, backup and restore.
5. Remaining cases in docs/checks.md, attempts to break docs/safety.md, final checklist.

Cody will be needed for a Plex account and a TMDB key.
