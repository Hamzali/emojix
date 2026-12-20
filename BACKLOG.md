# Backlog and decision log

What was decided, why, and what is left. Newest session first. [ROADMAP.md](ROADMAP.md) is the short version of what comes next.

## Session of 2026-12-20

Goal: people who have never seen the game, mixed ages, phones in hand in one room, have fun within two minutes.

### What the first family playtest showed (2026-12-19)

Read from the game's database and log. Two games, eight turns.

| Seen | Likely reason |
|---|---|
| 7 of 8 turns ended with no word picked | 10 s is too short for a first-timer, and the game began the moment a second phone opened the link, while the host was still sharing it |
| The only real turn (Inception: 😪 😪 😪) got no guess in 60 s | hard word, unclear what to do, two similar text boxes |
| Nobody chatted or guessed, ever | same |
| Both games were over in about 5 and 2 minutes | skipped turns still use up the rounds |

Not entirely fair: a check by Claude joined the first game as an extra player ("FancyCat"), which started it and cost it one of the seven turns and shaped two others. The second game was not affected and went the same way: 3 of 4 turns without a word.

From screenshots of every screen:

- "New game" was below the fold on phones and on a laptop
- every word list was for fans of films, Harry Potter or Game of Thrones
- guessers had two boxes, "Type your guess" and "Say something"
- the end of a turn showed the word but not the emojis that told it

### What was built

| PR | What players notice |
|---|---|
| #30 | A waiting room with names, a QR code and a Start button; 20 s to pick, then a word is picked for you; 80 s turns |
| #31 | One text box instead of two; "So close!"; letters appear as time runs out; the teller sees the guesses |

### Decisions

Direction

| # | Decision | Instead of | Why |
|---|---|---|---|
| 1 | Fix the first two minutes before adding anything new | sounds, accounts, mascot | nobody got far enough to see more |
| 2 | Keep the live family game on its version until nobody is playing | update it after every merge | a restart in the middle of a game is the worst bug of all |
| 3 | Build bots, `stats` and a screenshot gallery first | test by hand each time | every later change is checked by whole games and by eye in about a minute |
| 4 | Skip accounts, public lobbies and the mascot for now | build them | nothing in the playtest asked for them |
| 5 | Every PR gets one review each from an attacker, a reliability tester and a newcomer; only things that break, spoil or confuse a game block it | several rounds | rounds cost hours last time and found little |

Starting a game (#30)

| Decision | Instead of | Why |
|---|---|---|
| A Start button in a waiting room | start at the second player | the host was still sharing the link; Jackbox gathers everyone first too |
| Any seated player can start | only the host | nobody is stuck if the host's phone sleeps |
| A rematch starts directly | waiting room again | the group is already there |
| 20 s to pick, then a random one of the three words | 10 s, then skip | 7 of 8 turns were skipped; a frozen first-timer still gets a word |
| Skip only a teller who is not connected | pick for them too | nobody is there to tell it |
| 80 s turns | 60 s | skribbl.io uses 80; typing emojis is slower than drawing |
| A QR code, made by the server with `rsc.io/qr` (small, BSD, no further dependencies) | write an encoder; a script from a CDN | people in one room scan it; works without internet |
| No QR code on localhost | guess the network address | behind Caddy the guess could be wrong |
| A seat whose page never connects is given up after 30 s | keep it | a link check held a seat in your game ("FancyCat") |

Guessing (#31)

| Decision | Instead of | Why |
|---|---|---|
| One box; each line is a guess, lines too long for a guess are chat | two boxes, better labels | a wrong guess already appears in the chat and costs nothing; skribbl.io works this way |
| "So close!" only for the guesser, and the teller sees it | show it to all; accept typos | others would get the answer served |
| Typo limits: none under 5 letters except swaps or a missing letter, 1 up to 8, 2 from 9 | one limit | "meat" for "Heat" must not fire |
| "is it Taken?" says "Type only the answer" | accept it as right | accepting would reward listing titles |
| Letters at half time and three quarters, at most a third, none under 4 letters | no help | a minute in front of a blank is no fun |
| The teller's phone always shows the last two guesses | only the emoji picker | reacting to wrong guesses is the heart of charades |

### Left for later

### Questions for the owner
