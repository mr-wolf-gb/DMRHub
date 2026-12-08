# Upgrade DMRHub (ONPC fork)

This page covers a fresh install, an in-place upgrade and the backup that goes
with both. To roll back after an upgrade, see [Roll back](rollback.md).

The fork keeps the upstream database schema and adds no migration of its own.
Parts A and B reuse existing columns (the IPSC auth key lives in the existing
`password` column, for example), so an upgrade from an upstream build runs the
same migrations as an upstream upgrade.

## Before you start

1. Note the commit or image you run now, so you can build it again:

   ```bash
   git -C /path/to/DMRHub rev-parse HEAD
   ```

2. Note the database settings. They take effect at start only and are never
   stored in the database: `database.*`, `redis.*`, `secret` and
   `password-salt`. Find them in the config file, the environment
   (`DATABASE_DRIVER`, `DATABASE_DATABASE`, ...) or the flags.
3. Back up the database (see below). A newer binary migrates the database at
   start, and it has no down-migrations.

## Back up the database

**SQLite** (the default): the data is the database file, usually `DMRHub.db` in
the working directory, plus its `-wal` and `-shm` files. Stop DMRHub first, or
take a consistent copy with SQLite itself:

```bash
# While DMRHub runs: a consistent copy in one file.
sqlite3 /data/DMRHub.db ".backup '/backup/DMRHub-$(date +%F).db'"

# While DMRHub is stopped: copy the file and its write-ahead log.
systemctl stop dmrhub
cp /data/DMRHub.db /data/DMRHub.db-wal /data/DMRHub.db-shm /backup/
systemctl start dmrhub
```

Also copy `dmrhub-database.json` when it exists. It holds database settings
that the setup wizard saved, and the default SQLite file is where the setup
settings, `secret` and `password-salt` live when the deployment does not set
them.

**PostgreSQL:**

```bash
pg_dump -Fc -h "$DATABASE_HOST" -U "$DATABASE_USERNAME" "$DATABASE_DATABASE" > "/backup/DMRHub-$(date +%F).dump"
```

**MySQL or MariaDB:**

```bash
mysqldump --single-transaction -h "$DATABASE_HOST" -u "$DATABASE_USERNAME" -p "$DATABASE_DATABASE" > "/backup/DMRHub-$(date +%F).sql"
```

## Fresh install

DMRHub is one binary with the frontend and the built-in plugins embedded.

```bash
git clone https://github.com/mr-wolf-gb/DMRHub.git
cd DMRHub
make build          # needs Go, Node and TinyGo; writes bin/DMRHub
```

`make build` installs the frontend dependencies with `npm ci`, builds the Vue
app, generates the plugin module and builds the binary with `CGO_ENABLED=0`.
For a binary without the built-in plugins, `npm run build` in
`internal/http/frontend` and `CGO_ENABLED=0 go build` are enough.

Run it with a config file and a database path that survives restarts:

```bash
./bin/DMRHub --config /etc/dmrhub/config.yaml --database.database /data/DMRHub.db
```

On the first start DMRHub opens the setup wizard at `/setup`; finish it before
you expose the port (see [Install DMRHub](../admin/install.md)).

## In-place upgrade

1. Back up the database as above.
2. Stop DMRHub. Do not run two versions against one database at the same time.
3. Build or pull the new version and replace the binary (or the container
   image). Keep the config file, `dmrhub-database.json` and the database where
   they are.
4. Start DMRHub. It migrates the database at start; watch the log for the
   migration and for the address it listens on.
5. Verify, in this order:
   - the log shows no migration or database error and the network starts
     instead of the setup wizard;
   - `GET /api/v1/network/features` answers;
   - you can log in, and the dashboard shows the same repeater, user and
     talkgroup totals as before;
   - a repeater reconnects. An IPSC repeater keeps the auth key stored in the
     database, so its saved key keeps working; a key that the release rotates
     ends the old sessions.

Changing `secret` or `password-salt` during an upgrade logs everyone out, and
changing `password-salt` after users exist stops their passwords from working.
Keep both unless you mean to.

## Docker

The fork is not published as an image. Build it from the checkout you run:

```bash
docker build -t dmrhub-onpc:local .
```

Then replace the container with the same volume and the same environment:

```bash
docker stop dmrhub && docker rm dmrhub
docker run -d --restart unless-stopped --name dmrhub \
    -e DATABASE_DATABASE=/data/DMRHub.db \
    -p 3005:3005 -p 62031:62031/udp \
    -v dmrhub-data:/data \
    dmrhub-onpc:local
```

The upgrade and rollback steps are the same as for a binary: back up the
database in the volume first, and keep the old image tag until the new one is
verified.
