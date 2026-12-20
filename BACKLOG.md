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
| #32 | Seven word lists for families, your own words, other names count ("fireman" for Firefighter), New game fits on a phone |
| #34 | A teller who does nothing for 30 s ends the turn; "Skip my turn"; notices that say why something happened; phones recover by themselves |
| #35 | Your own chat lines never vanish or appear twice on bad Wi-Fi |
| #36 | After each turn the word, its emojis and the points; at the end every story of the game and awards; sounds, confetti and a "Your turn!" screen |
| #37 | Relaxed, Normal or Fast; the screen stays on (https only); a phone that comes back is up to date at once |
| #38 | Nobody is missing from your player list after a short connection loss |
| #39 | Reactions (😂 ❤️ 👏 🤯 🥳), "Most loved story", 3 extra points for the first right guess, totals after each turn |
| #40 | While the next teller picks, the others keep the last story on screen and can still react; nothing is cut off on a small laptop window |
| #33 | Nothing: tools for us. Bots that play whole games and check every rule, and `emojix stats`, which tells from the database where players got stuck |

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

Words and the first screen (#32)

| Decision | Instead of | Why |
|---|---|---|
| "Family mix" comes first and is already chosen | films first | anyone can play with it without thinking |
| 7 family lists, 414 words | more film lists | the old lists were only for fans |
| Own words: 10 to 200 of them, only for that game and its rematches | keep them for ever | no accounts, so nobody could manage or delete them |
| Singular and plural match; "the", "my" and similar are ignored; some words have other names | exact text | "dinosaurs" for Dinosaur is right to any human |
| Used-up words come back, oldest first; a rematch prefers words not played yet | end the game early | a short list should not cut an evening short |
| Words that can't be told well (Nobody, Her, Ice, Drive) are retired, not deleted | delete them | old games still refer to them |
| Options sit behind "Change" | show all | New game stays one tap |

Idle tellers and shaky phones (#34)

| Decision | Instead of | Why |
|---|---|---|
| No emoji after 3/8 of the turn (30 s) ends it | wait 80 s | everybody was staring at an empty board |
| One emoji stops that clock for good | restart it after each emoji | a thinking teller is not an idle one |
| "Skip my turn" until somebody has solved the word | always, never | skipping after a solve would take earned points away |
| A skip uses up the turn and changes no points | deal a new word | otherwise people skip until they like a word |
| Failed redraws are tried again | wait for the next event | a phone on bad Wi-Fi showed an old screen |

Own lines (#35)

| Decision | Instead of | Why |
|---|---|---|
| The page gives every line an id | the server does | only then can a line sent twice be recognised |
| Sent again = same player, id and text, also in a later turn | same id is enough | a script could hide guesses from the others under a used id (found in review) |
| A right guess under a used id still scores | "Nope" | nobody should lose a right answer to a technicality |

With cuts and delays added to the connection, the version before stored 29 extra copies of 143 lines. This one stored none of 117.

Recap, sounds and the ending (#36)

| Decision | Instead of | Why |
|---|---|---|
| 8 s between turns with word, emojis and points; 4 s if the turn was cut short | 5 s | the story is the funny part, and it vanished |
| A gallery of all tellings and a few awards at the end | scores only | something to laugh about together, and a reason to play again |
| Sounds only about your own player, one button to mute | sounds for everything | four phones in one room |
| "Fewest emojis" can be gamed by clearing the board late | more rules | it is only for show |

Pace (#37)

| Decision | Instead of | Why |
|---|---|---|
| Relaxed (120 s), Normal (80 s), Fast (48 s) for each game | one speed; free numbers | children and grandparents need longer, teenagers get bored |
| The screen stays on while playing, over https only | tricks with hidden videos | browsers allow it only over https |
| A phone that comes back redraws at once | wait for the connection to notice | a sleeping phone isn't told that its connection died |

Reconnecting (#38)

| Decision | Instead of | Why |
|---|---|---|
| The stream has an event id, so the server knows a reopened one from a new one | a full redraw at every reconnect | three small requests instead of a page, and typed text stays |
| One redraw after a proxy's error closed the stream | ignore it | Caddy answers 502 while the game restarts |

Found by the bots, not by a person: somebody leaves, your connection drops, they come back, you reconnect. They stayed missing from your list.

Reactions and the race (#39)

| Decision | Instead of | Why |
|---|---|---|
| Reactions for those who solved the word, and for everyone after the turn | for everyone, always | a laugh right after a guess is a hint; the server never sends them to players still guessing |
| 🥳 | 🤔 | every reaction counts as "loved" |
| "Most loved story", decided by reactions | a vote at the end | no extra step; a child or a grandparent can win it without typing fast |
| Equally loved: the teller with the fewest points wins | share it | shared awards felt empty |
| 3 extra points for the first right guess | steeper time points | guesses at 9 s and 17 s gave 14 and 13 points, and a game ended 63 to 62 to 61 |
| At most two players share an award | three | fewer, clearer awards |

Waiting for the next teller (#40)

| Decision | Instead of | Why |
|---|---|---|
| The last story stays until the word is picked | an empty page; a mini game | up to 20 s of nothing came back every turn; this needed no new screen |
| 6 s between turns, 8 s after the last one | 8 s always | only the next teller has to hurry now |
| "Did you like Grandma's story?" | only the buttons | nobody knew what the reactions count for |

Tools (#33)

| Decision | Instead of | Why |
|---|---|---|
| The bots have their own copy of the rules | call the game's code | a rule changed by accident is noticed |
| They refuse to play where people are playing | trust the one who starts them | a check by Claude disturbed the first family game |
| `stats` reads only, and hides names unless asked | print everything | players' own words and names are private |

Home and Turkish (#42, #43)

| Decision | Instead of | Why |
|---|---|---|
| `./home.sh` starts the game when wanted | a service that starts with the PC | the owner's choice |
| It backs up before each start, and keeps 10 | trust the upgrade | a new version may change the database, and migrations only go forward |
| Data in `~/.local/share/emojix` | inside the repo | worktrees get deleted |
| One Turkish list with a bit of everything | seven lists like in English | one choice for a whole evening; split it when it runs out |
| Turkish is not in the Family mix | mix the languages | half the room may not know the word |
| A typo inside a chat line counts from 7 letters on | 5 letters | "is it a place" vanished while the answer was Palace, "hazır mısın" while it was Mısır |
| Words are shown as they are written | in capitals | English capitals turn i into I, another letter in Turkish |
| Buttons and texts stay in English | translate everything | only words were asked for |
| `tools/check.sh` runs all checks side by side | a line per check by hand | under 4 minutes instead of 6, and nothing is forgotten |

### How it was checked

- Every PR was reviewed by an attacker, a reliability tester and a newcomer, except #38 (reliability only, small), #35 (no newcomer, nothing to see) and #33 (reliability only, a tool). #40 got a small layout fix after its reviews.
- Before each merge: race tests and the browser suite (73 tests by the end of the day).
- Bots: 23 games on the last two versions without a broken rule. All 7 copies of the game that were broken on purpose were noticed.
- The last version upgraded a copy of the family database with every user, game and turn kept, and bots played 7 more games on it. Then the live game was updated; nobody was playing.
- Three times a failed check held back a merge. Each was a test that was too strict, not the game: one expected the old first line of the event stream, one mistook a busy computer for a broken rule, one mistook the "Cowboy" avatar for the word "Cow".
- Not checked by anyone: real phones, Safari and Firefox, sound, vibration, and whether it is fun. Only people can tell.

### Left for later

Players may notice:

- The very first turn still has an empty wait while the teller picks
- A teller on a small laptop window sees only a few rows of emojis at a time
- A reaction can fly over the edge of a long word for a moment
- A wrong guess close to the word disappears from your own page on a redraw
- "Fewest emojis" can be won by clearing the board after somebody has solved the word
- Lists for fans have no other names for their words; irregular plurals are not known
- If the server was down for longer than a turn had left, that turn's word is shown

For somebody who wants to cheat:

- One line can hold up to four titles, so a guesser can fish a little
- Limits per browser session can be avoided with a new session
- A script can work out that one of its chat lines was held back, and so that it held the answer

Housekeeping:

- Own word lists are never deleted from the database
- The bots don't check the gallery and the awards

### Answers from the owner

1. https at home: yes. Its installer needs the owner's password once.
2. Start with the PC: no, one command instead (`./home.sh`).
3. Another language: yes, Turkish.
