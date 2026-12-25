# Status

Updated 24 December 2026. The cleanup app in what-it-does.md is built and released. [proof.md](proof.md) says, item by item, how each one was shown to work. Read DECISIONS.md next.

## Works
- The whole job on real programs: preview, clean up once, gone everywhere, not downloaded again while an indexer still offers it, space measured back, restore from the recycle bin.
- All 23 services in the list run against the real program. TMDB is the exception; see below.
- One-line install from the public release, update, uninstall, backup and restore, a helper on a second machine through SSH.
- Every screen looked at in a browser at computer and phone size, in light and dark. A cleanup and its undo done by keyboard alone.

## Not finished, because only Cody can do it
- **Plex with an account.** Tested on a real Plex server that belongs to nobody. Signing one in would also let Tautulli and Overseerr be tested with a claimed server and real viewers.
- **TMDB streaming availability.** Tested with a stand-in only. It needs a free TMDB key.

## Good to know
- Real programs in the lab hold made-up video of public-domain titles. `python3 lab/lab.py up` starts them, `down --data` removes them.
- Lab tests use up their samples. Run `python3 lab/refill.py` or `lab.py setup <name>` before running one again.
- Discord and Telegram messages were sent to a stand-in that checks them, not to the real services. Gotify and email went to real servers.

## In the middle of (24 December, evening)
What Cody wants now is in what-cody-wants-now.md. Done means on `main`.
- **The town** is the front page and is drawn from what is there (`web/draw.js`, `town.js`, `within.js`); the game is played in it by clicking or typing (`internal/tale`). Looked at with the demo only. TV mode, letters and dragging in the flat have not been tried by hand.
- **A model telling the story** (`internal/teller`, `told.go`): not yet tried with a real model.
- **Books** (`internal/adapter/readers.go`, `shelves.go`): Audiobookshelf, Kavita and Komga against the real programs, a folder and a real Calibre library on disk. `lab/books.py up`, then `prove`: one library out of five, a book somebody is in the middle of stays, a real let-go and a real way back. Calibre-Web's app.db was made by a real one. Komga and Kavita only say what the owner of the key has read.
- **Things look like what they are** in every list: cases, box sets, jewel boxes, spines, staples. The bookshop is a bookcase.
- **Making files smaller:** the engine is done, there are no screens.
- **Sign in with Plex** (`internal/adapter/plextv.go`): the slip comes from the real plex.tv, the connection was made to the real test server; the list of servers in between was a stand-in, so nothing else on Cody's account was read. Nobody has pressed the button and signed in for real yet.
- **Two copies** (`internal/server/link.go`, `internal/core/away.go`, Settings, Another copy): `lab/two.py` proves it with two real processes on the real book programs and the test Plex, including a cleanup decided while the road was closed, clips and covers from home, and going apart. Not tried between two different machines.
- **Not started:** guided install, README story.
- Test library: `python3 lab/shelves.py` fills `.cache/shelves`. The claimed test Plex on port 19401 has to come off Cody's account at the end: `lab/claim.py --remove`.

## Next
The list above, in that order. Then IDEAS.md.
