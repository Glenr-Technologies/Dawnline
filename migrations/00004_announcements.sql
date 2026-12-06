-- Copyright 2026 The Dawnline Authors
-- SPDX-License-Identifier: Apache-2.0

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
