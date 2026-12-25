# Helping to build Outtakarr

Thank you for looking. Bug reports, ideas and code are all welcome.

## Telling about a problem

[Open an issue](https://github.com/ispacecase/outtakarr/issues) with what you did, what you expected and what happened. The version is in `outtakarr status`. Leave out passwords, keys and private addresses.

If you found a way to make it delete something it should not, or to get in without an account, please [report it privately](https://github.com/ispacecase/outtakarr/security/advisories/new).

## Running it from the code

You need Docker, and nothing else. The first time takes a few minutes.

```sh
./dev build       # makes ./outtakarr
./dev test        # runs the tests
./outtakarr demo # opens it on a made-up collection
```

It is one Go program. The page is plain JavaScript without a build step.

| Folder | What is in it |
|---|---|
| `cmd/outtakarr` | the command line, installing and updating |
| `internal/adapter` | one file for each program it can talk to |
| `internal/core` | decides what can go, and does it |
| `internal/fsx` | the only code that touches files |
| `internal/server` | the web address and who may do what |
| `web` | the page |
| `lab` | starts the real programs in containers, filled with made-up media |

## Before you send a change

- Keep a pull request to one thing, and say what it does for the person using the app.
- Add a test that fails without your change.
- If it touches deleting, restoring or counting space, read [How Outtakarr keeps your files safe](docs/safety.md) first. Those promises are not up for trade.
- Never test on media you care about. The lab makes its own.

## Adding to the town

You do not have to write code for it. [An island is a small text file](docs/islands.md), and the game sails there.

## Adding a program

If you only want to connect something for yourself, [a file or a small script](docs/adding-a-service.md) may be enough. To build it in for everyone, add one Go file in [internal/adapter](internal/adapter). [seerr.go](internal/adapter/seerr.go) is a small one that only reads, and [transmission.go](internal/adapter/transmission.go) is a complete one for a torrent program.

1. Call `reg(Kind{...})` in `init`. That gives it a name, the fields the connect screen asks for, and a hint about where to find them. No screen has to change.
2. Write `Probe`, which signs in and says what it found, and `Fetch`, which returns a **complete** picture or an error. If page two of five fails, the answer is an error.
3. If it can change things, add the methods of `Downloads`, `Manager` or `Player` from [adapter.go](internal/adapter/adapter.go). What is missing is not offered.
4. Put `need:"yes"` behind every field without which an answer means nothing. An answer that lacks it is then refused, and so is `null` where a list belongs.
5. Return `Unsure` when a change may or may not have happened. The app then looks, and does not try again blindly.

Try it on the real program with something in it: `lab/lab.py` starts programs in throwaway containers, and `LAB=yours ./dev go test ./internal/adapter -run LabFaults -v` spoils one of its answers at a time. The picture has to come out complete or not at all.

By sending a change you agree that it is shared under the [GPL-3.0 license](LICENSE).
