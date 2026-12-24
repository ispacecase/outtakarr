# Decisions

Newest at the bottom of each section. Says what was chosen, why, and what failed.

## Shape
- **One program file, written in Go.** It needs nothing installed, runs as a normal user, and the web interface and database are inside it. Built in a throwaway container by `./dev build`, so not even the developer needs Go.
- **SQLite inside the program, no outside database.** Settings, last good information, plans and history live in one folder.
- **Interface is plain JavaScript with no build step.** Less to break, small enough for a phone over SSH tunnel.
- **All sources become the same shapes** (job, title, watch, request) before any decision is made. Nothing in the planning code knows the name of any service.
- **A file is its data, not its path.** Paths pointing at the same data are found by device and inode number. A path is identified by its folder's inode plus its name, so seeing one folder through two mounts never counts twice.

## Safety
- **Files are never deleted directly.** Even a permanent delete first moves the file into a private folder on the same disk, checks it is still the exact file that was previewed, and only then removes it. If it is not, it goes back.
- **Folders are walked one step at a time without following links,** holding each folder open, for deleting and for restoring.
- **Every outside change is written down before it happens,** with a way to check afterwards whether it happened.
- **A seeding rule must exist before a download can be removed,** even if the rule is "none". Unknown is not permission.

## Lab
- Real apps in containers, real public-domain titles (so managers find metadata), made-up video. `lab/hub.py` stands in for a tracker, an indexer, a Usenet server and notification receivers.
- qBittorrent refuses logins when its outside port differs from its inside port. The lab uses the same port on both sides, and the app explains it in the connection test.
