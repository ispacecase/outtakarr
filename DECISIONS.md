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

## The look (24 December)

- **The first shelf was a shelf of colored spines. Replaced.** The colors came from a hash of the title, so they meant nothing, and at 2,000 titles the spines were too thin to read. Now covers stand face out with the full title under them, and every color comes from a real poster.
- **The bookend takes what it passes.** Before, the page carried its own copy of the engine's picking rule, plus separate lists for skipped and hand-picked titles. One number (how many covers are passed) and one map (what was said by hand) replaced all of it, and the layout code went away because it is now a plain grid.
- **Two views of one drive.** The wall is for people: every cover the same size, a thicker case for a bigger file. The band above it is for space: one line per title, as wide as the space it takes. With 2,000 titles it reads like a movie barcode, and picking an amount took 6 ms.
- **Posters are fetched from the manager or media server that already has them**, shrunk, and kept in the data folder. They stay after the title goes, so the recycle bin and history can still show it. The demo paints its own.
- **Brass is only for the bookend and where you are.** Film titles are set in italics, as in print. The room is dim plum so posters bring the color.
- **Found by using it:** the recycle bin added up every name of a file, and promised 504 GiB where 291 would come back. It now counts each file once.
- **Security review of the web server:** answers to viewers no longer leak hidden columns through search, sort or grouping; login tries are counted before the password is checked; settings are handed out as copies.
