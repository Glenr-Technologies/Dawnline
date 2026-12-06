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

# Installing Dawnline

Dawnline is one container and one Postgres database. It needs nothing else.

## Try it locally

You need Docker with Compose.

```sh
cd deploy/compose
cp .env.example .env   # fill in POSTGRES_PASSWORD and DAWNLINE_DB_PASSWORD
docker compose up --build
```

Open http://localhost:8080 and use the dev login. It lets you pick any
email, role and org, so it only works with `DEV_MODE=true`.

To sign in through a real identity provider instead, see
[Local Keycloak](IDP-SETUP.md#local-keycloak).

## Run it in production

1. **Postgres 16 or newer.** Create a database and a role that owns it. The
   role must not be a superuser and must not have `BYPASSRLS`:

   ```sql
   CREATE ROLE dawnline LOGIN PASSWORD '...';
   CREATE DATABASE dawnline OWNER dawnline;
   ```

   Row-level security backs up the org isolation in the code. A superuser
   skips it, so with `APP_ENV=production` the portal refuses to start as one.
   More in [OPERATIONS.md](OPERATIONS.md#the-database-role).

2. **An OIDC client** in your identity provider. The redirect URI is
   `<BASE_URL>/auth/callback`. See [IDP-SETUP.md](IDP-SETUP.md).

3. **Run the image** `ghcr.io/glenr-technologies/dawnline:<version>` with at
   least these settings (all of them are in [CONFIG.md](CONFIG.md)):

   ```sh
   APP_ENV=production
   BASE_URL=https://support.example.com
   DATABASE_URL=postgres://dawnline:...@db.example.com:5432/dawnline?sslmode=require
   OIDC_ISSUER=https://id.example.com/realms/example
   OIDC_CLIENT_ID=dawnline
   OIDC_CLIENT_SECRET=...
   ```

   The container runs as a non-root user and listens on `$PORT` (8080).
   Put it behind a proxy that terminates TLS, and list that proxy in
   `TRUSTED_PROXIES` so the portal sees real client addresses.

4. **Run exactly one instance.** Migrations run at start behind a lock, but
   the background jobs (webhooks, mail, auto-close, the assistant) assume a
   single process in v1.

Health checks: `GET /healthz` answers when the process is up, and
`GET /readyz` when the database answers too.

A Score file for Score-based platforms is in `deploy/score/score.yaml`.

## First steps after install

1. Sign in as a user in your admin group. Admins see AI agents, Webhooks,
   AI knowledge and Audit log in the menu.
2. If orgs come from the IdP (`ORG_SOURCE=claim`, the default), customers
   land in their orgs at first sign-in. With `ORG_SOURCE=manual`, create orgs
   and add members under Orgs.
3. Optional: add AI agents (service accounts), webhooks, knowledge sources,
   SMTP and the built-in assistant. The [admin guide](guides/admins.md)
   walks through each.

## Backups and upgrades

Everything lives in Postgres. Back it up, and test a restore before real
customers use the portal. To upgrade, change the image tag and restart; the
portal migrates at start and migrations don't roll back.

[OPERATIONS.md](OPERATIONS.md) has the details, including why `pg_dump` must
run as a superuser.

## Building from source

```sh
go build ./cmd/portal         # Go version from go.mod
docker build -t dawnline .    # or the image
```

Tests need a real Postgres. Point `TEST_DATABASE_URL` at a server where the
role can create databases and roles; each test gets a fresh database and
runs as a non-superuser, so row-level security applies:

```sh
TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable go test ./...
```
