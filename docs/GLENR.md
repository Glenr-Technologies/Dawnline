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

# Dawnline at Glenr

Glenr runs the first Dawnline installation. Everything Glenr-specific lives in
`deploy/glenr/`. The product has no Glenr code. The patterns follow
`glenr-cloud/internal-support` and `glenr-cloud/internal-horilla`.

**Nothing here is deployed yet.** The deploy, the DNS change and the image
release each need Kamidu's OK.

## Files

| Path | What it is |
|---|---|
| `deploy/glenr/glenr.yaml` | The resource set: `web` (the portal image, public) and `db` (PostgreSQL 18). |
| `deploy/glenr/values/production.yaml` | Size, replicas and non-secret variables for `production`. |
| `.github/workflows/glenr.yml` | Checks those two files on every PR that touches them. |
| `.github/workflows/release.yml` | Builds the image and pushes `ghcr.io/glenr-technologies/dawnline:<tag>` when a `v*` tag is pushed. |

## How it runs

- **web**: the portal on 8080, one process for the UI, REST API, MCP and
  all background jobs. Exactly **one replica**: webhooks, mail, auto-close
  and the assistant assume a single process in v1. CI checks this.
- **Migrations at start**, behind a Postgres advisory lock. There is no
  `release:` command (CLAUDE.md: don't migrate in Glenr release jobs).
- **Database address**: `connects: [db]` delivers `DB_URL`, and the row sets
  `DATABASE_URL: "${DB_URL}"`. The image is distroless with no shell, so the
  portal expands `${NAME}` in `DATABASE_URL` itself (CONFIG.md). Never use a
  bare resource name such as `db:5432` as a host.
- **No `health:` path.** Like internal-horilla, Glenr waits for the port.
  `/healthz` and `/readyz` exist if we add one later.
- **TLS** ends at Glenr's edge. `TRUSTED_PROXIES` is `10.0.0.0/8` and needs
  checking against Glenr's pod network.
- **Size**: micro (0.25 vCPU, 256 MiB). The portal used about 8 MiB idle in
  a local run of the image.

## Before the first deploy

1. **Publish the image.** Merge `dev` into `main` and push a tag such as
   `v1.0.0` on `main` (CONTRIBUTING.md, Branches and releases). The release workflow pushes the image to GHCR. The repo is
   private, so the package is too: give Glenr pull access, or make the
   package public when the repo goes public.
2. **Point the resource set at `deploy/glenr/`.** If a Glenr resource set
   can only read `glenr.yaml` from a repo root, use a thin repo like
   internal-support that holds these two files instead.
3. **Check the database role.** In production the portal refuses to start
   if its role is a superuser or has `BYPASSRLS`, because row-level security
   would not apply. If Glenr's `db` user is a superuser, create a normal role
   that owns the database and point `DATABASE_URL` at it (INSTALL.md).
4. **Create the OIDC client** `dawnline` in Keycloak realm `glenr`, with
   redirect URI `<BASE_URL>/auth/callback`. Check the org and role claims in
   a real token against `values/production.yaml`.
5. **Secrets** in the console, never in git:

   | Name | What |
   |---|---|
   | `OIDC_CLIENT_SECRET` | the Keycloak client secret |
   | `SMTP_PASSWORD` | later, with the other `SMTP_*` settings |
   | `LLM_API_KEY` | later, only if the built-in assistant is turned on |

## Addresses

`support.glenr.io` serves Zammad today (internal-support). `BASE_URL` in
`values/production.yaml` says `support.glenr.io`, but until the DNS moves,
set it to web's generated `*.apps.glenr.io` address. Moving the hostname is
a DNS change in Cloudflare and needs Kamidu's OK. Remember to update the
OIDC client's redirect URI at the same time.

## Go-live gate (SPEC §16)

1. Phases 0 to 7 and 9 are merged.
2. The isolation suite is green.
3. A backup restore of `db` has been tested (the `db` resource's Backups tab).
4. Kamidu signs off.

## Changing things

- **Upgrade**: change the image tag in `glenr.yaml` in a PR. Merging deploys;
  the portal migrates at start. Migrations don't roll back on a rollback.
- **Env changes**: a push that changes only `glenr.yaml` env for an image row
  may not roll out. Bump `DEPLOY_REVISION` in `values/production.yaml` in the
  same PR.
- **Removing a resource** from `glenr.yaml` does not delete it. Delete it in
  the console, and say so in the PR.
