-- Copyright 2026 The Dawnline Authors
-- SPDX-License-Identifier: Apache-2.0

-- +goose Up

-- app_sees_org is the row-level security check for org-scoped tables.
-- The store sets app.all_orgs and app.org_ids at the start of every
-- transaction. With neither set, no org-scoped row is visible.
CREATE FUNCTION app_sees_org(org bigint) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT coalesce(current_setting('app.all_orgs', true), '') = 'on'
        OR org = ANY (coalesce(nullif(current_setting('app.org_ids', true), ''), '{}')::bigint[])
$$;

-- app_is_staff is true for human agents, AI agents and background jobs.
-- Only staff may see internal notes and drafts.
CREATE FUNCTION app_is_staff() RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT coalesce(current_setting('app.staff', true), '') = 'on'
$$;

-- +goose Down
DROP FUNCTION app_is_staff();
DROP FUNCTION app_sees_org(bigint);
