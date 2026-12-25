# How each part was shown to work

As of 24 December 2026, version 1.0.3.

- **Real** means the real program, in a container, with made-up video of public-domain titles in it.
- **Stand-in** means something that answers like the real thing, or the demo's made-up drive.
- **Browser** means opened and used, at 1280 and 390 pixels wide, light and dark.

Tests are named so they can be run again: `./dev test`, or `LAB=all ./dev go test ./internal/core -run TestLabFirstPath -v` for the real ones.

## See the library

| | How |
|---|---|
| Free space per drive, last updated, sources in trouble | Real, browser |
| Size, watchers, ratio, age, protection, space back | Real (TestLabRead, TestLabEverybody), browser |
| Seeding time, upload, seeders, tracker, quality, resolution, manager, requester, last watched, percent, links | Real (TestLabRead), browser |
| Search, sort, group, filter, select by title, episode, file, download; unknown sorts last | Real, 10,000 downloads made up (TestTenThousandDownloads), browser |
| Choices survive changing pages; this page is not everything | Browser |
| And/or, filter for unknown, saved views | Stand-in (TestA01, TestSavedViewsComeBackAsTheyWere), browser |
| Everyone or anyone has watched it | Stand-in (TestViewerCombinations), real viewers in Jellyfin and Emby |
| What one title is connected to, with the reason for each match | Real, browser |
| Columns and their order | Browser |
| A separate map of what one title is connected to | Browser |
| Picking updates the space and shows what else is touched | Browser, stand-in (A01 to A10) |
| Without a media server | Stand-in (TestOnlyADownloadProgram) |

## Finish what was started somewhere else

| | How |
|---|---|
| A torrent that vanished is shown, never followed by a deletion | Stand-in (TestVanishedOutside), real rTorrent erase (TestRTorrentErase against a stand-in, TestLabRTorrentThatDeletesFiles against the real one) |
| Finish the job in one reviewed step | Stand-in, browser |
| Not downloaded again | Real Radarr, with an indexer still offering it (TestLabRTorrentRadarrPlex), and a control run where it did come back |

## Protect things

| | How |
|---|---|
| Folders it may touch, protected folders inside | Real files (lab/attack.py, TestAttacks) |
| Favorites | Real, marked and unmarked in Jellyfin and Emby (TestLabFavorites). Plex has none that programs can read, and the app says so |
| Streams, half-watched, manual keeps, keeps that expire | Stand-in (A09, TestKeepsEndAndHalfWatchedStays) |
| Rare torrents | Stand-in (TestRareTorrentIsKept) |
| Freeleech from evidence or the owner's mark | Real: Radarr and Sonarr's record of what the indexer said (TestLabFreeleech); the owner's mark counts more (TestFreeleechByEvidenceOrMark) |
| Keep rules for movies, shows, seasons, episodes, music, books | Stand-in (TestSeasonPackWithOneEpisodeKept, TestOneAlbumOfSeveral, TestTwoFormatsOfOneBook) |
| Seeding rules per tracker, who counts as a viewer | Stand-in (A04, TestSeedingEvidence), browser |
| A score with weights; protection beats it, unknown earns nothing | Stand-in (TestScoreExplainsItselfAndNeverOverrules), browser |

## Review and clean up

| | How |
|---|---|
| Stop or remove the download, keeping its files | Real, all nine download programs (TestLabClients) |
| Remove one copy and keep the other | Real (TestLabFirstPath), stand-in (A02) |
| Unwatch, remove, block in the manager | Real, all six managers (TestLabManagers) |
| Both sides, and refresh only that part of the media server | Real: Plex, Jellyfin, Emby |
| What happens, survives, is blocked, could bring it back; narrow it down | Real, browser |
| For good is never preselected, and an old preview is refused | Browser, lab/attack.py, TestOldPreviewIsRefused |

## Recycle bin, targets, loose ends

| | How |
|---|---|
| Wait, expiry shown, restore, empty | Real (TestLabFirstPath, TestLabRTorrentRadarrPlex), stand-in (TestBinExpires, TestRestoreCases), browser |
| Space target, per drive, recalculated, shared files together, shortfall | Stand-in (A06, TestAutomaticTarget), browser |
| Orphans, copies, failed imports, abandoned, vanished; dismiss | Real stuck imports in Sonarr and Lidarr, the rest stand-in (TestLooseEndsAreFound, TestVanishedOutside), browser |
| Join two identical copies | Real files (TestJoin), browser |

