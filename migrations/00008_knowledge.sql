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

-- Knowledge sources feed AI answers. They belong to the installation,
-- not to an org, and only staff and AI agents read them.
CREATE TABLE knowledge_sources (
    id              bigserial PRIMARY KEY,
    kind            text NOT NULL CHECK (kind IN ('sitemap', 'urls', 'archive')),
    location        text NOT NULL, -- sitemap URL, URL list, or .tar.gz URL of markdown
    created_at      timestamptz NOT NULL DEFAULT now(),
    last_fetched_at timestamptz,
    last_error      text
);

CREATE TABLE knowledge_documents (
    id         bigserial PRIMARY KEY,
    source_id  bigint NOT NULL REFERENCES knowledge_sources ON DELETE CASCADE,
    url        text NOT NULL,
    title      text NOT NULL,
    content    text NOT NULL,
    fetched_at timestamptz NOT NULL DEFAULT now(),
    search     tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', title), 'A') || setweight(to_tsvector('english', content), 'B')
    ) STORED,
    UNIQUE (source_id, url)
);
CREATE INDEX knowledge_documents_search_idx ON knowledge_documents USING gin (search);

-- The solutions library: de-identified problem and solution entries,
-- drafted from resolved tickets and approved by a human. It is the only
-- knowledge that crosses orgs.
CREATE TABLE solutions (
    id               bigserial PRIMARY KEY,
    problem          text NOT NULL,
    solution         text NOT NULL,
    status           text NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed', 'approved', 'rejected')),
    source_ticket_id bigint REFERENCES tickets ON DELETE SET NULL,
    proposed_by      bigint REFERENCES service_accounts,
    decided_by       bigint REFERENCES users,
    decided_at       timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    search           tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('english', problem), 'A') || setweight(to_tsvector('english', solution), 'B')
    ) STORED
);
CREATE INDEX solutions_search_idx ON solutions USING gin (search) WHERE status = 'approved';

-- Where each in-process event consumer (assistant, mail) has read up to.
CREATE TABLE consumers (
    name          text PRIMARY KEY,
    last_event_id bigint NOT NULL
);

ALTER TABLE knowledge_sources ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_sources FORCE ROW LEVEL SECURITY;
CREATE POLICY knowledge_sources_staff ON knowledge_sources USING (app_is_staff());

ALTER TABLE knowledge_documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_documents FORCE ROW LEVEL SECURITY;
CREATE POLICY knowledge_documents_staff ON knowledge_documents USING (app_is_staff());

ALTER TABLE solutions ENABLE ROW LEVEL SECURITY;
ALTER TABLE solutions FORCE ROW LEVEL SECURITY;
CREATE POLICY solutions_staff ON solutions USING (app_is_staff());

-- +goose Down
DROP TABLE consumers;
DROP TABLE solutions;
DROP TABLE knowledge_documents;
DROP TABLE knowledge_sources;
