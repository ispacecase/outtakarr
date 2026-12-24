# Situations to get right

Load fixtures/demo.json with its fixed UTC clock. Sizes are allocated GiB for synthetic ordinary files. Each paths key represents one distinct directory entry. Jobs reference those keys. The demo policy is fictional and uses client ratio only. The standard full plan detaches selected jobs, unmonitors managed items and permanently unlinks all their selected paths in simulation only. A retained job requires its path.

| Case | Action | Expected result |
|---|---|---|
| A01 | Apply “Watched and seeded” | Northbound and Glass Harbor only. Unknown viewer data does not pass. |
| A02 | Northbound, detach only or remove just one path | 0 GiB. Show the surviving entry or both entries. |
| A03 | Northbound, full plan | 8 GiB estimated on pool A, never 16. Same-volume quarantine defers the 8. |
| A04 | Low Tide, remove the download path | Refuse. Two jobs share it and LT2 fails the ratio rule. The library link alone cannot satisfy LT2. |
| A05 | Glass Harbor, both paths | Independent copies total 12 GiB on pool A. Offer verification before repair. |
| A06 | Select A01 results together | 20 GiB. With target 21 report 1 GiB short. Do not relax protections. |
| A07 | Signal Hill | Watch state unknown. Never convert to unwatched or eligible. |
| A08 | Last Ferry | Third link unlocated. Show 0 immediate bytes for known paths and block unattended removal. |
| A09 | Dawn Patrol | Active playback blocks cleanup even though ratio passes. |
| A10 | Select both Northbound paths through duplicate UI rows | Count 8 GiB once. A second mount alias must not increase link coverage. |

## Integration and failure cases

- Create two paths with a real hardlink in a temporary directory. Compare device, inode, link count and allocated blocks. Unlink one test entry and verify readable content in the other. Include separate equal-content copies, unequal same-size copies, sparse files, multiple volumes and a symlink pointing outside the root.
- Replace a path, change monitoring, start playback, add a cross-seed or change policy between preview and execution. Each invalidates the plan before affected writes. Reject expired plans, wrong users and duplicate submissions.
- Simulate an external rTorrent deletion while the Plex path and Radarr record survive. Record the mismatch. No unsolicited cascade. Distinguish a subsequent quality upgrade from a missing-file grab using history, and leave unexplained events unknown.
- Verify safe full cleanup with two paths and one manager. Check unmonitor first, job removed with data retained, both selected entries gone, exclusion applied only when chosen, scoped refresh and unrelated files untouched. Simulate failure of each step. An ambiguous timeout triggers reconciliation before retry.
- Change the download root to an empty mount, truncate page two, return 401, 429, malformed JSON, XML-RPC fault, HTML login, HTTP 200 with RPC error and stale snapshots. Preserve prior inventory and disable unsafe steps. Test agent reconnect with changed volume identity.
- For each profile in 03 test authentication, base path, version negotiation, paging, units, missing fields and a negative capability. Verify every supported mutation against disposable data. Check logs, exports, traces and browser responses for secret leakage.
- Exercise rTorrent + Radarr + Plex, qBittorrent + Sonarr + Jellyfin, Deluge + Emby, two Radarr instances with identical numeric IDs, a torrent-only install and API-only remote access. Run with both stats importers absent.
- For a season pack and a file spanning episodes, protect one episode. Reject any action affecting it. Repeat with multiple music albums, book editions and two resolutions. A pending 4K request must not attach to the wrong edition.
- Simulate an interrupted observation window, reset upload counter, missing tracker credit and zero denominator ratio. No invented time or compliance. Test every/any viewer combinations including inaccessible users and empty groups.
- Simulate 14% free on a 100 GiB pool with a 25% target. Require 11 GiB. Verify cap, veto, failed notice, cooldown, emergency stop, repeated triggers and concurrent jobs. A different pool cannot satisfy this target.
- Crash after recording intent and again after external success. Restart and reconcile without repeating a destructive action. Test occupied restore destination, expired trash, unavailable backup and partial restoration. Keep permanent losses visible.
- Test inaccessible remote agent, path traversal, symlink swaps, permission denial, role isolation, credential redaction, configuration round trip, backup migration and restore. Exercise keyboard-only use and a narrow mobile viewport.
- Generate a synthetic 10,000-job inventory. Record cold sync duration, memory, query latency and collector request count. Verify paging and no per-row network requests during sorting. Report measurements with hardware details.

