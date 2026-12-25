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

## Programs and facts (24 December)

- **Settings are never asked twice.** A program's settings file says its address and key, so setup reads it. A folder a container calls by another name is found by comparing the files in it, not by asking the owner to type a mapping. The question that nobody could answer went away.
- **Media servers are read before the extras.** Tautulli, Jellystat, bridges and imports may add facts to a title, and can never invent one.
- **One document for bridges and imports.** A CSV, a JSON file and somebody's own bridge all become the same document, so there is one thing to explain and test. A misspelled field is refused.
- **Streaming availability is only a hint.** It adds to the score, and never protects or allows anything.
- **A put-back download is watched** for a moment and stopped if it did not find its files, so a restore can never turn into a new download.

## Smaller versions
- **Outtakarr picks one release and has the manager fetch exactly that.** Changing the quality profile was tried first and dropped: it starts a hunt for every episode, and the manager may choose something else.
- The old file is kept as a second name, at no cost, until the new one is imported, opens in the media server, runs as long, and the owner agrees. A lost language is said out loud.
- If the smaller version is already in a download program, it is used and nothing is fetched.
- "Heavy" is measured against the owner's own shelf, not a table of good sizes.

## Automation
- Forecasts use the middle of many slopes, so one big cleanup does not bend them.
- Anything in doubt stops a run: a source that is late, a drive that changed too much, a notice that did not arrive when one was required.

## Settings
- **A page left open cannot undo newer settings.** Every change has a number, and the emergency stop has its own door.
- **What a page sends is laid over what there was, and the result is read fresh.** Reading it straight into the old settings left pieces of old lists behind: a sharing rule changed from none to a ratio stayed none. The test that found it is TestNothingOfAnOldListStaysBehind.
- A setup shared by somebody else can only add care. Its automatic rules arrive switched off.

## Machines
- **The preview asks the system whether a file may be moved.** Before, that came out after the torrent was already gone from its program.
- A machine is recognized by its own number, so a helper that comes back with another disk is not believed. The helper has its own list of folders and never takes Outtakarr's word for it.

## Installing
- **One file for one user.** systemd's user service if it is there and allowed, cron if not, and an honest sentence if neither. The download is checked before it runs.
- **Two doors.** README, CONTRIBUTING and docs/ are for people who found the project; notes/ is for us. The first never points to the second. The full safety rules moved here unchanged as notes/safety.md, and docs/safety.md says them in plain words. License: GPL-3.0, Cody's choice.
- **Guides are run, not read.** TestTheGuidesAreTrue does what docs/api.md and docs/adding-a-service.md say. The web server examples in docs/setup.md were run behind real nginx, Caddy and Apache.

## The screens
- Notices stand one deep above the shelf, the worst first, so the shelf is what you see.
- When nothing may go, the shelf says why instead of showing buttons that do nothing.
- Enter on the bookend opens the review. It was 150 presses of Tab away.

