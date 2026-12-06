# Dawnline

A small, self-hosted support portal. One installation serves one vendor and
that vendor's customer orgs.

- Org-scoped tickets through the web UI, a REST API and MCP.
- Announcements, with banners and optional email.
- A workspace for human support agents: queue, internal notes, audit log.
- Hooks for AI agents. Events wake agents, agents draft replies, and a human
  approves every draft before a customer sees it.

It is one Go binary and Postgres. No other services.

## Docs

- [docs/INSTALL.md](docs/INSTALL.md): run it locally or in production
- [docs/CONFIG.md](docs/CONFIG.md): every setting
- [docs/IDP-SETUP.md](docs/IDP-SETUP.md): sign-in with Keycloak, Entra ID, Okta or Google
- [docs/SPEC.md](docs/SPEC.md): what it does and why
- [docs/GLENR.md](docs/GLENR.md): Glenr's own installation

## Licence

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
