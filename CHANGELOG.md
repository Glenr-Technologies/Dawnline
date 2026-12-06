# Changelog

All notable changes are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions
follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

The first release.

### Added

- Sign-in through any OIDC provider, with orgs and roles taken from the
  token or managed by an admin.
- Org-scoped tickets with types, priorities and statuses, in the web UI, a
  REST API (OpenAPI 3.1) and an MCP server.
- Postgres row-level security behind the org checks in the code.
- A support agent workspace: queue, assignment, internal notes, audit log.
- Announcements to all or selected orgs, with banners and optional email.
- AI agent service accounts with org and ticket-type scopes, and an Agent
  API for notes, reply drafts, triage suggestions and solutions library
  entries.
- Human review of every AI draft before a customer sees it.
- CloudEvents webhooks with signatures, retries and a dead-letter view,
  plus a pull endpoint for events.
- Personal API tokens and OAuth 2.1 for MCP clients.
- Knowledge sources (sitemaps, URL lists, Markdown archives), a
  de-identified solutions library, and an optional built-in assistant for
  OpenAI-compatible APIs and Anthropic.
- Email notifications over SMTP.
- A distroless container image, a compose example with Keycloak, and a
  Score file.
