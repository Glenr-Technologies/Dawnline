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

# Guide for customers

This guide is for people in a customer org who raise support tickets.

## Signing in

Open the portal address your vendor gave you and sign in with your usual
company account. The portal has no passwords of its own.

After you sign in you see the tickets of every org you belong to. You never
see other customers' tickets. If an org is missing, ask your own IT team or
your vendor: membership comes from your sign-in account.

## Raising a ticket

Go to **Tickets** and choose **New ticket**. Pick:

- **Org**, if you belong to more than one.
- **Type**:
  - **Question**: you want to know something.
  - **Incident**: something is broken.
  - **Request**: you want the vendor to do something.
- **Priority**:
  - **P1**: production is down and there is no workaround.
  - **P2**: major impact, and the workaround is hard.
  - **P3**: minor impact.
  - **P4**: a question or a nice-to-have.

Then give it a short title and describe the problem. Say what you expected,
what happened, and when. Text supports Markdown.

Every ticket gets a reference such as `ACME-42`. Use it when you talk to the
support team.

## Following a ticket

Everyone in your org sees all of the org's tickets, so colleagues can follow
and reply too.

A ticket moves through these statuses:

| Status | Meaning |
|---|---|
| New | Nobody has picked it up yet. |
| Open | The support team is working on it. |
| Waiting on customer | The team needs something from you. Your reply moves it back to Open. |
| Resolved | The team thinks it's fixed. Reply or choose **Reopen** if it isn't. |
| Closed | Done. A resolved ticket closes by itself after a few days (7 by default). |

A closed ticket can't be reopened. Open a follow-up ticket from it instead;
the new ticket links back to the old one.

## AI-assisted replies

Some replies are marked **Prepared with AI assistance, reviewed by** a named
person. An AI drafted that reply and a member of the support team read and
approved it before it reached you. No AI text reaches you without a person
approving it.

## Announcements

**Announcements** lists news from your vendor: maintenance, incidents and
general updates. Active incidents and maintenance also show as a banner at
the top of every page.

## Email

If your vendor has turned email on, you get an email when the support team
replies to your ticket, and when a ticket is resolved or closed.
Announcements may also come by email.

## Using the API or an AI tool

You can work with tickets from a script or from an AI tool such as Claude or
Cursor.

- **AI tools that support MCP sign-in**: add the portal's MCP address,
  `<portal address>/mcp`. The tool opens a sign-in page and asks you to
  allow it. You can disconnect it later under **API tokens**, **Connected
  apps**.
- **Scripts and other tools**: under **API tokens**, create a personal token
  for one org and choose when it expires. Copy it straight away: it is shown
  only once. Send it as `Authorization: Bearer <token>`.

A token or connected tool can do what you can do, and no more. Revoke a
token as soon as you no longer need it.

See [INTEGRATIONS.md](../INTEGRATIONS.md) for the API and the MCP tools.
