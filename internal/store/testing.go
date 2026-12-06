// Copyright (c) 2026, Glenr Technologies (Pvt) Ltd. (https://glenr.io).
//
// Glenr Technologies (Pvt) Ltd. licenses this file to you under the Apache License,
// Version 2.0 (the "License"); you may not use this file except
// in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied. See the License for the
// specific language governing permissions and limitations
// under the License.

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