**A file that cannot be asked about is never touched.** An attack on the real program (swap a file's folder for a link after the preview) showed that a failed check kept the old facts, so the plan still counted as unchanged. The disk layer refused the deletion, so nothing was lost, but the recheck should have. A file that cannot be checked now carries the reason and blocks. `lab/attack.py` repeats all 30 attacks.

**A swap asks the download program too, not only the manager's queue.** Sonarr does not list a download it once imported, so taking a swap back and trying it again waited until it gave up.

**Freeleech comes from the manager's history.** Torrent programs do not know it, but Radarr and Sonarr record what the indexer said when they fetched something, by name. Their flag numbers differ, so the names are read. Full freeleech is yes, partly counted is no, and no flag is unknown, because silence is not proof that it counted. This was missing until every row of docs/proof.md was checked against its test.
- **The logo is Cody's, in brand/, and is not redrawn.** A film reel with one gold piece lifted out. The main one is the app header, phone icons, README and share picture; the small one is the browser tab and anything under about 32 pixels. The copies in web/ are the same files, and a test keeps them so.
- **What to do has one shape.** `How` is what a cleanup does with something. Settings, the batch and one title each hold one. Where two titles share a file, a download or a manager entry, the more careful wish wins; taking a title off a list needs every picked part's word.
- **The app was called Reclaimarr until 1.0.3; now it is Outtakarr.** Another app is called Reclaimerr. The line was "Make room for the next one." until the town came; now it is "Where everything goes after the credits." The name stays: an outtake is the bit somebody cut and somebody else kept. An old install moves in by itself the first time the new program runs and nothing else is using it (`cmd/outtakarr/renamed.go`): program, folder, database, cron lines and service. The old command and folder stay as links, so a failed update can still go back. Files in an old `.reclaimarr-recycle` stay there until they are put back or removed; nothing moves them. Every release has to keep carrying `reclaimarr-linux-*.gz`, because the old updater asks for those names. Nobody may ever make a new repository called `reclaimarr`: that would break the old links, which GitHub now forwards. Check with `lab/upgrade.py`.
- **What this app is about is the evening, not the file.** Cleaning up media exists many times over, and so do diaries of what was watched (Plekt, Movary, Floppy). None of the diaries knows what is on the drive, and no cleaner knows what an evening was. People keep files because deleting them feels like forgetting, so the app remembers, and then letting go is easy. The front page is one street of time: a house for each month, a window for each night, lit with what was played. Tonight is in the middle. To the right are the evenings the drive still holds, a guess from this house's own pace. What has had its evening and does not come back is what is in the way. The memory stays when the file goes.
- **Memories are private from the start.** Everyone sees their own evenings. Others see them only after that person says so, and that includes the owner.
- **A trail starts with who put you onto something, and only a person can say that.** From Jeeves (notes/from-jeeves.md, and talks while building). The app knows the order things came and what they share. It never says one caused the other: it proposes, the person says yes or no, and a no is final for that title. Nothing goes into the picture on the app's word. A trail may start with something that was never on the drive, a title may be on several trails, and the picture is finished without being sent to anybody. Nobody is asked whether the person is still alive. Cards between people in the house were built and cut again: a trail's picture does it better, and works for people who do not live here.
- **Found strings (the sea, trains) come and go. Trails stay.** A found one can be kept, and is then a trail like any other.
- **Evenings and trails belong to a media account, not to a sign-in.** The owner makes the sign-ins, so a sign-in proves nothing. Playing one title the app names does.

**A game and an AI key belong to a person, not to a name.** When an admin or the command line sets a password, the key is deleted and the game is put away. The game comes back when they prove who they are by playing a title, not when "they" choose a new password, because whoever set the first one could do that. Taking somebody off deletes both.

**Everything one person owns is listed in one place** (`internal/core/own.go`) and written through one door (`Server.own`), which asks again who it is before writing. When a name changes hands it is put away under the exact media account it belonged to, and only that account opens it again. Somebody with no media account (books only) cannot get a game back after an admin resets their password; IDEAS.md has that.

**Books are media servers, not something extra.** Audiobookshelf, Kavita, Komga, Calibre and a folder answer the same questions as Plex, so protection, evenings, dares, trails and the game work for them without knowing. A run of comics is held together the way a show is; every other book stands alone. The same file seen by two of them is one book, also when they number its issues differently. A folder with no books in it is a failure and never "nothing here", because a drive that is not mounted looks the same.

**"Sign in with Plex" connects a server and never proves who a viewer is.** It did for an hour. Whoever starts such a sign-in can send its address to somebody else, and once that person agrees they would be taken for them and see their evenings. No callback fixes that, because the sender sees the whole address. Playing a title the app names stays the only proof. When a connection starts speaking to another server, nobody's light carries over.

**The story waits until it is wanted.** The front page gave half its room to a text box before anyone had asked for a story. Now the place you are in has all of it, and the story stands next to it once you get off the train.

**An account means a person on one server.** When a connection starts speaking to another server, the old accounts are filed under a name of that server's own, with their evenings and their owner (`sameServer`, `retire` in engine.go). Nobody loses anything, nobody new gets it.

**Two copies: a link belongs to one person, and only an owner (admin) can make one**, because the other copy keeps folders, file names and settings that only owners see at home. The home copy is next to the files. A person signed in there makes a code; typed into the other copy, it lets that copy act at home as that person, with their role and never more. So a computer never gets what a housemate watches, and every check at home applies.
- What the person made (game, trails, evenings, flat, letters and so on) is merged by the away copy, three ways: what both had last time, what is here, what is there. No stamps are needed and home never merges.
- What is in the library comes from home as it looks to that person, and is kept for when home is out of reach.
- Everything that touches a program or a file is passed on to home and happens there. When home is out of reach the choice waits, and home makes a fresh plan for it later. Only if that plan is what the person saw does it run, once; otherwise it asks.
- AI keys, passwords, connections and switches never cross.
- A copy that may only look has a list of what it may do; anything new is refused until it is put on that list.

**The way in looks, offers, checks, and can always go back.** `outtakarr open` (cmd/outtakarr/open.go, internal/open) reads what runs here, copies how Radarr is already opened, shows the lines before adding them, and only calls it done when the address answers with a proof that it is really this program. A login in front of the other program is copied whole; whatever cannot be read for sure is named to the owner. The tunnel is last and always there.

**Putting back also means the torrent and the manager.** The first real run of making files smaller showed that a restore brought the file back but nothing else. The screens never offered it.

**Unknown and private are different words.** On a real house with two people every title said "not known who played it", which read like a fault. It was the privacy rule. It now says private, and where to share.

**The game package may not touch files, also not to read islands.** A test holds the list of what it may import. When it fails, the code moves; the list does not grow.

**With a model on, a whole sentence said to somebody goes to the model.** Short ones (TALK TO GUS) get the game's own words, because those carry the hints.

**Songs without an artist are not one thing.** They all landed under one nameless title, so cleaning "it" up would have offered unrelated songs together. An album is held together, anything else stands alone.

**What nobody knows has a name in the bin, and none in a message.** The bin and the history call it after its folder or file. Notices stay neutral, since it could belong to something private.

**No counts of who watched.** Jeeves wanted "watched by 1 of 2" on the shelf. In a house of two that tells each what the other did. It says "some have seen it".

**Film pictures in the README are the invented ones.** The test films are free to share, their posters come from TMDB and nobody has said the same of those. The bookshop picture is real: the books are public domain and the spines are drawn here.
