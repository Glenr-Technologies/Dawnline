// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	ID        int64
	CreatedAt time.Time
	Actor     string
	Action    string
	OrgID     *int64
	TicketID  *int64
	Detail    map[string]any
}

// Audit records a state change made by the caller. Call it in the same
// transaction as the change, so the two commit together.
func (t *Tx) Audit(ctx context.Context, action string, orgID, ticketID *int64, detail map[string]any) error {
	if detail == nil {
		detail = map[string]any{}
	}
	if t.p.Via != "" {
		detail["via"] = t.p.Via
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO audit_log (actor, user_id, agent_id, action, org_id, ticket_id, detail)
		VALUES ($1, nullif($2, 0), nullif($3, 0), $4, $5, $6, $7)`,
		t.p.Name, t.p.UserID, t.p.ServiceAccountID, action, orgID, ticketID, detail)
	return err
}

// ListAudit returns the newest audit entries, before the given ID if set.
// Admins only.
func (t *Tx) ListAudit(ctx context.Context, before int64, limit int) ([]AuditEntry, error) {
	if !t.p.IsAdmin() {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, `
		SELECT id, created_at, actor, action, org_id, ticket_id, detail FROM audit_log
		WHERE $1 = 0 OR id < $1 ORDER BY id DESC LIMIT $2`, before, limit)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AuditEntry, error) {
		var e AuditEntry
		err := r.Scan(&e.ID, &e.CreatedAt, &e.Actor, &e.Action, &e.OrgID, &e.TicketID, &e.Detail)
		return e, err
	})
}
