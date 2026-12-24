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
- **The game** (`internal/tale`): engine, all places and seven reels, tests play it to the end. Voyages to islands (text files in `internal/tale/islands`) keep it going after that. A model can tell the parts nobody wrote (`internal/teller`, `told.go`); not yet tried with a real model.
- **The Two Readings** (`internal/tale/reading.go`): both nights play, tested word for word.
- **The town** (`internal/town`, `internal/server/game.go`): facts and routes exist. **Not drawn yet**; there is no screen for it or the game.
- **Boathouse** (`internal/core/harbour.go`): Topaz's ledger, what came back, what has been kept for years.
- **Not started:** books services (Calibre, Audiobookshelf, Kavita, Komga), Plex sign-in button, two copies in step, screens for making files smaller (the engine is done), guided install, things on the shelf looking like what they are, README story, new name.
- Test library: `python3 lab/shelves.py` fills `.cache/shelves`. The claimed test Plex on port 19401 has to come off Cody's account at the end: `lab/claim.py --remove`.

## Next
The list above, in that order. Then IDEAS.md.
