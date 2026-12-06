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

Every source file starts with the licence header. Copy it from any
existing file. CI checks for it.

## Pull requests

- One change per pull request. Small is better.
- Fill in the template: what changed, how you tested it, and screenshots
  for UI changes.
- If you change behaviour, update `docs/SPEC.md` and the user docs in the
  same pull request.
- Add a line under **Unreleased** in [CHANGELOG.md](CHANGELOG.md) for
  anything users will notice.

By contributing, you agree that your work is licensed under Apache-2.0, as
section 5 of the [licence](LICENSE) says.

## Conduct

Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).
