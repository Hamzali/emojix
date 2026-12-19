# emojix

Multiplayer emoji charades. Tell a word with emojis, others guess.

## Run

```bash
go run ./cmd/emojix migrate fresh   # reset + up + seed
go run ./cmd/emojix serve           # http://localhost:9000
go run ./cmd/emojix dev             # serve + reload on source changes
```

## Test

```bash
gofmt -l .
go vet ./...
go test -race -cover ./...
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
