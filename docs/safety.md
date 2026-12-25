# How Outtakarr keeps your files safe

Outtakarr deletes files, and a file that is gone may be gone for good. This is what it promises, and what it cannot.

## Before anything happens

- **You see it first.** Every cleanup starts with a list of each step: which files, which torrents, what changes in your collection manager, and what stays. Looking never changes anything.
- **You agree to that list and nothing else.** Right before each step it looks again. If a file changed, somebody pressed play, or a rule was added, it stops and shows you the new list.
- **Deleting for good asks one more time.** You have to tick that you know the files cannot be put back, also when that is what you usually choose.

## What it will not delete

- Anything outside the folders you chose. It does not follow links that lead out of them.
- Anything that is being watched, downloaded or unpacked right now.
- Favorites, things you marked to keep, and anything one of your rules protects.
- A torrent that still has to be shared, or a file that another torrent still needs.
- Anything it is unsure about. If your media server does not answer, a title counts as “I do not know who played it”, never as “nobody played it”.

You can change your own rules, but no score or setting goes around them.

## How it counts space

The same file can have several names. That is how something can be in your downloads and in your library without using room twice.

| You remove | You get back |
|---|---|
| The torrent, and keep its files | Nothing |
| Only the copy in your downloads | Nothing. The library still has the file |
| Only the copy in your library | Nothing. The download still has it |
| Every copy, for good | The full size, once |
| Every copy, to the recycle bin | Nothing yet. The space comes back when the bin is emptied |

When it cannot promise a number, it says “unsure” and leaves that out of the total.

## The recycle bin

It sits on the same drive as your files, so moving something there is quick and does not free any space. After two weeks, or the time you set, it is emptied by itself. Until then you can put everything back: the files under the names they had, the torrent, and the entry in Radarr or Sonarr. It never replaces a file that has taken the old place since.

What it cannot bring back is anything that was deleted for good.

## Making a file smaller

It can turn a file you already have into a smaller one. **Some quality is lost, and that does not come back**, so it asks first and shows you a moment of your own film both ways.

- It needs room for both files, and checks that before it starts.
- The original stays where it is until the new one is finished, plays from start to end, and has the same length, sound tracks and subtitles. Then the original goes to the recycle bin, unless you chose to delete it.
- Deleting it only happens after your media server or manager has taken the new one in.
- A changed file cannot be shared any more. If its torrent still has to be, it waits, and says that no space comes back before then.
- Your manager keeps the title but stops looking for a bigger version.

## If something goes wrong halfway

It writes down each step before it does it. After a crash or a power cut it first checks what really happened, and does not simply try again. If one step fails, it stops there and tells you exactly what was done and what was not.

## Who can do what

- Nobody can use it without an account, and the first one needs the code that the install shows you.
- You decide who may only look, who may clean up, and who may change settings.
- It listens to its own machine only, unless you choose otherwise.
- Passwords and keys are stored encrypted and never shown again.
- Nothing about you or your collection is sent anywhere, unless you turn on something that needs it, such as notices to your phone.

## What people watch

- What somebody watched is shown to that person only, unless they choose to share it with the house. That goes for owners too: until then the app says it is private, and still keeps anything somebody is part way through.
- The town and the game can only look. Nothing in them can remove, move or change a file.
- An AI is off until you turn it on for yourself. It can only tell the story: it cannot reach files or settings. A company's AI is sent what is in your library and what you type. A model on your own machine sends nothing out. The key is stored encrypted and never shown again.

## If you have two copies

- **Only one of them has hands.** The copy next to your files does all the cleaning up. The other one has no folders and no programs, so there is nothing it could delete.
- **Something you decide while home is out of reach waits.** When both meet again, home looks at every file afresh. Only if that gives exactly what you agreed to does it happen, and only once. Otherwise it waits until you have looked again. After a week it is dropped.
- **The code that joins them works once, for a quarter of an hour.** Only an owner can make one, and you can take a copy off the list at any time. It gets in as you, so somebody else's private evenings never go across.
- **Keys and passwords never cross.** Neither do the keys of your programs, or of an AI.
- The other copy keeps names, sizes and covers of what is in your library, so take as good care of that computer as of this one. It only joins over https, inside your own network, or through a tunnel.

## What it cannot promise

- Some drives share data between files in ways a program cannot see, for example snapshots. The space can then come back later, or not at all.
- If you delete files yourself or with another program, Outtakarr can only tell you afterwards.
- It can tell you that a torrent met the sharing rules you set. It cannot promise what a website thinks of it.
- It is not a backup. Keep one of anything you could not replace.