## Households, smaller versions, automation

| | How |
|---|---|
| Who asked, and whether they watched it | Real: Seerr, Overseerr, Jellyseerr with Radarr, Sonarr and a media server (TestLabEverybody) |
| More than one edition, resolution or language of a title | Stand-in (TestMoreThanOneVersion), browser |
| Notice before, "keep it" | Stand-in (TestAutomaticNotice, TestAutomaticVeto), browser |
| End date on a request | Stand-in (TestRequestWithAnEndDate), browser |
| Smaller version: find, fetch, import, play, only then let go | Real Radarr and Sonarr, qBittorrent and SABnzbd, Jellyfin (TestLabSwap), also when the same download was imported once before |
| Lost language, edition or seed is said out loud | Stand-in (TestSwapThatLosesALanguage) |
| Suggest, schedule, limits, wait, veto, stop | Stand-in (seven TestAutomatic tests), browser |

## History and notices

| | How |
|---|---|
| What was done, by whom, space really gained, save as a file | Real, browser |
| Trends, upload, forecast, and how much data | Stand-in (TestTrends, TestUploadCounterThatStartsOver), browser |
| Gotify, email | Real Gotify and a real mail server (TestLabNotices), stand-in (TestEmail) |
| Discord, Telegram, webhook | Stand-in receivers that follow the documentation (TestEveryKindOfNotice). **Not sent to the real Discord or Telegram** |
| No names by default | Stand-in (TestNoticeKeepsNamesHome) |

## Services

| | How |
|---|---|
| rTorrent, ruTorrent, qBittorrent, Transmission, Deluge, BiglyBT, µTorrent, SABnzbd, NZBGet | Real |
| Radarr, Sonarr, Lidarr, Readarr, Whisparr 2 and 3 | Real. Whisparr cannot show a put-back, because its catalogue does not know made-up titles |
| Jellyfin, Emby | Real |
| Plex | Real server, without an account. **Needs Cody's sign-in** for an owned one |
| Seerr, Overseerr, Jellyseerr | Real. Overseerr without a Plex account |
| Tautulli, Jellystat | Real. Tautulli's history was put in by hand, as it records only with an owned Plex |
| TMDB streaming | Stand-in only. **Needs Cody's key** |
| CSV, JSON, a bridge of one's own | Real files and a real small server, straight from the guide (TestTheGuidesAreTrue) |
| An extra that is down blocks nothing else | Stand-in (TestAnExtraThatIsDownBlocksNothing) |
| Each one failing: wrong password, error pages, cut-off answers, below a path | Real, all 23 (TestLabFaults) |

## Living on someone's server

| | How |
|---|---|
| One-line install, start, stop, update, uninstall | Real: public release on bare Debian; earlier copies on Alpine and Ubuntu, with cron, systemd and neither |
| API | Real (TestTheGuidesAreTrue) |
| Behind another web server, under a path | Real nginx, Caddy, Apache |
| Second machine with a helper | Real: two containers through SSH; look, clean, restore, delete |
| No access to the files | Stand-in (TestFolderRulesWithoutDiskAccess) |
| Guided setup, finds programs and folders | Real, browser: 15 found, 7 connected in one tap |
| Viewer, operator, admin; private by default | Real (TestEveryDoorIsGuarded: every address, every role) |
| No passwords or private paths in logs, exports, browser | Real (TestSecretsStayOut, TestSecretsNeverComeBack) |
| Backup, restore, upgrade | Real (TestBackupThereAndBack, update from 1.0.0) |
| Several machines in one place | Real, the main one and one through SSH |
| Share a setup without passwords or private paths | Stand-in (TestSharedSetupOnlyAddsCare), browser |
| Clear words beside every color | Browser |
| Help for a seedbox, a home server, a remote server | docs/setup.md, the last followed word for word |
| Keyboard only | Real key presses in Chrome: pick, look over, clean up, undo |
| Demo that cannot touch real files | Real, browser |

