# Writing an island

When the story in the town is over, the lighthouse is lit and the sea opens. From then on there is always another island. Each one is a small text file, and anybody who can write can add one.

You need no programming. Here is a whole island:

```text
# The Other Side
by: your name
likes: music, piano, band

== groove: The landing
The island is round, black, and turning, very slowly. The path goes round and in.
> in: middle
? boat: There it goes.

== middle: The label in the middle
You can stand still here while everything else goes round. There is a *girl* with a stool.
> out: groove
@ girl: “Everybody knows the *other* side,” she says. | “We're better than {A}. We're just later.”
! “I've got one stuck in my head,” she says. “{ask}”
* “*Yes*,” she says. “Oh, it's so quiet.”
~ plectrum: Worn round on one side by a song.
```

## What each line does

| It starts with | It is |
|---|---|
| `#` | the name of the island. Always first |
| `by:` | who wrote it |
| `likes:` | what it suits, so it turns up for the right people. See below |
| `==` | a place: a short name for yourself, a colon, and what it is called. The boat lands at the first one |
| nothing special | what somebody reads when they arrive there |
| `>` | a way out: a direction, a colon, and the short name of a place |
| `?` | something to look at, and what they see |
| `@` | somebody to talk to. Put several things to say between `\|` signs, and they come one after the other |
| `!` | a riddle. `{ask}` is where it goes, and the game makes it from the player's own shelves |
| `*` | what happens when they get it right |
| `~` | the gift they take home, and what it looks like |
| `//` | a note to yourself. Nobody sees it |

- Put `*stars*` around a word people can click.
- `{A}`, `{B}` and `{C}` become three things the player really has. `{A}` is the one the riddle is about.
- Directions are north, south, east, west, the ones in between, up, down, in and out.
- An island has one riddle, and every place on it can be reached.

**Likes** can be `movie`, `show`, `music`, `book`, `audiobook` or `comic`, and small things that keep turning up in stories: sea, boats, lighthouse, trains, road, snow, rain, space, robot, detective, letters, map, dog, cat, horse, circus, hotel, radio, piano, band, chess, clock, summer, christmas, night, museum, river, fog.

## Trying it

Save it as something like `my-island.txt`, on the machine where Outtakarr runs, and type:

```sh
outtakarr island my-island.txt
```

It tells you which line it does not understand, or puts the island in your game. To take it out again, delete it from the `islands` folder next to your settings.

## Giving it to everybody

[Open a pull request](https://github.com/ispacecase/outtakarr/pulls) that adds your file to [internal/tale/islands](../internal/tale/islands). That is all there is to it.

## What makes a good one

- One odd idea, taken seriously. An island where everything arrives a day late is better than an island with a castle, a cave and a dragon.
- Three places are plenty.
- Do not say how a film or a book ends. Somebody may be halfway.
- Nobody there keeps score, and nobody comments on what the player threw away.
- Your own words, and nothing from a film, a song or a book.
