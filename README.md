# emojix

Multiplayer emoji charades. Tell a word with emojis, others guess.

## Run

```bash
go run ./cmd/emojix migrate fresh   # reset + up + seed
go run ./cmd/emojix serve           # http://localhost:9000
go run ./cmd/emojix dev             # serve + reload on .go/.gohtml changes
```

## Test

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

## Migrate

```bash
go run ./cmd/emojix migrate up
go run ./cmd/emojix migrate create add_something
go run ./cmd/emojix migrate seed
go run ./cmd/emojix migrate reset
```

All migrate/serve/dev commands accept `-db path` (default `emojix.db`).
`serve` and `dev` also take `-addr` (default `0.0.0.0:9000`) and `-turn`, `-pick`, `-gap` to change the game's pace.

## Stack

Go, SQLite, SSE, HTMX, plain CSS/JS. See `AGENTS.md`.