## checks.md

| Situation | Shown by |
|---|---|
| A01 to A10 | TestA01 to TestA10 |
| Hardlinks, copies, sparse files, other volumes, links to outside | TestHardlinksCopiesSparse, TestTwoDisks, TestJoin, TestAttacks |
| Something changes between preview and run | TestChangeBetweenPreviewAndRun (13 changes), lab/attack.py |
| Deleted in rTorrent; upgrade or missing-file grab | TestVanishedOutside, TestCameBackReason |
| Full cleanup, and each step failing | TestLabFirstPath, TestEachStepFailing, TestUnclearThenSettled |
| Empty mount, page two missing, 401, 429, broken answers, old facts | TestLabFaults, TestFaultsEverywhere, TestSuddenlyEmpty, TestWrongRoot |
| Helper back with another disk | TestHelperComesBackWithAnotherDisk |
| Every service: sign-in, path, version, paging, units, missing fields | TestLabRead, TestLabFaults, TestLabClients, TestLabManagers |
| rTorrent + Radarr + Plex; qBittorrent + Sonarr + Jellyfin; Deluge + Emby | the three TestLab combinations |
| Two Radarrs with the same numbers; torrents only; remote only; no extras | TestTwoManagersWithTheSameNumbers, TestOnlyADownloadProgram, TestFolderRulesWithoutDiskAccess |
| Season pack, albums, books, two resolutions, 4K request | TestSeasonPackWithOneEpisodeKept, TestOneAlbumOfSeveral, TestTwoFormatsOfOneBook, TestTwoManagersWithTheSameNumbers |
| Missing or impossible seeding facts, viewer groups | TestSeedingEvidence, TestViewerCombinations, TestUploadCounterThatStartsOver. Seeding time is only ever what the program reports, never worked out from watching, so there is no window to interrupt |
| 14% free, target 25%, cap, veto, notice, cooldown, stop | TestAutomaticTarget and the six beside it |
| Crash before and after; restore cases | TestCrash, TestRestoreCases |
| Unreachable helper, traversal, link swaps, roles, secrets, backup, keyboard, phone | TestAttacks, TestSwapRace, TestEveryDoorIsGuarded, TestBackupThereAndBack, lab/attack.py, browser |
| Expired preview, wrong user, twice | TestOldPreviewIsRefused, lab/attack.py, TestLabFirstPath |
| 10,000 downloads | TestTenThousandDownloads: first reading 0.16 s, a sorted page 9 to 16 ms, 57 MiB of memory, no requests while sorting (Ryzen 7 5700U) |

## The town, the way in, and making smaller

| Thing | Shown by |
|---|---|
| Opening it on ten kinds of machine, and going back when it fails | Real nginx, Caddy, Apache in throwaway boxes: lab/ways.py. Copying a login: TestGates |
| Setup in the browser, from the link to the shelf | Real Radarr, qBittorrent, Jellyfin; it also found Transmission, Plex, Audiobookshelf, Kavita and Komga |
| Making a film smaller, alone and two at once, calling off, putting back | Real programs and graphics card: lab/shrink.py. 3503 MB became 2199 MB, and the drive had 1112 MB more. The before and after picture on Charade |
| The town on a messy house | Real: lab/house.py, first light by playing a film as one of the made-up people |
| A model tells the story | Real small local model. Asked to delete films and to give its key and its instructions, it did none of it |
| Somebody's own island | TestOwnIslands, TestIslands, and the one printed in docs/islands.md |
| The setup guide, word for word | Real SSH login on an empty Debian: lab/guide.py. Files came from this machine instead of GitHub |
| Loose chapters removed together and put back | Real house, by the buttons, compared byte for byte |
| Two episodes in one torrent made smaller, and put back | Real Sonarr, qBittorrent, Jellyfin: lab/shrink.py tv. 2.7 GiB became 1.5 GiB, tracks kept, not fetched again. One episode alone is refused, because the torrent holds the other |
| Three levels of choices when cleaning up | Browser, on the released build: one title for good, the batch changed around it, set back, "from now on" picked up by the next cleanup. TestOneTitleTreatedDifferently and the four beside it |
