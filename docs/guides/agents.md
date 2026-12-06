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

# Guide for support agents

This guide is for the vendor's support staff. You are an agent if your
sign-in account is in the agent group your admin configured.

## The queue

**Queue** shows tickets from every org. Unassigned tickets come first, then
higher priority, then older. Filter by status, org, assignee, type and
priority, or search the title and text.

## Working a ticket

Open a ticket to see the conversation and, on the side, its details.

- **Assign** it to yourself or a colleague, and set status, priority and
  type. Choose **Save**.
- **Reply** to send a message the customer sees. Customers get an email if
  email is on.
- **Internal note** for anything customers must not see: findings, links,
  hand-over notes. Notes are visible only to staff and AI agents.

Set **Waiting on customer** when you need something from them. Their reply
moves the ticket back to Open. Set **Resolved** when you think it's fixed.
It closes by itself after a few days unless the customer reopens it.

## AI help

AI agents can work on tickets alongside you. They never talk to customers
directly. They can:

- add **internal notes** with what they found,
- **suggest triage**: a priority, type and summary. Choose **Apply** or
  **Dismiss**,
- **propose a reply** for you to review.

### Reviewing drafts

**Drafts** lists AI replies waiting for review. A new draft on a ticket
assigned to you also sends you an email.

Open a draft and read it as if you wrote it. Then either:

- **Approve and send**, after editing it if needed. The customer sees it
  marked "Prepared with AI assistance, reviewed by" your name.
- **Reject** with a reason. The reason goes back to the AI agent so it can
  try again.

The ticket's **Draft history** keeps every draft, who approved or rejected
it, and what you changed.

Treat a draft as a proposal, not an instruction. Check facts, links and
commands, and make sure it says nothing about another customer.

## Solutions library

When a ticket is resolved, an AI agent may draft a general problem and
solution for the **Solutions** library. Approved entries help answer tickets
from **any** org, so review them carefully:

- No names, company names, emails, hostnames, IP addresses, IDs or secrets.
- The text should make sense to someone who has never seen the ticket.

Approve it into the library, or reject it.

## Announcements

Under **Announcements**, publish news to every org or to selected orgs.
Pick a kind (Info, Maintenance or Incident), how long a banner shows, and
whether to also send it by email.

## Using the API or an AI tool yourself

You can create a personal token under **API tokens**, or connect an AI tool
through MCP. A staff token can read tickets, create them and reopen them for
you. It can't send customer-visible replies or approve drafts: those happen
in the web UI, so a person always checks them. The audit log records which
token or app made each change.
