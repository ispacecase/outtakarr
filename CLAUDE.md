# Working on Reclaimarr

Read README.md first. The full scope is in docs/what-it-does.md. You own the design and engineering decisions.

## Freedom

- **The documents say what Cody wants, not how to build it.** If an approach is not working, find out why and do it a better way. Never keep forcing one because a document suggested it. What you learn by building beats what a document guessed. The rules in docs/safety.md stay firm.
- **You have creative freedom while you build, not only at the end.** As the pieces connect, notice what becomes possible that nobody asked for, and follow what excites you. If it is small, build it right then. If it is big, write it in IDEAS.md with what sparked it, and keep going. The look, feel, names and personality are yours too.
- **Mark your own ideas.** Start the commit message with "Idea:" when something came from you and not the brief, and say what connection led you there.

## Picking up where the last session stopped

- **Every new session reads STATUS.md and DECISIONS.md first**, if they exist, checks them against the real code and Git history, and continues from there. Never redo or undo finished work because an older document says something different.
- **Keep a short DECISIONS.md:** what you decided and why, what failed, and what replaced it.
- **When a document goes out of date, fix it.**

## How to work

An earlier attempt went wide across 27 connections, was declared complete, and turned out to have gaps in the part that deletes and restores files. These rules exist because of that.

- **Finish one path before widening.** Get one torrent client, one manager and one media server working together all the way through, including a real cleanup and a real restore on throwaway files. Then add the rest. Choose the order yourself. This is only the order of work. Every app and feature in docs/what-it-does.md is part of the job, and the first path must not shape the app around those three programs.
- **Prove it with real software that has data in it.** Run services in disposable containers with made-up media. An empty server or a mock shows less, so say which one you used.
- **Check each piece before starting the next.** Run it and compare what really happens with the docs. Rereading your own code is not a check. Do not save checking for the end.
- **Never call something done that is not.** Say plainly what works, what was only tested with fakes, and what is missing.
- **Commit every working piece and push it to `origin main` right away.** Cody wants it all on GitHub. Never commit passwords, tokens or private paths.
- **Keep STATUS.md under one page:** what works, what does not, what is next. Replace old text instead of adding to it.
- **Watch the cost.** Cody's usage is limited, so keep each piece small and working. If a stretch of work uses a lot and changes little, stop and tell Cody.

Never test on real media, real accounts or real passwords. Use temporary folders and disposable containers, and remove only what you created.

Cody directs the project and does not write code, so explain choices in plain language. Ask him only about things that change what the app does for its user.
