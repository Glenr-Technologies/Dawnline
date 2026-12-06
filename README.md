# Dawnline

A small, self-hosted support portal. One installation serves one vendor and
that vendor's customer orgs.

- **Tickets**, scoped to each customer org, through the web UI, a REST API
  and MCP. Customers never see another org's tickets.
- **Announcements**, with banners and optional email.
- **A workspace for support agents**: queue, internal notes, audit log.
- **Hooks for AI agents.** Events wake agents, agents draft replies, and a
  person approves every draft before a customer sees it.

It is one Go binary and Postgres. No other services.

## Try it

```sh
cd deploy/compose
cp .env.example .env   # set the two passwords
docker compose up --build
```

Open http://localhost:8080 and use the dev login. [INSTALL.md](docs/INSTALL.md)
covers production.

## Docs

- Using it: guides for [customers](docs/guides/customers.md),
  [support agents](docs/guides/agents.md) and [admins](docs/guides/admins.md)
- Running it: [install](docs/INSTALL.md), [configuration](docs/CONFIG.md),
  [sign-in set-up](docs/IDP-SETUP.md), [operations](docs/OPERATIONS.md)
- Building on it: [API, MCP and webhooks](docs/INTEGRATIONS.md)
- Design: [SPEC.md](docs/SPEC.md)

## Contributing

Bug reports, fixes and ideas are welcome. Read
[CONTRIBUTING.md](CONTRIBUTING.md) first. Report security issues privately,
as [SECURITY.md](SECURITY.md) explains, not in a public issue.

## Licence

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
