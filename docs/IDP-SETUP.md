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

# Identity provider set-up

Dawnline signs everyone in through one OIDC provider: the authorization code
flow with PKCE, state and nonce. It needs three things from the ID token:

1. **Who**: `sub`, `email` (with `email_verified`) and a name.
2. **Role**: a claim whose values say who is a support agent or an admin.
   Everyone else is a customer.
3. **Orgs**: which customer orgs a customer belongs to. Either a claim in the
   token (`ORG_SOURCE=claim`), or managed by an admin in the UI
   (`ORG_SOURCE=manual`).

Every provider needs a client with:

- Redirect URI `<BASE_URL>/auth/callback`
- Scopes `openid email profile`
- A client secret (confidential client), set as `OIDC_CLIENT_SECRET`

Native SAML is not supported. If your provider only speaks SAML, put an OIDC
broker such as Keycloak in front of it.

## Keycloak

1. Create a client `dawnline`: OpenID Connect, client authentication on,
   standard flow only. Set the redirect URI and, under Advanced, PKCE method
   S256.
2. Create groups `support-agents` and `support-admins`, and put your staff in them.
3. On the client's dedicated scope, add mappers:
   - **Group Membership**, token claim name `groups`, full group path off.
   - For orgs, a **User Attribute** mapper: user attribute `orgs`, claim
     `orgs`, multivalued on. Set each customer's `orgs` attribute to the
     names of their orgs. If you use Keycloak Organizations instead, map the
     `organization` claim and set `OIDC_ORG_CLAIM=organization`.

```sh
OIDC_ISSUER=https://id.example.com/realms/example
OIDC_CLIENT_ID=dawnline
OIDC_CLIENT_SECRET=...
```

### Local Keycloak

`deploy/compose` has a Keycloak with a ready realm. It holds Acme Test and
Globex Test customers, an agent and an admin, all on `example.com`.

1. Keycloak must have the same address for your browser and for the portal
   container. Add `127.0.0.1 keycloak` to your hosts file.
2. In `deploy/compose/.env` set `KEYCLOAK_ADMIN_PASSWORD`, `TEST_USER_PASSWORD`
   and `OIDC_CLIENT_SECRET`, and also:

   ```sh
   OIDC_ISSUER=http://keycloak:8180/realms/dawnline
   OIDC_CLIENT_ID=dawnline
   DEV_MODE=false
   ```

3. `docker compose --profile sso up --build`, open http://localhost:8080
   and sign in as `alice@example.com`, `gary@example.com`,
   `sam@example.com` (agent) or `ada@example.com` (admin), with
   `TEST_USER_PASSWORD`.

## Microsoft Entra ID

1. App registrations, New registration. Redirect URI type Web,
   `<BASE_URL>/auth/callback`. Add a client secret.
2. App roles: add `support-agents` and `support-admins`, then assign them to
   staff under Enterprise applications. They arrive in the `roles` claim.
3. Entra has no claim for your customers' orgs. Use `ORG_SOURCE=manual` and
   add customers to orgs under Orgs, or add an optional claim from a
   directory extension attribute.

```sh
OIDC_ISSUER=https://login.microsoftonline.com/<tenant-id>/v2.0
OIDC_ROLE_CLAIM=roles
ORG_SOURCE=manual
```

## Okta

1. Applications, Create App Integration, OIDC, Web Application. Sign-in
   redirect URI `<BASE_URL>/auth/callback`.
2. Security, API, your authorization server, Claims: add `groups` to the ID
   token with a filter such as "starts with support-".
3. For orgs, add a claim `orgs` from a user profile attribute, or use
   `ORG_SOURCE=manual`.

```sh
OIDC_ISSUER=https://<your-org>.okta.com/oauth2/default
```

## Google

Google's tokens have no groups and no orgs. Two settings make it workable:

- Make staff agents by email, or everyone in your Workspace domain by the
  `hd` claim.
- Manage customer orgs in the UI.

```sh
OIDC_ISSUER=https://accounts.google.com
ORG_SOURCE=manual
OIDC_ROLE_CLAIM=email
OIDC_AGENT_VALUES=sam@example.com
OIDC_ADMIN_VALUES=ada@example.com
```

For more control, broker Google through Keycloak.

## Troubleshooting

- **"Sign-in failed"** with `users_email_key` in the log: someone signs in
  with a new subject but an email that already belongs to another user, for
  example after a switch of identity provider. Dawnline won't merge the two
  on its own. If they are the same person, clear the old subject and they
  are linked at the next sign-in:
  `UPDATE users SET subject = NULL WHERE lower(email) = lower('alice@example.com');`
- **A customer sees no orgs**: check the org claim in a real token. With
  `ORG_SOURCE=claim`, memberships are replaced at every sign-in.
- **An agent is treated as a customer**: check the role claim name and that
  the values match `OIDC_AGENT_VALUES` exactly.
