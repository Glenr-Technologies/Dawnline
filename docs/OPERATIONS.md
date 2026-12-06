<!--
  Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).

  Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
  Version 2.0 (the "License"); you may not use this file except
  in compliance with the License.
  You may obtain a copy of the License at

      http://www.apache.org/licenses/LICENSE-2.0

  Unless required by applicable law or agreed to in writing,
  software distributed under the License is distributed on an
  "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
  KIND, either express or implied. See the License for the
  specific language governing permissions and limitations
  under the License.
-->

# Running Dawnline

How to look after an installation once it's up: the database role, backups,
upgrades and health. [INSTALL.md](INSTALL.md) covers the first install.

## The database role

The portal connects as a role that owns its database but is **not** a
superuser and does **not** have `BYPASSRLS`. Row-level security backs up the
org checks in the code, and those two attributes switch it off. With
`APP_ENV=production` the portal refuses to start as such a role.

On your own Postgres:

```sql
CREATE ROLE dawnline LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD '...';
CREATE DATABASE dawnline OWNER dawnline;
```

On a managed service (RDS, Cloud SQL, Azure and the like), the admin user
the service gives you is often not a real superuser but may still be
unsuitable. Create a separate `dawnline` role as above and use that.

Check a role with:

```sql
SELECT rolname, rolsuper, rolbypassrls FROM pg_roles WHERE rolname = 'dawnline';
```

Both columns must be `f`.

The portal creates its own tables at start-up. It needs no extensions and
no other database permissions.

## Backups

Everything lives in Postgres: tickets, comments, drafts, tokens, the audit
log and settings. The container keeps no state. Back up the database and
you have backed up Dawnline.

### Managed Postgres

Use the provider's automated backups or snapshots and point-in-time
recovery. They need nothing extra from Dawnline.

### pg_dump

Run `pg_dump` as a superuser (or a role with `BYPASSRLS`), **not** as the
`dawnline` role. Row-level security is forced even for the table owner, so
`pg_dump` as `dawnline` stops with "query would be affected by row-level
security policy". That's intended.

```sh
pg_dump -U postgres -Fc dawnline -f dawnline-$(date +%F).dump
```

With the compose example:

```sh
docker compose exec -T postgres pg_dump -U postgres -Fc dawnline > dawnline.dump
```

Keep backups somewhere other than the database server, and encrypt them:
they hold every customer's tickets.

### Restoring

Restore into an empty database owned by `dawnline`, as a superuser, so the
tables keep `dawnline` as their owner:

```sh
# stop the portal first
psql -U postgres -c 'CREATE DATABASE dawnline_restored OWNER dawnline'
pg_restore -U postgres -d dawnline_restored --exit-on-error dawnline.dump
```

Point `DATABASE_URL` at the restored database and start the portal. Sign in
and open a few tickets to check.

**Test a restore before real customers use the portal**, and again now and
then. A backup you haven't restored is a guess.

## Upgrading

1. Read the [CHANGELOG](../CHANGELOG.md) for the new version.
2. Take a backup.
3. Change the image tag and restart. The portal applies new migrations when
   it starts, behind a lock.

Migrations only go forward. To roll back, restore the backup from step 2
and run the old image.

Run one instance at a time, also during an upgrade: stop the old one before
the new one starts. v1 runs background jobs (webhooks, email, auto-close,
the assistant) in the one process.

## Health and logs

- `GET /healthz` answers `200` when the process is up. Use it for liveness.
- `GET /readyz` answers `200` when the database answers too. Use it for
  readiness.

Logs are JSON lines on stdout. Each line has `time`, `level` and `msg`.

Worth watching:

- **Webhooks**: dead deliveries show under **Webhooks**, **Dead**.
- **Knowledge sources**: the last fetch time under **AI knowledge**.
- **The audit log**: for anything unexpected.

## Size

The portal idles under 60 MB of memory. Postgres does the heavy lifting;
size it for your ticket volume. One small instance is enough for most
installations.

## Secrets

Keep `OIDC_CLIENT_SECRET`, `SMTP_PASSWORD`, `LLM_API_KEY` and the database
password in your platform's secret store, never in a committed file.

To rotate:

- **Database password**: change it in Postgres and in `DATABASE_URL`, then
  restart.
- **OIDC, SMTP or LLM secret**: change it at the provider, update the
  variable, restart.
- **API tokens, agent tokens, webhook secrets**: create a new one in the UI,
  switch the client over, then revoke or delete the old one.
