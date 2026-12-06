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
