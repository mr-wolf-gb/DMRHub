# Roll back DMRHub (ONPC fork)

Rolling back means running the previous binary against the database as it was
before the upgrade. DMRHub has no down-migrations, so the database backup is
part of the rollback, not an optional extra. To prepare the backup and the
upgrade itself, see [Upgrade DMRHub](upgrade.md).

## When you can roll back without a database restore

Only when the new version did not migrate anything. In practice, treat every
upgrade as one that migrated: the binary migrates at start, and it is easier to
restore an untouched backup than to prove nothing changed.

Restoring is the safe path in every other case, including an upgrade that
failed halfway.

## Steps

1. Stop DMRHub, so nothing writes to the database while it is restored.

   ```bash
   systemctl stop dmrhub        # or: docker stop dmrhub
   ```

2. Restore the pre-upgrade database.
   - **SQLite:** replace `DMRHub.db` with the backup and remove any stale
     `DMRHub.db-wal` and `DMRHub.db-shm` files next to it. Copying a `.backup`
     file over a database that still has a write-ahead log mixes two states.

     ```bash
     cp /backup/DMRHub-2026-12-08.db /data/DMRHub.db
     rm -f /data/DMRHub.db-wal /data/DMRHub.db-shm
     ```
   - **PostgreSQL:**

     ```bash
     pg_restore --clean --if-exists -h "$DATABASE_HOST" -U "$DATABASE_USERNAME" \
       -d "$DATABASE_DATABASE" /backup/DMRHub-2026-12-08.dump
     ```
   - **MySQL or MariaDB:**

     ```bash
     mysql -h "$DATABASE_HOST" -u "$DATABASE_USERNAME" -p "$DATABASE_DATABASE" < /backup/DMRHub-2026-12-08.sql
     ```

3. Put the previous binary or image back. Build it from the commit you noted
   before the upgrade, or retag the old image.

   ```bash
   docker stop dmrhub && docker rm dmrhub
   docker run -d --restart unless-stopped --name dmrhub \
       -e DATABASE_DATABASE=/data/DMRHub.db \
       -p 3005:3005 -p 62031:62031/udp \
       -v dmrhub-data:/data \
       dmrhub-onpc:previous
   ```

4. Start it and verify that the log shows no database error, that you can log
   in, and that the dashboard totals and the repeater list match the state
   before the upgrade.
5. Tell the repeaters to reconnect if they do not come back by themselves.
   A session that the new version dropped stays down until the repeater logs in
   again, and an IPSC repeater whose auth key was changed during the failed
   upgrade needs the key from the restored database.

## What a restore does not bring back

- Calls, messages, positions and connection-log rows that arrived after the
  backup are gone. They are not in the backup and the newer binary cannot move
  them into the older schema.
- Sessions and personal API tokens that the new version made are gone with
  them; users log in again.
- `dmrhub-database.json` and the config file are not part of the database
  backup. If the upgrade changed them, restore them too.

## Rolling back one version of the schema

There is no supported half-way state. Do not run an older binary against a
database that a newer binary migrated: models that the older binary does not
know stay behind, and a later upgrade may read them as incomplete. Restore the
backup, or keep the newer binary and fix forward.
