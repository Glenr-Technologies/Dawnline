// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"fmt"
	"slices"
)

// rlsTables are the tables guarded by row-level security.
var rlsTables = []string{"orgs", "memberships", "tickets", "comments", "announcements", "events"}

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
