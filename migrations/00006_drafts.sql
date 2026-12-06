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

-- Drafts are reply proposals from AI agents. A human approves each one
-- before a customer sees anything.
CREATE TABLE drafts (
    id             bigserial PRIMARY KEY,
    ticket_id      bigint NOT NULL REFERENCES tickets ON DELETE CASCADE,
    org_id         bigint NOT NULL REFERENCES orgs,
    body           text NOT NULL, -- as the agent proposed it
    status         text NOT NULL DEFAULT 'proposed'
                   CHECK (status IN ('proposed', 'approved', 'rejected', 'superseded')),
    proposed_by    bigint NOT NULL REFERENCES service_accounts,
    decided_by     bigint REFERENCES users,
    decided_at     timestamptz,
    reason         text, -- why it was rejected
    published_body text, -- what was sent, after any edits
    comment_id     bigint REFERENCES comments,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX drafts_ticket_idx ON drafts (ticket_id, created_at);
CREATE INDEX drafts_proposed_idx ON drafts (created_at) WHERE status = 'proposed';

-- Triage suggestions from AI agents, applied or dismissed by a human.
CREATE TABLE triage_suggestions (
    id          bigserial PRIMARY KEY,
    ticket_id   bigint NOT NULL REFERENCES tickets ON DELETE CASCADE,
    org_id      bigint NOT NULL REFERENCES orgs,
    priority    text CHECK (priority IN ('P1', 'P2', 'P3', 'P4')),
    type        text CHECK (type IN ('question', 'incident', 'request')),
    summary     text NOT NULL DEFAULT '',
    status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'applied', 'dismissed', 'superseded')),
    proposed_by bigint NOT NULL REFERENCES service_accounts,
    decided_by  bigint REFERENCES users,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX triage_ticket_idx ON triage_suggestions (ticket_id, created_at);

ALTER TABLE comments ADD COLUMN draft_id bigint REFERENCES drafts;

-- The auto-send policy exists in the data model only. The check keeps it
-- off: in v1 no AI text reaches a customer without a human approving it.
CREATE TABLE auto_send_policies (
    org_id      bigint NOT NULL REFERENCES orgs ON DELETE CASCADE,
    ticket_type text NOT NULL CHECK (ticket_type IN ('question', 'incident', 'request')),
    enabled     boolean NOT NULL DEFAULT false CHECK (NOT enabled),
    PRIMARY KEY (org_id, ticket_type)
);

-- Customers never see drafts or triage suggestions.
ALTER TABLE drafts ENABLE ROW LEVEL SECURITY;
ALTER TABLE drafts FORCE ROW LEVEL SECURITY;
CREATE POLICY drafts_scope ON drafts USING (app_sees_org(org_id) AND app_is_staff());

ALTER TABLE triage_suggestions ENABLE ROW LEVEL SECURITY;
ALTER TABLE triage_suggestions FORCE ROW LEVEL SECURITY;
CREATE POLICY triage_scope ON triage_suggestions USING (app_sees_org(org_id) AND app_is_staff());

ALTER TABLE auto_send_policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE auto_send_policies FORCE ROW LEVEL SECURITY;
CREATE POLICY auto_send_scope ON auto_send_policies USING (app_sees_org(org_id) AND app_is_staff());

-- +goose Down
DROP TABLE auto_send_policies;
ALTER TABLE comments DROP COLUMN draft_id;
DROP TABLE triage_suggestions;
DROP TABLE drafts;
