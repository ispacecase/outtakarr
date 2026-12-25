# Using Outtakarr from other tools

Everything the page does goes through the same addresses, so another tool can do it too.

**Make a key** in Settings, Accounts, under “Keys for other tools”. It can never do more than the person who made it, and it stops working when you remove it. Send it as `Authorization: Bearer rcl_...`. If Outtakarr sits under a path, that path goes in front of `/api`.

Roles: a **viewer** looks and marks things to keep. An **operator** also previews and cleans up. An **admin** also changes settings.

## Look

| Call | Gives |
|---|---|
| `GET /healthz` | `ok`. Needs no token |
| `GET /api/home` | Drives, connections and what needs attention |
| `GET /api/fields` | Every column you can sort, filter and group by |
| `POST /api/rows` | A list. See below |
| `GET /api/detail?row=...` | Everything about one row |
| `GET /api/trouble` | Loose ends |
| `GET /api/trends` | Free room and uploads over time |
| `GET /api/ops`, `GET /api/op?id=...` | Cleanups, and one with each of its steps |
| `GET /api/bin` | What waits in the recycle bin |

```sh
curl -s http://127.0.0.1:8787/api/rows \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"level": "title", "sort": "back", "desc": true, "limit": 20,
       "filter": {"all": [{"field": "watchedAny", "op": "is", "value": true},
                          {"field": "protected", "op": "is", "value": false}]}}'
```

`level` is title, group (a season or album), unit (an episode or track), file or job (a download). A test is `is`, `not`, `>=`, `<=`, `has`, `unknown` or `known`. Tests can be nested with `all` and `any`. A row whose answer is unknown does not match; `unsure` in the answer counts those.

## Clean up

It always takes two calls, and the second only works for the exact plan from the first.

```sh
# 1. What would happen? Nothing is changed.
curl -s http://127.0.0.1:8787/api/preview -H "Authorization: Bearer $TOKEN" \
  -d '{"rows": ["..."], "jobs": "remove", "copies": ["download", "library"],
       "forever": false, "manager": "unmonitor", "block": false, "refresh": true}'

# 2. Do it.
curl -s http://127.0.0.1:8787/api/run -H "Authorization: Bearer $TOKEN" -d '{"plan": "..."}'
```

| Part of the choice | Words |
|---|---|
| `jobs` | keep, stop, remove |
| `copies` | any of download, library, other |
| `forever` | false uses the recycle bin |
| `manager` | leave, unmonitor, remove |
| `block` | true keeps it from being added again |
| `refresh` | true tells the media server to look again |
| `own` | other choices for some of the rows: `{"a row": {"jobs": "keep", ...}}`. A row in it needs all of its choices |

`GET /api/me` gives the choices this server usually starts from, in `how`. They are never filled in for you: a preview does what it is told.

The preview has an `id`, its `steps`, and `blocks`: reasons it cannot run. In `totals`, `now` is the bytes that come back at once, `later` is what comes back when the recycle bin lets go, and `unsure` is what nobody can promise; `pools` has the same for each drive. A plan works once, for the person who asked, for a short while. If anything changed in between, the answer is 409 with a fresh plan and nothing was touched.

`POST /api/preview/bin` with `{"kind": "restore", "op": "..."}` prepares putting a cleanup back. Add `"jobs": "remove"` to also put its downloads back, and `"manager": "remove"` to have the manager look after it again. `"empty"` prepares emptying it. Both are run the same way.

## Make a file smaller

| Call | Does |
|---|---|
| `GET /api/press/studio` | What this machine can do it with, such as a graphics card |
| `POST /api/press/try` with `{"row": "...", "level": "same"}` | Makes a few seconds smaller, for real, and changes nothing |
| `POST /api/preview/press` with `{"rows": ["..."], "level": "same"}` | What would happen: the likely size, how long it takes, and what is lost |
| `POST /api/press/begin` with `{"plan": "..."}` | Starts that plan |
| `GET /api/press` | How far each one is |
| `POST /api/press/pause` with `{"on": true}`, `POST /api/press/off` with `{"id": "..."}` | Pause all of it, or call one off |

## Being told

Settings, Notices can send every message to an address of yours as JSON.
