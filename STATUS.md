# Status

Updated 24 December 2026. Everything in docs/what-it-does.md is built. [docs/proof.md](docs/proof.md) says, item by item, how each one was shown to work. Read DECISIONS.md next.

## Works
- The whole job on real programs: preview, clean up once, gone everywhere, not downloaded again while an indexer still offers it, space measured back, restore from the recycle bin.
- All 23 services in the list run against the real program. TMDB is the exception; see below.
- One-line install from the public release, update, uninstall, backup and restore, a helper on a second machine through SSH.
- Every screen looked at in a browser at computer and phone size, in light and dark. A cleanup and its undo done by keyboard alone.

## Not finished, because only Cody can do it
- **Plex with an account.** Tested on a real Plex server that belongs to nobody. Signing one in would also let Tautulli and Overseerr be tested with a claimed server and real viewers.
- **TMDB streaming availability.** Tested with a stand-in only. It needs a free TMDB key.
- **A license.** The repository is public but says nothing about what others may do with it.

## Good to know
- Real programs in the lab hold made-up video of public-domain titles. `python3 lab/lab.py up` starts them, `down --data` removes them.
- Lab tests use up their samples. Run `python3 lab/refill.py` or `lab.py setup <name>` before running one again.
- Discord and Telegram messages were sent to a stand-in that checks them, not to the real services. Gotify and email went to real servers.

## Next
IDEAS.md.
