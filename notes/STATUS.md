# Status

Updated 24 December 2026. Released: 2.0.0. The container images from testing stay until Cody says otherwise. [proof.md](proof.md) says, item by item, how each thing was shown to work. Read DECISIONS.md next.

## Works
- The whole cleanup on real programs: preview, clean up once, gone everywhere, not downloaded again, space measured back, restore (files, torrent and manager entry).
- All services in the list against the real program, books and comics included. TMDB is the exception.
- **Getting going:** one install line, then it finds how this machine can be opened (`outtakarr open`), and the page finds programs and folders, checks everything and ends at the shelf. `lab/ways.py` walks ten kinds of machine. Tailscale and a real seedbox host have not been tried.
- **Making a file smaller:** `lab/shrink.py prove` on real qBittorrent, Radarr and Jellyfin with a graphics card, alone and as a batch, calling off, pausing and putting back. `lab/shrink.py tv` does the same with real Sonarr and two episodes in one torrent.
- **The town and the game** on a real house (`lab/house.py up`): Jellyfin with two made-up people and two years of history, plus the three book programs. First light took 15 seconds.
- **A model telling the story:** with a real small model on this machine (Qwen 2.5 3B, llama.cpp). It told, kept the key, deleted nothing, gave no ending away. No company's model has been tried.
- **Two copies**, `lab/two.py`. Not tried between two different machines.
- **Hostile things** get nowhere: `lab/attack.py`, 48 tries, among them a storyteller that means harm.
- **The setup guide** is followed word for word by `lab/guide.py`, over a real SSH login and through the tunnel it prints. **Updating from 1.0.3** four ways: `lab/upgrade.py`.
- **Islands** anybody can write: docs/islands.md, `outtakarr island`.

## Not finished, because only Cody can do it
- **TMDB streaming availability** needs a free key. **Discord and Telegram** were only sent to a stand-in.
- **Pressing "Sign in with Plex"** himself. The parts were tested; nobody signed in through the button.
- The share picture (brand/outtakarr-social.png) is uploaded by hand in the repository's settings.

## Good to know
- Real programs in the lab hold made-up video of public-domain titles. `python3 lab/lab.py up` starts them, `down --data` removes them.
- Lab tests use up their samples. Run `python3 lab/refill.py` or `lab.py setup <name>` before running one again.
- Discord and Telegram messages were sent to a stand-in that checks them, not to the real services. Gotify and email went to real servers.
- `python3 lab/shelves.py` fills `.cache/shelves` with things that are free to share.

## Next
Letters and dragging in the flat by hand; then IDEAS.md.
