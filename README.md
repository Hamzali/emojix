# emojix

Multiplayer emoji charades. Tell a word with emojis, others guess.

## Run

```bash
go run ./cmd/emojix migrate fresh   # reset + up + seed
go run ./cmd/emojix serve           # http://localhost:9000
go run ./cmd/emojix dev             # serve + reload on source changes
```

### With family, on the home Wi-Fi

```bash
./home.sh   # builds, backs up the database, serves on port 9000 until Ctrl-C
```

Needs `sqlite3`. The database and the last 10 backups are in `~/.local/share/emojix`.

## Test

`tools/check.sh` runs all of this and the browser suite side by side.

```bash
gofmt -l .
go vet ./...
go test -race -cover ./...
```

### In a browser

Needs Node. The suite builds the app and serves it on a fresh database, port 9104 (`E2E_PORT` to change).

```bash
cd e2e
npm ci && npx playwright install chromium   # once
npx playwright test                         # add --ui to watch and debug
```

To play by hand, with one browser session per player (needs `npm i -g @playwright/cli`):

```bash
e2e/play.sh start 3   # starts a server and a game, prints how to drive each player
e2e/play.sh stop
```

### With bots

```bash
go run ./cmd/emojix serve -addr 127.0.0.1:9203 -db /tmp/bots.db -turn 4s -pick 2s -gap 1s -rejoin 1s
go run ./cmd/playbots -url http://127.0.0.1:9203 -db /tmp/bots.db -players 4 -games 5 -chaos   # fails on a broken rule, see -help
go run ./cmd/emojix stats -db emojix.db -turns   # what happened in real games: where did players get stuck?
```

## Migrate

```bash
go run ./cmd/emojix migrate up
go run ./cmd/emojix migrate create add_something   # then fill it in: serve refuses a migration without SQL
go run ./cmd/emojix migrate seed
go run ./cmd/emojix migrate reset
```

`serve` and `dev` apply new migrations and words by themselves. If you change a migration
that `dev` already applied, start over with `migrate fresh`.

All migrate/serve/dev commands accept `-db path` (default `emojix.db`).
`serve` and `dev` also take `-addr` (default `0.0.0.0:9000`) and `-turn`, `-pick`, `-gap`, `-rejoin` to change the game's pace.

## Emoji data

`emoji/emoji.json` is what the teller can pick and what the server accepts. It is generated from
Unicode data (`emoji/LICENSE-UNICODE.txt`); the steps to rebuild it are at the top of
`emoji/gen/main.go`.

## Stack

Go, SQLite, SSE, HTMX, plain CSS/JS. See `AGENTS.md`.

What is next: [ROADMAP.md](ROADMAP.md). Run it on a server: [deploy/README.md](deploy/README.md).
