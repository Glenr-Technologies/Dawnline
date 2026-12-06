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

# Support Portal — product spec and design (v2)

_Status: draft, 6 Dec 2026. Owner: Kamidu. Working name: support-portal. Product name to be decided._

## 1. What it is
An open-source (Apache-2.0), lightweight, self-hosted support portal. One installation serves one vendor and that vendor's customer orgs. Glenr runs the first installation at `support.glenr.io`.

It does four things:
1. **Org-scoped tickets**, through the web UI, a REST API and MCP.
2. **Announcements** to all orgs or to selected orgs.
3. **A workspace for human support agents.**
4. **Hooks for AI agents.**
   - Events wake agents.
   - Agents investigate, add internal notes and draft replies.
   - A human approves every draft before anything reaches a customer.

## 2. Principles
- **Isolation by design.** No customer data crosses orgs. That includes data flowing through AI.
- **A human stays in the loop.** In v1, no AI-written text reaches a customer without a human approving it.
- **Open standards.** OIDC, OAuth 2.1, MCP, CloudEvents, OpenAPI and SMTP. SCIM later.
- **Agent-agnostic and model-agnostic.** The portal fires events and exposes APIs. Which agent or model runs is the installation's choice.
- **Small.** One Go binary, with Postgres as its only dependency.
- **Licensing.** Our code is Apache-2.0. Dependencies must use a permissive licence (Apache-2.0, MIT, BSD, ISC or PostgreSQL). No GPL, LGPL, AGPL, MPL, SSPL, BSL or other copyleft or source-available licences.

