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

# Contributing to Dawnline

Thanks for helping. This page says how to get a change merged.

## Before you start

- **Bugs**: open an issue with steps to reproduce. Security issues go
  through [SECURITY.md](SECURITY.md) instead.
- **Features**: open an issue first and describe the problem. Dawnline is
  meant to stay small, so not every good idea fits. [docs/SPEC.md](docs/SPEC.md)
  is the source of truth for behaviour, and section 15 lists what v1 leaves
  out on purpose.
- **Small fixes** (typos, docs, obvious bugs): just open a pull request.

## Set up

You need Go (the version in `go.mod`) and Postgres 16 or newer.

```sh
go build ./cmd/portal
TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable go test ./...
```

The tests use a real Postgres. The role in `TEST_DATABASE_URL` must be able
to create databases and roles. Each test gets a fresh database and runs as a
non-superuser, so row-level security applies.

To click around, run the [compose example](docs/INSTALL.md#try-it-locally).

## Rules the code keeps

These are tested. A change that breaks one won't be merged.

1. A customer reads and writes only their own orgs. Another org's ticket
   answers 404.
2. Customers never see internal notes or AI drafts, anywhere.
3. No AI text reaches a customer until a person approves it in the web UI.
4. AI context for one org never includes another org's tickets.
5. Event payloads carry IDs and metadata, never ticket text.
6. The web UI, REST API and MCP call the same service functions.

And where code goes:

- All SQL lives in `internal/store`. Org-scoped functions take the caller
  and filter in SQL. New org-scoped tables get row-level security.
- Business rules live in `internal/service`, not in handlers.
- Every state change writes to the audit log.

## Style

- `gofmt`, `go vet` and `staticcheck` must pass. CI runs them.
- Keep it boring: standard library first, server-rendered HTML with a little plain JS,
  plain CSS, no JavaScript build.
- Short, plain comments that say why, not what.
- Tests for new behaviour. No mocks for the store: test against Postgres.
- Use made-up data only: "Acme Test", "Globex Test" and `example.com` emails.

## Dependencies

Ask in an issue before adding one. It must use a permissive licence:
Apache-2.0, MIT, BSD-2/3, ISC or PostgreSQL. CI rejects GPL, LGPL, AGPL,
MPL, SSPL, BSL and anything else not on that list. Say the licence in your
pull request.

## Licence headers

Every file starts with the Apache-2.0 licence header, written in that
file's comment style. Copy it from a file of the same kind. CI checks for
it. JSON, `go.mod`, `go.sum` and bundled third-party files are exempt.

## Pull requests

- Fork the repository, push a branch to your fork and open a pull request
  against `dev`. Only maintainers push to this repository. A maintainer
  approves CI runs for first-time contributors and reviews every change.
- One change per pull request. Small is better.
- Fill in the template: what changed, how you tested it, and screenshots
  for UI changes.
- If you change behaviour, update `docs/SPEC.md` and the user docs in the
  same pull request.
- Add a line under **Unreleased** in [CHANGELOG.md](CHANGELOG.md) for
  anything users will notice.

## Branches and releases

- `dev` is where pull requests land. It is the newest code and may be
  rough.
- `main` holds the latest release and is always stable. Nothing lands on
  `main` except a release.
- To release, a maintainer opens a pull request from `dev` into `main`,
  merges it with a merge commit, then tags that commit on `main` (for
  example `v1.1.0`). The release workflow builds the image from the tag and
  refuses tags that aren't on `main`.

By contributing, you agree that your work is licensed under Apache-2.0, as
section 5 of the [licence](LICENSE) says.

## Conduct

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).
