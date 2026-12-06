-- Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).
--
-- Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
-- Version 2.0 (the "License"); you may not use this file except
-- in compliance with the License.
-- You may obtain a copy of the License at
--
--     http://www.apache.org/licenses/LICENSE-2.0
--
-- Unless required by applicable law or agreed to in writing,
-- software distributed under the License is distributed on an
-- "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
-- KIND, either express or implied. See the License for the
-- specific language governing permissions and limitations
-- under the License.

-- +goose Up

-- AI agents sign in as service accounts. A service account is scoped to
-- some orgs (or all) and, optionally, to some ticket types.
CREATE TABLE service_accounts (
    id           bigserial PRIMARY KEY,
    name         text NOT NULL,
    token_hash   bytea NOT NULL UNIQUE,
    all_orgs     boolean NOT NULL DEFAULT false,
    ticket_types text[] NOT NULL DEFAULT '{}', -- empty means all types
    builtin      boolean NOT NULL DEFAULT false, -- the built-in assistant
    created_at   timestamptz NOT NULL DEFAULT now(),
    disabled_at  timestamptz
);

CREATE TABLE service_account_orgs (
    service_account_id bigint NOT NULL REFERENCES service_accounts ON DELETE CASCADE,
    org_id             bigint NOT NULL REFERENCES orgs ON DELETE CASCADE,
    PRIMARY KEY (service_account_id, org_id)
);

ALTER TABLE comments ADD FOREIGN KEY (agent_id) REFERENCES service_accounts;
ALTER TABLE audit_log ADD FOREIGN KEY (agent_id) REFERENCES service_accounts ON DELETE SET NULL;

-- The outbox. Events are written in the same transaction as the change.
-- data holds IDs and metadata only, never ticket text.
CREATE TABLE events (
    id         bigserial PRIMARY KEY,
    type       text NOT NULL,
    org_id     bigint REFERENCES orgs ON DELETE CASCADE, -- null for installation-wide events
    data       jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    fanned_out boolean NOT NULL DEFAULT false -- deliveries have been created
);
CREATE INDEX events_fan_out_idx ON events (id) WHERE NOT fanned_out;

ALTER TABLE events ENABLE ROW LEVEL SECURITY;
ALTER TABLE events FORCE ROW LEVEL SECURITY;
CREATE POLICY events_scope ON events USING (org_id IS NULL OR app_sees_org(org_id));

-- Webhook subscriptions. Empty filter arrays match everything.
CREATE TABLE webhooks (
    id           bigserial PRIMARY KEY,
    url          text NOT NULL,
    secret       text NOT NULL, -- needed in the clear to sign deliveries
    event_types  text[] NOT NULL DEFAULT '{}',
    ticket_types text[] NOT NULL DEFAULT '{}',
    priorities   text[] NOT NULL DEFAULT '{}',
    org_ids      bigint[] NOT NULL DEFAULT '{}',
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE deliveries (
    id              bigserial PRIMARY KEY,
    webhook_id      bigint NOT NULL REFERENCES webhooks ON DELETE CASCADE,
    event_id        bigint NOT NULL REFERENCES events ON DELETE CASCADE,
    status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'dead')),
    attempts        int NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_status     int,
    last_error      text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    delivered_at    timestamptz,
    UNIQUE (webhook_id, event_id)
);
CREATE INDEX deliveries_due_idx ON deliveries (next_attempt_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE deliveries;
DROP TABLE webhooks;
DROP TABLE events;
ALTER TABLE audit_log DROP CONSTRAINT audit_log_agent_id_fkey;
ALTER TABLE comments DROP CONSTRAINT comments_agent_id_fkey;
DROP TABLE service_account_orgs;
DROP TABLE service_accounts;
