# Working on Reclaimarr

Read README.md first. The full scope is in docs/what-it-does.md. You own the design and engineering decisions.

An earlier attempt went wide across 27 connections, was declared complete, and turned out to have gaps in the part that deletes and restores files. These rules exist because of that.

- **Finish one path before widening.** Get one torrent client, one manager and one media server working together all the way through, including a real cleanup and a real restore on throwaway files. Then add the rest. Choose the order yourself.
- **Prove it with real software that has data in it.** Run services in disposable containers with made-up media. An empty server or a mock shows less, so say which one you used.
- **Check each piece before starting the next.** Have something other than the author check it against the docs, such as a fresh subagent. Do not save checking for the end.
- **Never call something done that is not.** Say plainly what works, what was only tested with fakes, and what is missing.
- **Commit every working piece** to the local Git repository. Do not push or publish unless Cody asks.
- **Keep STATUS.md under one page:** what works, what does not, what is next. Replace old text instead of adding to it.
- **Watch the cost.** If a stretch of work uses a lot and changes little, stop and tell Cody.

Never test on real media, real accounts or real passwords. Use temporary folders and disposable containers, and remove only what you created.

Cody directs the project and does not write code, so explain choices in plain language. Ask him only about things that change what the app does for its user.
