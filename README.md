# emojix

Multiplayer emoji charades. One player tells a word with emojis, the others guess.

## Play at home

```bash
./home.sh
```

Serves the game to phones on the same Wi-Fi, port 9000, until Ctrl-C. Needs Go and `sqlite3`.
The database and its last 10 backups are in `~/.local/share/emojix`.
Game length flags pass through, e.g. `./home.sh -rounds 3 -turn 90s` (see `go run ./cmd/emojix help`).
Word lists are managed at `/admin`, or through `/api/admin/` with `Authorization: Bearer <password>`; the password is in `~/.local/share/emojix/admin-password`.
Plain http at home sends that password unencrypted, so log in only on your home Wi-Fi (or once https is set up).

To host it on a server, see [deploy](deploy/README.md).

## Develop

```bash
go run ./cmd/emojix dev     # http://localhost:9000, reloads on changes
go run ./cmd/emojix help    # all commands and flags
tools/check.sh              # format, vet, race tests and browser tests; "go" leaves out the browser
```

Browser tests need Node and, once, `npm ci && npx playwright install chromium` in `e2e/`.

| To | Run |
|---|---|
| Play by hand in several browsers | `e2e/play.sh start 3`, then `e2e/play.sh stop` (needs `npm i -g @playwright/cli`) |
| Score the pages with Lighthouse, on a phone and a desktop | `npm run lighthouse` in `e2e/` |
| Photograph every screen into `e2e/.tmp/gallery` | `GALLERY=1 npx playwright test gallery` in `e2e/` |
| Let bots play whole games and check the rules | `go run ./cmd/playbots -help` |
| See where players got stuck | `go run ./cmd/emojix stats -db FILE -turns` |
| Rebuild `emoji/emoji.json` from Unicode data | `go generate ./emoji` |

What comes next: [ROADMAP.md](ROADMAP.md).
