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

-- Each org has its own ticket prefix and its own run of ticket numbers,
-- so a reference like ACME-42 says which org a ticket belongs to.

-- +goose Up

-- Migrations run without a principal, so lift the row filter for this one.
SELECT set_config('app.all_orgs', 'on', true);

ALTER TABLE orgs
    ADD COLUMN ticket_prefix text,
    -- The last number given out. Bumped in the same transaction as the
    -- insert, so numbers have no gaps and a rollback gives one back.
    ADD COLUMN last_ticket_number bigint NOT NULL DEFAULT 0;

-- Existing orgs get the letters of their first word, deduplicated with
-- a suffix: "Acme Test" becomes ACME, a second Acme becomes ACME2. Names
-- with fewer than two letters, such as IdP org IDs, share the ORG base,
-- so the suffix keeps them apart too.
WITH letters AS (
    SELECT id, left(upper(regexp_replace(split_part(trim(name), ' ', 1), '[^A-Za-z]', '', 'g')), 6) AS word
    FROM orgs
), base AS (
    SELECT id, CASE WHEN length(word) < 2 THEN 'ORG' ELSE word END AS prefix FROM letters
), ranked AS (
    SELECT id, prefix, row_number() OVER (PARTITION BY prefix ORDER BY id) AS n FROM base
)
UPDATE orgs SET ticket_prefix = CASE WHEN r.n = 1 THEN r.prefix ELSE r.prefix || r.n END
FROM ranked r
WHERE orgs.id = r.id;

ALTER TABLE orgs
    ALTER COLUMN ticket_prefix SET NOT NULL,
    ADD CONSTRAINT orgs_ticket_prefix_format CHECK (ticket_prefix ~ '^[A-Z][A-Z0-9]{1,9}$'),
    ADD CONSTRAINT orgs_ticket_prefix_key UNIQUE (ticket_prefix);

-- Renumber existing tickets within each org, oldest first.
ALTER TABLE tickets ALTER COLUMN number DROP DEFAULT;
DROP SEQUENCE tickets_number_seq;
ALTER TABLE tickets DROP CONSTRAINT tickets_number_key;
UPDATE tickets t SET number = r.n
FROM (SELECT id, row_number() OVER (PARTITION BY org_id ORDER BY id) AS n FROM tickets) r
WHERE t.id = r.id;
UPDATE orgs o SET last_ticket_number = coalesce((SELECT max(number) FROM tickets WHERE org_id = o.id), 0);
ALTER TABLE tickets ADD CONSTRAINT tickets_org_number_key UNIQUE (org_id, number);

-- +goose Down
SELECT set_config('app.all_orgs', 'on', true);

ALTER TABLE tickets DROP CONSTRAINT tickets_org_number_key;
CREATE SEQUENCE tickets_number_seq OWNED BY tickets.number;
UPDATE tickets SET number = nextval('tickets_number_seq');
ALTER TABLE tickets
    ALTER COLUMN number SET DEFAULT nextval('tickets_number_seq'),
    ADD CONSTRAINT tickets_number_key UNIQUE (number);
ALTER TABLE orgs DROP COLUMN last_ticket_number, DROP COLUMN ticket_prefix;
