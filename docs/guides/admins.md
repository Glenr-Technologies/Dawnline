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

# Guide for admins

Admins are support agents who also configure the installation. Everything
in the [agent guide](agents.md) applies to you too. Admins also see **AI
agents**, **Webhooks**, **AI knowledge** and the **Audit log**, and can
change **Orgs**, which agents can only read.

Installation settings (sign-in, email, branding, the built-in assistant)
are environment variables. See [CONFIG.md](../CONFIG.md).

## Orgs and members

How orgs work depends on `ORG_SOURCE`:

- **`claim`** (default): your identity provider says which orgs each
  customer belongs to. Orgs are created on first sign-in, and memberships
  are replaced at every sign-in. Changes in **Orgs** don't stick.
- **`manual`**: create orgs under **Orgs**, open one, and add customers by
  email. Remove them there too. Someone removed from an org loses access
  and gets no more email about its tickets.

## AI agents

An AI agent is a service account for an external program, such as your own
investigation agent. Under **AI agents**, choose **Add an AI agent**:

- **Orgs**: all orgs, or only the ones you pick.
- **Ticket types**: all, or only some.

The token is shown once. Store it in the agent's secret store.

An agent can read tickets in its scope, search that org's history, the
solutions library and the knowledge sources, add internal notes, propose
replies and suggest triage. It can never reply to a customer, change a
ticket's status or read an org outside its scope.

Choose **Disable** to stop an agent at once. The built-in assistant has its
own account here; disabling it stops the assistant.

How agents call the portal is in [INTEGRATIONS.md](../INTEGRATIONS.md).

## Webhooks

Webhooks wake your agents when something happens. Under **Webhooks**, add
an HTTPS URL and, optionally, filter by event type, ticket type, priority
and org. An empty filter matches everything.

The signing secret is shown once. Your receiver uses it to check each
delivery; see [INTEGRATIONS.md](../INTEGRATIONS.md#webhooks).

Events carry IDs and metadata, never ticket text, so a wrong URL leaks no
customer data. Failed deliveries retry with backoff for 24 hours, then show
as **Dead**. Fix the receiver and choose **Retry**.

## AI knowledge

**AI knowledge** shows whether the built-in assistant is on, and manages
the documentation AI agents may cite. Add a source as:

- a sitemap URL,
- a list of page URLs, one per line, or
- a `.tar.gz` of Markdown files, such as a Git host's tarball of a docs repo.

Sources are fetched now and then on a schedule (`KNOWLEDGE_REFRESH_INTERVAL`,
default daily). **Fetch all now** refreshes them at once. The fetcher stays
on each source's host.

Customers don't see knowledge sources directly. AI answers may cite them.

## Audit log

The **Audit log** records every change: who did it, when, on which org and
ticket, and through what (web, a personal token or an OAuth app). It is
read-only.

## Human approval

Auto-send is off and there is no setting to turn it on. Every AI reply
needs a person to approve it in the web UI.
