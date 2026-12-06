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

CREATE TABLE announcements (
    id           bigserial PRIMARY KEY,
    title        text NOT NULL,
    body         text NOT NULL,
    kind         text NOT NULL CHECK (kind IN ('info', 'maintenance', 'incident')),
    all_orgs     boolean NOT NULL,
    banner_until timestamptz, -- show a banner until then
    email        boolean NOT NULL DEFAULT false, -- also send by email
    author_id    bigint REFERENCES users ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX announcements_created_idx ON announcements (created_at DESC);

-- The orgs an announcement is for, when it is not for all of them.
CREATE TABLE announcement_orgs (
    announcement_id bigint NOT NULL REFERENCES announcements ON DELETE CASCADE,
    org_id          bigint NOT NULL REFERENCES orgs ON DELETE CASCADE,
    PRIMARY KEY (announcement_id, org_id)
);

ALTER TABLE announcement_orgs ENABLE ROW LEVEL SECURITY;
ALTER TABLE announcement_orgs FORCE ROW LEVEL SECURITY;
CREATE POLICY announcement_orgs_scope ON announcement_orgs USING (app_sees_org(org_id));

ALTER TABLE announcements ENABLE ROW LEVEL SECURITY;
ALTER TABLE announcements FORCE ROW LEVEL SECURITY;
-- Visible when it is for everyone, or for one of the caller's orgs.
-- The subquery is itself limited by the policy above. Inserts are allowed
-- because only staff reach the store function that writes them.
CREATE POLICY announcements_read ON announcements FOR SELECT USING (
    all_orgs OR app_is_staff()
    OR EXISTS (SELECT 1 FROM announcement_orgs ao WHERE ao.announcement_id = announcements.id)
);
CREATE POLICY announcements_write ON announcements FOR INSERT WITH CHECK (app_is_staff());

-- +goose Down
DROP TABLE announcement_orgs;
DROP TABLE announcements;