## 3. Actors
| Actor | What it is |
|---|---|
| **Customer user** | A person in a customer org. Signs in through the installation's SSO. |
| **Customer AI tool** | Claude, Cursor or the customer's own agent, acting *as* a customer user through MCP or the API. |
| **Human agent** | Support staff of the vendor (Glenr staff on Glenr's installation). |
| **Installation admin** | A human agent who also configures the installation. |
| **AI agent** | A machine identity (service account). Either an external agent the installation wires up, or the optional built-in assistant. |

## 4. Use cases

### Customer user (web UI, API or MCP)
- **C1.** Sign in with the installation's SSO.
- **C2.** See every ticket of the orgs they belong to, and no other org's.
- **C3.** Create a ticket: type (Question / Incident / Request), priority, title, description.
- **C4.** Reply, follow status, reopen a resolved ticket.
- **C5.** Read announcements, with a banner for active incidents and maintenance.
- **C6.** Create, list and revoke personal API tokens scoped to one org.
- **C7.** Connect an AI tool through MCP and create or read tickets from it.
- **C8.** Get an email on agent replies and status changes, if SMTP is set.
  - Status emails go out for resolved and closed. Other status changes follow a reply, which already sends one.
  - Each email goes to one person. Someone who leaves an org gets no more mail about its tickets.
  - A new AI draft emails the ticket's assignee. An unassigned draft waits on the Drafts page.

### Human agent
- **H1.** Work a queue across all orgs: unassigned first, then by priority, then by age. Filters and search.
- **H2.** Assign, change status, priority and type, reply, write internal notes.
- **H3.** Review AI drafts: approve, edit and approve, or reject with a reason.
- **H4.** See AI investigation notes and triage suggestions on the ticket, and apply them with one click.
- **H5.** Approve or reject AI-drafted solution-library entries (see §9).
- **H6.** Publish announcements to all or selected orgs, optionally by email.

### Installation admin
- **A1.** Configure SSO: the OIDC provider, the claim that carries org membership, and the claims or groups that map to roles.
- **A2.** Manage orgs and members by hand when the IdP has no org claim. Set each org's ticket prefix.
- **A3.** Create AI agent service accounts with scopes: which orgs, which ticket types.
- **A4.** Configure event subscriptions (webhooks), and view delivery logs and failed deliveries.
- **A5.** Configure knowledge sources and the LLM provider for the built-in assistant.
- **A6.** Set branding, SMTP and the auto-send policy. Branding (name, accent and sidebar colours, light, dark or system theme, logo, favicon, sign-in tagline and support email) comes from `BRAND_*` settings, so an install can be fully white-labelled. The auto-send policy stays off in v1; only the data model exists.
- **A7.** Read the audit log.

### AI agent
- **AI1.** Is woken by an event, such as an incident being created.
- **AI2.** Reads the ticket and its thread, plus what its scope allows: the same org's past tickets, the solutions library and the knowledge sources.
- **AI3.** Posts **internal notes** (investigation findings). No approval needed, because customers never see them.
- **AI4.** Proposes a **reply draft**, which waits for a human.
- **AI5.** Suggests triage: priority, type, a summary.
- **AI6.** When a ticket is resolved, drafts a de-identified solution-library entry.
- **What it can never do:** publish to a customer directly, change status, close a ticket, or read orgs outside its scope.

## 5. Key flows

**Incident**
1. A customer creates an Incident through the UI or MCP.
2. The portal writes the ticket and a `ticket.created` event in the same transaction.
3. The event dispatcher POSTs a CloudEvent to the subscribed agent's webhook. Glenr's own investigation agent is one such subscriber.
4. The agent calls the Agent API to read the ticket, investigates with its own tools, posts internal notes, and proposes a reply.
5. The human agent is notified of the new draft. They approve, edit and approve, or reject it.
6. The approved reply is published with the label "Prepared with AI assistance, reviewed by {name}".
7. The customer is notified.

**Simple question**
1. A customer creates a Question.
2. The built-in assistant, or an external agent, drafts an answer citing its sources: docs, the same org's history and library entries.
3. A human approves it, and it's published.

**Customer AI tool**
1. The customer's tool connects to `/mcp` and signs in with OAuth through the installation's SSO, or with a personal API token.
2. It calls `create_ticket`, `list_tickets`, `get_ticket` or `add_reply`. It sees exactly what that user would see in the UI.

**Learning loop**
1. A ticket is resolved.
2. The AI drafts a de-identified problem and solution entry.
3. A human approves it into the solutions library.
4. Future answers for any org can draw on it.

## 6. Identity (per installation)
- **One OIDC provider per installation**, set in config: issuer, client ID and secret.
  - Native SAML is not in v1. An IdP that only speaks SAML goes through an OIDC broker such as Keycloak (Apache-2.0). That set-up is documented, not built in.
- **Claim mapping is config**, so it works with any IdP:
  - **Org membership:** the claim name, plus which fields hold the org ID and display name.
  - **Roles:** the claim or groups that map to `agent` and `admin`. The default for those not mapped is `customer`.
- **Where org membership comes from:** `claim` (the default) or `manual`.
  - In `claim` mode, memberships are replaced at each login so they match the IdP exactly.
  - SCIM 2.0 provisioning comes later.
- **Sessions** are server-side in Postgres, with a configurable maximum age (default 8h).
- **Glenr's installation** uses Glenr identity. Glenr customers who bring their own IdP are federated *inside* Glenr identity. That's Glenr's concern, not the product's.

## 7. Tickets and comments
- **Reference:** `{PREFIX}-{n}`, such as `ACME-42`. The prefix tells staff which org a ticket belongs to at a glance.
  - Each org has its own prefix: 2 to 10 capital letters or digits, starting with a letter, unique in the installation.
  - An admin sets it when creating the org. Left blank, and for orgs created from the IdP claim, it comes from the first word of the org name (`Acme Test` gives `ACME`, then `ACME2` if that is taken).
  - Vulgar or hateful prefixes (a blocklist in `internal/store/badprefix.go`, including digit-for-letter spellings such as `N1GA`) are refused when typed and never generated; a name that would give one gets `ORG` instead.
  - An admin can change it until the org's first ticket. After that it is fixed, so references in emails, links and events keep working.
  - `n` counts up from 1 within each org, with no gaps. The counter is bumped in the same transaction as the insert, so concurrent tickets get distinct numbers and a rolled-back insert gives its number back.
  - References are not case-sensitive. Searching for a reference finds that ticket.
- **Fields:** org, title, description, type, priority (P1–P4 with help text), status, requester, assignee, source (ui / api / mcp), timestamps.
- **Statuses:** New → Open → Waiting on customer → Resolved → Closed.
  - A customer reply on Waiting moves the ticket to Open. A customer reply on Resolved reopens it.
  - Resolved auto-closes after 7 days (configurable).
  - Closed is final. A follow-up ticket links back to it.
- **Visibility:** every member of an org sees all of that org's tickets.
- **Comment kinds:**
  - `public`: from a customer, or an approved agent reply.
  - `internal`: agents and AI agents only.
- **Drafts** are AI proposals, kept in their own table, never visible to customers. An approved draft becomes a `public` comment that links back to it.
- **Draft lifecycle:** proposed → approved (published as a new public comment, recording the approver and the diff between the original and published text) | rejected (with a reason, which sends a `draft.rejected` event back to the agent) | superseded.
- **Auto-send:** the data model has a per-org, per-ticket-type policy. It stays off in v1, and nothing auto-sends.

## 8. Events
- **Outbox.** Every event is written to an outbox table in the same transaction as the change.
- **Push delivery.**
  - Format: CloudEvents 1.0 (JSON), sent as HTTPS POSTs to subscriptions the admin configures.
  - Subscriptions filter on event type, ticket type, priority and org.
  - Each delivery is HMAC-SHA256 signed and carries a timestamp header.
  - Failed deliveries retry with exponential backoff for up to 24h. After that they land in a dead-letter view in the admin.
- **Pull delivery.** `GET /api/v1/events?after={cursor}` serves agents that can't receive webhooks.
- **Small payloads.** An event carries IDs, type, org, priority and links, but no ticket text. Agents fetch the content through the Agent API, which checks their scope. A misconfigured endpoint therefore never receives customer data.
- **Event types:**
  - `ticket.created`, `ticket.updated`, `ticket.status_changed`
  - `comment.created` (public and internal)
  - `draft.proposed`, `draft.approved`, `draft.rejected`
  - `announcement.published`
  - `solution.proposed`, `solution.approved`

## 9. Knowledge for AI answers
1. **Knowledge sources** are set per installation: a sitemap, a list of URLs, or a `.tar.gz` archive of markdown (such as a Git host's tarball of a docs repo, so the image needs no `git`). They're fetched on a schedule and indexed with Postgres full-text search. The fetcher stays on each source's host: it skips sitemap links to other hosts and refuses redirects to them. Glenr's installation indexes Glenr documentation.
2. **Same-org history:** the raw past tickets of the org asking. Never another org's.
3. **Solutions library:** the only knowledge that crosses orgs.
   - An entry is drafted from a resolved ticket as a generic problem and solution, with no names, org names, emails, hostnames, IPs, IDs or secrets.
   - An automatic redaction pass runs first. A human then approves the entry.
   - The library links back to the source ticket for agents only.
- **Enforcement.** Retrieval goes through the store layer with the caller's scope. A request for org X can read only X's tickets, the library and the knowledge sources.

## 10. Built-in assistant (optional, off by default)
- A first-party AI agent that runs inside the binary. It uses the same Agent API rules as external agents, with no shortcuts.
- **Pluggable LLM.** A provider interface with two v1 adapters:
  - Any OpenAI-compatible chat API. This also covers self-hosted model servers.
  - Anthropic.
  - The installation chooses one; the product bakes in no model.
- **What it does:**
  - Questions: drafts an answer with its sources cited.
  - Incidents: writes a summary as an internal note, plus a triage suggestion.
  - Resolved tickets: drafts the solution-library entry.
  - It runs as a built-in service account. An admin can disable that account to stop it.
  - A question with no matching sources gets an internal note instead of a draft, so the model never answers from nothing.
- **What it doesn't do:** deep investigation (reading logs, metrics or deploy state). That belongs to external agents the installation wires up. Glenr builds its own.

## 11. APIs
- **REST:** `/api/v1`, described in OpenAPI 3.1. The UI, REST and MCP all go through one service layer, so the rules are the same everywhere.
- **MCP server:** Streamable HTTP at `/mcp`. The tools offered depend on the caller's role.
  - **Customer:** `list_orgs`, `list_tickets`, `get_ticket`, `create_ticket`, `add_reply`, `reopen_ticket`, `list_announcements`.
  - **AI agent:** `get_ticket`, `search_org_history`, `search_knowledge`, `add_internal_note`, `propose_reply`, `suggest_triage`, `propose_solution`.
  - **Human agent:** the customer tools across all orgs, except `add_reply`, plus `list_drafts` (read-only). A staff member's personal or OAuth token is how an AI client acts for them, so it can read, create tickets and reopen them, but a reply that customers see is written in the web UI. The REST API refuses those replies too. Approving a draft happens only in the UI, so a human always looks at it. The audit log records which token or OAuth app made each change.
- **Authentication for the API and MCP:**
  - **OAuth 2.1, following the MCP authorization spec.** The portal is the authorization server for its own API and hands login off to the installation's IdP. It supports PKCE, dynamic client registration and protected-resource metadata.
  - **Personal API tokens.** Each token is scoped to one org, has an expiry, can be revoked, and is stored hashed.
  - **AI agent service accounts** use tokens the admin issues, with scopes.
- Rate limits apply per token and per user.

## 12. Architecture
- **One Go binary, one instance in v1.** It contains:
  - the web UI (server-rendered pages; one small JS file adds live filtering)
  - the REST API and the MCP server
  - auth
  - the event dispatcher
  - schedulers: auto-close and knowledge refresh
  - the optional built-in assistant
- **Postgres is the only dependency.**
  - It holds data, sessions, the outbox and full-text search.
  - **Row-level security** on every org-scoped table backs up the store-layer checks.
- **Later:** split the dispatcher and assistant into a worker mode when scale needs it.

## 13. Isolation rules (each one is a test)
- A customer never sees another org's ticket through the list, search, direct URL, API, MCP, events or emails.
- Customers never see internal notes or drafts.
- An AI agent never reads outside its scoped orgs. Another org's history never appears in the context for an AI answer.
- Only human-approved, de-identified library entries cross orgs.
- Event payloads never contain ticket text.

## 14. Packaging
- A distroless container image, plus a `docker-compose.yml` example: the portal, Postgres, and an optional Keycloak for local SSO.
- A Score file (CNCF) for Glenr and other Score platforms. A Helm chart later.
- Glenr-specific deploy files live only in `deploy/glenr/`. There is no Glenr-specific code in the product.
- Install, configuration and IdP set-up docs, with Keycloak, Entra ID, Okta and Google as examples.

## 15. Out of scope for v1
- Customer-facing knowledge base (knowledge feeds the AI only)
- Live chat, email-to-ticket, SLA timers, CSAT
- Attachments (planned for v1.1)
- Native SAML and SCIM
- Webhooks for customer orgs
- Auto-send (the data model exists; the feature stays off)

## 16. Build phases (one PR each)
0. **Skeleton:** repo, CI, licence checks, migrations, health endpoints, layout.
1. **Identity:** OIDC, claim mapping, manual orgs, sessions, row-level security, isolation-test harness.
2. **Tickets:** customer UI and REST API.
3. **Human agent workspace:** queue, internal notes, audit log.
4. **Announcements.**
5. **Events and AI agents:** outbox, CloudEvents webhooks, delivery log, pull endpoint, service accounts, Agent API.
6. **Drafts and approval workflow.**
7. **MCP server:** personal API tokens first, then OAuth 2.1.
8. **AI knowledge:** knowledge sources, solutions library, built-in assistant with pluggable LLM.
9. **Email notifications.**
10. **Packaging and Glenr deploy.** The deploy itself needs Kamidu's OK.

**Glenr go-live gate:**
1. Phases 0–7 and 9 are done.
2. The isolation suite is green.
3. A backup restore has been tested.
4. Kamidu signs off.

## 17. Open points (defaults applied until decided)
| Point | Default |
|---|---|
| Native SAML | No. Use an OIDC broker. |
| "Link documentation" for other organizations | Per installation. Per customer org later if needed. |
| Webhooks for customer orgs | Later. |
| Product name and public repo | Repo stays private until v1, then goes public. |
