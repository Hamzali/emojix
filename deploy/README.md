# Deploy

One Linux machine, one binary, one SQLite file. Pages, styles, migrations and
words are inside the binary. `serve` creates or updates the database on boot.

You need a domain pointing at the machine and ports 80 and 443 open. HTTPS is
required: `ENV=prod` makes cookies `Secure`, and browsers drop those over http.
It also lets the game keep a phone's screen on while a game is played: browsers
offer that only over https. On a plain http home network, screens go dark as
usual; a phone catches up when it comes back, but may have to join again.

## Build

On your own computer (`GOARCH=arm64` for an ARM server):

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o emojix ./cmd/emojix
scp emojix deploy/emojix.service you@server:
```

## Install

On the server:

```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin emojix
sudo install -m 755 emojix /usr/local/bin/emojix
sudo install -m 644 emojix.service /etc/systemd/system/emojix.service
sudo systemctl daemon-reload
sudo systemctl enable --now emojix
curl --retry 5 --retry-connrefused http://127.0.0.1:9000/healthz   # ok
```

Logs: `journalctl -u emojix -f`. Data: `/var/lib/emojix/emojix.db`.

## HTTPS

The game listens on 127.0.0.1 only; a reverse proxy faces the internet.
[Caddy](https://caddyserver.com/docs/install) gets the certificate by itself.
`/etc/caddy/Caddyfile`:

```
emojix.example.com {
	reverse_proxy 127.0.0.1:9000
}
```

Then `sudo systemctl reload caddy`. Live updates are one long response (SSE)
that must not be buffered. Caddy already passes `text/event-stream` straight
through, so do not set `flush_interval`: `-1` also keeps streams of players who
left open. With nginx, set `proxy_read_timeout 1h;` (the default cuts quiet
streams after 60s); the app already tells nginx not to buffer.

## Back up

Do not `cp` the live file: recent writes can still be in `emojix.db-wal`. Ask
SQLite for a copy (needs the `sqlite3` package; safe while people play). Run it
as `emojix`, so no root-owned files are left next to the database:

```bash
sudo -u emojix mkdir -p /var/lib/emojix/backups
sudo -u emojix sqlite3 /var/lib/emojix/emojix.db ".backup /var/lib/emojix/backups/$(date +%F-%H%M).db"
```

Copy backups to another machine now and then.

## Update

Back up first, then, with the new binary copied to the server:

```bash
sudo cp /usr/local/bin/emojix /usr/local/bin/emojix.$(date +%F-%H%M%S)   # for roll back
sudo install -m 755 emojix /usr/local/bin/emojix
sudo systemctl restart emojix
curl --retry 5 --retry-connrefused http://127.0.0.1:9000/healthz
```

Running games lose the current turn. Open pages reconnect by themselves, and
the game goes on with a fresh turn once the players are back. Ask players with
the game open to reload, or they keep the old styles.

New migrations and new words are added on boot. Words you edited stay as they
are; built-in words you deleted come back.

## Roll back

Pick the last version that worked from `ls /usr/local/bin/emojix.*`:

```bash
sudo install -m 755 /usr/local/bin/emojix.CHOSEN /usr/local/bin/emojix
sudo systemctl restart emojix
```

Migrations only go forward. If the old version cannot work with the new
database, restore the backup too. This loses everything since that backup. The
side files must go, or SQLite mixes old writes into the restored file:

```bash
sudo systemctl stop emojix
sudo rm -f /var/lib/emojix/emojix.db-wal /var/lib/emojix/emojix.db-shm /var/lib/emojix/emojix.db-journal
sudo install -o emojix -g emojix -m 600 /var/lib/emojix/backups/CHOSEN.db /var/lib/emojix/emojix.db
sudo -u emojix sqlite3 /var/lib/emojix/emojix.db "PRAGMA integrity_check"   # must print ok
sudo systemctl start emojix
```

Players who first came while the new version ran are not in the restored
database. They get a new user on their next visit, without their name, avatar
and games.

## Not tested

There was no server to try this on. The binary, `/healthz`, shutdown and
`.backup` were checked on a desktop under this unit's sandbox settings. The
dedicated user, `/var/lib/emojix`, the root steps for install, update and roll
back, ARM, and the Caddy and nginx parts have never been run for real.
