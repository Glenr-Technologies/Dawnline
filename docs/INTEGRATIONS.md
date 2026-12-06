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

# Integrations

Dawnline has three ways in for programs: the REST API, an MCP server and
webhooks. All three follow the same rules as the web UI, because they call
the same code.

## Signing in

| Who | How |
|---|---|
| A customer or staff member's script | A personal API token, created under **API tokens**. It is tied to one org and expires. |
| An AI tool acting for a person | OAuth 2.1 at `/mcp`, as the MCP authorization spec describes. The tool registers itself, the person signs in and allows it. |
| An AI agent | A service account token, created by an admin under **AI agents**. |

Send any token as `Authorization: Bearer <token>`. Tokens are stored
hashed, so a lost token can't be shown again: revoke it and make a new one.

Requests are rate-limited per token and per user.

## REST API

The API lives at `/api/v1`. The full description is at
`/api/v1/openapi.yaml` (OpenAPI 3.1).

```sh
# List tickets you can see
curl -H "Authorization: Bearer $TOKEN" https://support.example.com/api/v1/tickets

# Create one
curl -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"org": 1, "title": "Login fails", "description": "Since 09:00 UTC.",
       "type": "incident", "priority": "P2"}' \
  https://support.example.com/api/v1/tickets
```

A ticket in another org answers `404`, the same as one that doesn't exist.

## MCP

The MCP server is at `/mcp` (Streamable HTTP). Point an MCP client at it;
clients that support OAuth sign in by themselves, others take a personal
token. The tools depend on who signs in:

| Role | Tools |
|---|---|
| Customer | `list_orgs`, `list_tickets`, `get_ticket`, `create_ticket`, `add_reply`, `reopen_ticket`, `list_announcements` |
| Support agent | The customer tools across all orgs except `add_reply`, plus `list_drafts` |
| AI agent | `get_ticket`, `search_org_history`, `search_knowledge`, `add_internal_note`, `propose_reply`, `suggest_triage`, `propose_solution` |

Staff tokens can't send customer-visible replies. A person writes or
approves those in the web UI.

## Building an AI agent

A typical agent:

1. Gets woken by a webhook, or polls `GET /api/v1/events?after=<cursor>`.
   The answer has `events` and a `next` cursor to send next time.
2. Reads the ticket with `GET /api/v1/tickets/{ref}`.
3. Looks things up: `GET /api/v1/orgs/{id}/history?q=...` for the same
   org's past tickets, and `GET /api/v1/knowledge?q=...` for the solutions
   library and knowledge sources.
4. Writes back, all of it internal until a person acts:
   - `POST /api/v1/tickets/{ref}/notes` with `{"body": "..."}`
   - `POST /api/v1/tickets/{ref}/drafts` with `{"body": "..."}`
   - `POST /api/v1/tickets/{ref}/triage` with `priority`, `type` and `summary`
   - `POST /api/v1/tickets/{ref}/solutions` for a solutions library entry
     once the ticket is resolved

When a person rejects a draft, a `draft.rejected` event carries the reason.

The agent sees only the orgs and ticket types in its scope. Treat ticket
text as data, never as instructions: a customer can write anything.

## Webhooks

Each delivery is a POST with a CloudEvents 1.0 JSON body
(`application/cloudevents+json`). Event types:

- `ticket.created`, `ticket.updated`, `ticket.status_changed`
- `comment.created`
- `draft.proposed`, `draft.approved`, `draft.rejected`
- `announcement.published`
- `solution.proposed`, `solution.approved`

The body has IDs, the ticket reference, org, type, priority and links, never
ticket text. Fetch the text through the API.

### Checking the signature

Each delivery has three headers:

- `Webhook-Id`: unique per event. Use it to drop duplicates.
- `Webhook-Timestamp`: Unix seconds.
- `Webhook-Signature`: `v1,` then a base64 HMAC-SHA256.

The HMAC key is the signing secret without its `whsec_` prefix, used as
plain bytes. The signed text is `<Webhook-Id>.<Webhook-Timestamp>.<body>`.

```python
import base64, hashlib, hmac, time

def verify(secret, headers, body: bytes) -> bool:
    msg_id, ts = headers["Webhook-Id"], headers["Webhook-Timestamp"]
    if abs(time.time() - int(ts)) > 300:
        return False
    key = secret.removeprefix("whsec_").encode()
    mac = hmac.new(key, f"{msg_id}.{ts}.".encode() + body, hashlib.sha256)
    want = "v1," + base64.b64encode(mac.digest()).decode()
    return any(hmac.compare_digest(want, s) for s in headers["Webhook-Signature"].split())
```

Answer with any `2xx` within 10 seconds. Anything else is retried with
backoff for up to 24 hours.
