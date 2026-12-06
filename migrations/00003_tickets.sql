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

CREATE TABLE tickets (
    id           bigserial PRIMARY KEY,
    number       bigserial UNIQUE, -- shown as {PREFIX}-{number}
    org_id       bigint NOT NULL REFERENCES orgs,
    title        text NOT NULL,
    description  text NOT NULL,
    type         text NOT NULL CHECK (type IN ('question', 'incident', 'request')),
    priority     text NOT NULL CHECK (priority IN ('P1', 'P2', 'P3', 'P4')),
    status       text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'open', 'waiting', 'resolved', 'closed')),
    requester_id bigint NOT NULL REFERENCES users,
    assignee_id  bigint REFERENCES users,
    source       text NOT NULL CHECK (source IN ('ui', 'api', 'mcp')),
    follow_up_of bigint REFERENCES tickets,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    resolved_at  timestamptz,
    closed_at    timestamptz,
    search       tsvector GENERATED ALWAYS AS (to_tsvector('english', title || ' ' || description)) STORED
);
CREATE INDEX tickets_org_idx ON tickets (org_id, created_at DESC);
CREATE INDEX tickets_status_idx ON tickets (status, priority, created_at);
CREATE INDEX tickets_search_idx ON tickets USING gin (search);

-- Comments are public replies or internal notes. org_id is copied from
-- the ticket so row-level security can check it without a join.
CREATE TABLE comments (
    id          bigserial PRIMARY KEY,
    ticket_id   bigint NOT NULL REFERENCES tickets ON DELETE CASCADE,
    org_id      bigint NOT NULL REFERENCES orgs,
    kind        text NOT NULL CHECK (kind IN ('public', 'internal')),
    body        text NOT NULL,
    user_id     bigint REFERENCES users, -- human author
    agent_id    bigint, -- AI agent author; the foreign key comes with service accounts
    reviewed_by bigint REFERENCES users, -- set when an approved AI draft is published
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX comments_ticket_idx ON comments (ticket_id, created_at);

ALTER TABLE tickets ENABLE ROW LEVEL SECURITY;
ALTER TABLE tickets FORCE ROW LEVEL SECURITY;
CREATE POLICY tickets_scope ON tickets USING (app_sees_org(org_id));

ALTER TABLE comments ENABLE ROW LEVEL SECURITY;
ALTER TABLE comments FORCE ROW LEVEL SECURITY;
-- Customers never see internal notes, even if a query forgets to filter.
CREATE POLICY comments_scope ON comments
    USING (app_sees_org(org_id) AND (kind = 'public' OR app_is_staff()));

-- +goose Down
DROP TABLE comments;
DROP TABLE tickets;
