# Adding a service Reclaimarr does not know

If a program is not in the list, there are two ways to connect it.

| You have | Use |
|---|---|
| A list you can export, such as watch history | **Import a file** |
| A program with some way to ask it things | **A bridge**: a small script that answers with one document |

Reclaimarr treats what a file or bridge says as information. It can protect things and show who watched what. A line about something you do not have is left out.

## Import a file

Settings, Programs, Add, *Import a file*. It takes a CSV (commas, semicolons or tabs) or the JSON document below. The file is only read. Bring a newer one whenever you like.

The first line names the columns. Capitals and underscores do not matter.

| Column | Also accepted | What goes in it |
|---|---|---|
| `path` | file, location, folder | The file's full path. The surest way to say which title is meant |
| `tmdb`, `imdb`, `tvdb` | tmdb id, imdb id, const, tvdb id | A catalogue number, if you have no path |
| `title`, `year` | name, full title, release year | For you to read. A name alone is never proof, so such a line is left out |
| `season`, `episode` | season number, episode number | For shows |
| `user` | username, friendly name, requested by, person | Who. Empty means you |
| `watched` | played | yes or no |
| `percent` | percent complete, progress | How far. From 90 it counts as watched |
| `date` | watched at, last watched, requested at | When, like 2026-12-24 |
| `kind` | media type, title type | movie, show, music or book |
| `type` | what | `watched` (the default), `download` or `request` |
| `size`, `ratio`, `state` | status | For downloads, and the state of a request |

```csv
title,year,tmdb,user,watched,date
Nosferatu,1922,653,ada,yes,2026-11-02
Charade,1963,4808,ben,no,
```

A line that cannot be understood stops the import and says which line it is. Nothing is guessed.

## A bridge

A bridge is anything that answers a web request with this document. Add it with Settings, Programs, Add, *Bridge*. If you give it a key, Reclaimarr sends that as `Authorization: Bearer <key>`.

```json
{
  "product": "My downloader",
  "version": "2.1",
  "can": ["stop", "remove"],
  "users": [
    {"id": "u1", "name": "Ada"}
  ],
  "items": [
    {
      "id": "m1", "kind": "movie", "name": "Nosferatu", "year": 1922,
      "ids": {"tmdb": "653"},
      "paths": ["/media/movies/Nosferatu (1922)/Nosferatu.mkv"], "sizes": [23800000],
      "watch": {"u1": {"played": true, "percent": 100, "last": "2026-11-02T20:00:00Z"}},
      "fav": ["u1"]
    }
  ],
  "jobs": [
    {
      "id": "d1", "name": "Nosferatu.1922.1080p", "state": "seeding", "complete": true,
      "dir": "/media/downloads/Nosferatu.1922.1080p", "size": 23800000,
      "filesKnown": true,
      "files": [{"path": "/media/downloads/Nosferatu.1922.1080p/Nosferatu.mkv", "size": 23800000}],
      "ratio": 1.4, "seedSecs": 864000, "trackers": ["tracker.example"]
    }
  ],
  "requests": [
    {"id": "r1", "kind": "movie", "ids": {"tmdb": "653"}, "title": "Nosferatu", "user": "u1", "name": "Ada", "status": "available"}
  ]
}
```

Rules that keep it safe:

- `product` is required. A document without it is an error, never an empty program.
- **Leave out what you do not know.** No `ratio` means unknown, and unknown is never good enough to remove something. Writing 0 when you mean “no idea” would be believed.
- Send everything every time. What was in the last answer and is missing from this one counts as gone.
- `filesKnown` may only be true if `files` is the complete list. Otherwise everything under `dir` is left alone.
- Every id is unique. A misspelled name is an error, so a fact never goes missing quietly.
- Paths are as your program sees them. If Reclaimarr sees them elsewhere, it asks which folder is which.

`can` says what it may be asked to do. Without it, the bridge only informs.

- `POST /stop` with `{"id": "d1", "files": false}` stops sharing a download.
- `POST /remove` with `{"id": "d1", "files": false}` takes it off your program's list. **Never delete its files.** Reclaimarr does that itself, step by step, and holds on to the files while it asks you, in case your program deletes them anyway.

Answer 200 only once it is done. Reclaimarr asks for the document again to make sure.

If many people use the program, you can also [ask for it](https://github.com/ispacecase/reclaimarr/issues) or [help build it in](../CONTRIBUTING.md#adding-a-program).
