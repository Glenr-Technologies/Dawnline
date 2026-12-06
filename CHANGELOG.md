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
