-- Copyright 2026 The Dawnline Authors
-- SPDX-License-Identifier: Apache-2.0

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
-- a suffix: "Acme Test" becomes ACME, a second Acme becomes ACME2.
WITH base AS (
    SELECT id, coalesce(nullif(left(upper(regexp_replace(split_part(trim(name), ' ', 1), '[^A-Za-z]', '', 'g')), 6), ''), 'ORG') AS prefix
    FROM orgs
), ranked AS (
    SELECT id, prefix, row_number() OVER (PARTITION BY prefix ORDER BY id) AS n FROM base
)
UPDATE orgs SET ticket_prefix = CASE
    WHEN length(r.prefix) < 2 THEN 'ORG' || r.id
    WHEN r.n = 1 THEN r.prefix
    ELSE r.prefix || r.n END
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
