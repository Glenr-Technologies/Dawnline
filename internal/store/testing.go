// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"slices"
)

// rlsTables are the tables guarded by row-level security.
var rlsTables = []string{"orgs", "memberships", "tickets", "comments", "announcements", "events", "drafts", "triage_suggestions", "solutions", "knowledge_documents"}

// CountVisible counts the rows of table that row-level security lets the
// caller see. It adds no filter of its own, which is the point: tests use
// it to check the RLS backstop on its own.
func (t *Tx) CountVisible(ctx context.Context, table string) (int, error) {
	if !slices.Contains(rlsTables, table) {
		return 0, fmt.Errorf("store: %s is not an RLS table", table)
	}
	var n int
	err := t.tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n)
	return n, err
}

// EnableAutoSendForTest tries to turn auto-send on. The schema forbids
// it in v1, and a test checks that it stays that way.
func (t *Tx) EnableAutoSendForTest(ctx context.Context, orgID int64) error {
	_, err := t.tx.Exec(ctx, `INSERT INTO auto_send_policies (org_id, ticket_type, enabled) VALUES ($1, 'question', true)`, orgID)
	return err
}
