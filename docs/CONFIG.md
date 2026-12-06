# Configuration

Dawnline reads all its settings from environment variables at start-up. A
missing or bad value stops it with a message naming every problem at once.
`.env.example` lists every variable.

Secrets (`OIDC_CLIENT_SECRET`, `SMTP_PASSWORD`, `LLM_API_KEY` and the
password in `DATABASE_URL`) come from the environment or your platform's
secret store. Never put them in a file you commit.

## Core

| Variable | Default | What it does |
|---|---|---|
| `APP_ENV` | `development` | `production` turns on the production checks: no dev login, and the database role must not bypass row-level security. |
| `DEV_MODE` | `false` | Shows a dev login that lets you pick any user, role and org. Not allowed with `APP_ENV=production`. |
| `PORT` | `8080` | The port to listen on. |
| `BASE_URL` | required | The public address, such as `https://support.example.com`. Used in links, emails, events and OAuth. |
| `DATABASE_URL` | required | A Postgres URL. It may refer to other variables as `${NAME}`, such as `${DB_URL}`, for platforms that hand out the address under another name. A bare `$` is left as it is. |
| `TRUSTED_PROXIES` | none | Comma-separated CIDRs, such as `10.0.0.0/8`. `X-Forwarded-For` is only believed from these. |

## Tickets and sessions

| Variable | Default | What it does |
|---|---|---|
| `TICKET_PREFIX` | `SUP` | Ticket references look like `SUP-42`. |
| `AUTO_CLOSE_DAYS` | `7` | Resolved tickets close after this many days. A customer can reopen until then. |
| `SESSION_MAX_AGE` | `8h` | How long a web sign-in lasts. |

## Branding

| Variable | Default | What it does |
|---|---|---|
| `BRAND_NAME` | `Support` | Shown in the header, page titles and email subjects. |
| `BRAND_COLOR` | `#c2410c` | The accent colour, as hex. Buttons put white text on it, so pick a colour dark enough to read (4.5:1 contrast). |
| `BRAND_LOGO_URL` | none | An image shown next to the name. |

## Sign-in (OIDC)

See [IDP-SETUP.md](IDP-SETUP.md) for examples.

| Variable | Default | What it does |
|---|---|---|
| `OIDC_ISSUER` | required unless `DEV_MODE` | The issuer URL. Discovery runs at start-up. |
| `OIDC_CLIENT_ID` | required unless `DEV_MODE` | |
| `OIDC_CLIENT_SECRET` | none | Leave empty for a public client. |
| `OIDC_SCOPES` | `openid,email,profile` | |
| `OIDC_ROLE_CLAIM` | `groups` | The claim with the user's groups or roles. |
| `OIDC_AGENT_VALUES` | `support-agents` | Values in that claim that make someone a support agent. Comma-separated. |
| `OIDC_ADMIN_VALUES` | `support-admins` | Values that make someone an admin. Admins are agents too. |
| `ORG_SOURCE` | `claim` | `claim`: org memberships come from the token at every sign-in. `manual`: admins manage orgs in the UI and the claim is ignored. |
| `OIDC_ORG_CLAIM` | `orgs` | The claim with the user's orgs: a list of strings, or a list of objects. |
| `OIDC_ORG_ID_FIELD` | `id` | For objects: the field with the org's stable ID. |
| `OIDC_ORG_NAME_FIELD` | `name` | For objects: the field with the org's display name. |

Everyone who isn't an agent or admin is a customer, and sees only the orgs
in their token.

## Email

Off unless `SMTP_HOST` is set. Who gets which email is in SPEC C8.

| Variable | Default | What it does |
|---|---|---|
| `SMTP_HOST` | none | Turns email on. |
| `SMTP_PORT` | `587` | 465 uses TLS from the start. Other ports use STARTTLS when the server offers it. |
| `SMTP_USERNAME` | none | Leave empty for no authentication. |
| `SMTP_PASSWORD` | none | Secret. |
| `SMTP_FROM` | required with `SMTP_HOST` | Such as `Support <support@example.com>`. |

## Built-in assistant and knowledge

The assistant is off by default. External AI agents work without it.

| Variable | Default | What it does |
|---|---|---|
| `ASSISTANT_ENABLED` | `false` | Turns the built-in assistant on. |
| `LLM_PROVIDER` | none | `openai` (any OpenAI-compatible chat completions API, self-hosted ones included) or `anthropic`. |
| `LLM_BASE_URL` | none | Required for `openai`, such as `https://api.example.com/v1`. For `anthropic` it defaults to Anthropic's API. |
| `LLM_API_KEY` | none | Secret. Required for `anthropic`. |
| `LLM_MODEL` | none | Required. Dawnline bakes in no model. |
| `KNOWLEDGE_REFRESH_INTERVAL` | `24h` | How often knowledge sources are fetched again. At least `1m`. |

Knowledge sources themselves are added by an admin under AI knowledge.

Auto-send is not a setting. Every AI reply needs a human to approve it in
the web UI.
