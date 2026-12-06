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
	"time"

	"github.com/jackc/pgx/v5"
)

// Draft is an AI agent's proposed reply. It is never shown to customers.
type Draft struct {
	ID            int64
	TicketID      int64
	TicketRef     string
	TicketTitle   string
	OrgID         int64
	OrgName       string
	Body          string
	Status        string
	ProposedBy    int64
	AgentName     string
	DecidedByName string
	DecidedAt     *time.Time
	Reason        string
	PublishedBody string
	CommentID     *int64
	CreatedAt     time.Time
}

// Edited reports whether the human changed the text before sending it.
func (d Draft) Edited() bool { return d.Status == "approved" && d.PublishedBody != d.Body }

const draftSelect = `
	SELECT d.id, d.ticket_id, o.ticket_prefix || '-' || t.number, t.title, d.org_id, o.name, d.body, d.status, d.proposed_by, sa.name,
		coalesce(nullif(u.name, ''), u.email, ''), d.decided_at, coalesce(d.reason, ''),
		coalesce(d.published_body, ''), d.comment_id, d.created_at
	FROM drafts d
	JOIN tickets t ON t.id = d.ticket_id
	JOIN orgs o ON o.id = d.org_id
	JOIN service_accounts sa ON sa.id = d.proposed_by
	LEFT JOIN users u ON u.id = d.decided_by`

func scanDraft(row pgx.Row) (Draft, error) {
	var d Draft
	err := row.Scan(&d.ID, &d.TicketID, &d.TicketRef, &d.TicketTitle, &d.OrgID, &d.OrgName, &d.Body,
		&d.Status, &d.ProposedBy, &d.AgentName, &d.DecidedByName, &d.DecidedAt, &d.Reason,
		&d.PublishedBody, &d.CommentID, &d.CreatedAt)
	return d, notFound(err)
}

func scanDrafts(rows pgx.Rows) ([]Draft, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Draft, error) { return scanDraft(r) })
}

// draftScope limits drafts to staff in the caller's orgs and ticket types.
func (t *Tx) draftScope(q *query) string {
	if !t.p.IsStaff() {
		return "false"
	}
	return t.ticketScope(q)
}

// ProposeDraft stores a reply proposal from the calling AI agent and
// supersedes any earlier proposal on the same ticket.
func (t *Tx) ProposeDraft(ctx context.Context, ticket Ticket, body string) (Draft, error) {
	if !t.p.IsAIAgent() || !t.p.SeesOrg(ticket.OrgID) {
		return Draft{}, ErrNotFound
	}
	if _, err := t.tx.Exec(ctx, `UPDATE drafts SET status = 'superseded'
		WHERE ticket_id = $1 AND status = 'proposed'`, ticket.ID); err != nil {
		return Draft{}, err
	}
	var id int64
	err := t.tx.QueryRow(ctx, `INSERT INTO drafts (ticket_id, org_id, body, proposed_by)
		VALUES ($1, $2, $3, $4) RETURNING id`, ticket.ID, ticket.OrgID, body, t.p.ServiceAccountID).Scan(&id)
	if err != nil {
		return Draft{}, err
	}
	return t.GetDraft(ctx, id)
}

// GetDraft returns a draft the caller may see.
func (t *Tx) GetDraft(ctx context.Context, id int64) (Draft, error) {
	q := &query{}
	cond := t.draftScope(q)
	return scanDraft(t.tx.QueryRow(ctx, draftSelect+` WHERE d.id = `+q.arg(id)+` AND `+cond, q.args...))
}

// TicketDrafts returns all drafts on a ticket, oldest first.
func (t *Tx) TicketDrafts(ctx context.Context, ticketID int64) ([]Draft, error) {
	q := &query{}
	cond := t.draftScope(q)
	rows, _ := t.tx.Query(ctx, draftSelect+` WHERE d.ticket_id = `+q.arg(ticketID)+` AND `+cond+
		` ORDER BY d.created_at, d.id`, q.args...)
	return scanDrafts(rows)
}

// PendingDrafts returns drafts waiting for review, oldest first.
func (t *Tx) PendingDrafts(ctx context.Context) ([]Draft, error) {
	q := &query{}
	cond := t.draftScope(q)
	rows, _ := t.tx.Query(ctx, draftSelect+` WHERE d.status = 'proposed' AND `+cond+
		` ORDER BY d.created_at LIMIT 200`, q.args...)
	return scanDrafts(rows)
}

// DecideDraft records a human's decision on a proposed draft. Only human
// agents may decide. It fails if the draft is no longer proposed.
func (t *Tx) DecideDraft(ctx context.Context, id int64, status, reason, publishedBody string, commentID *int64) error {
	if !t.p.IsHumanAgent() {
		return ErrNotFound
	}
	q := &query{}
	cond := t.orgFilter(q, "org_id")
	tag, err := t.tx.Exec(ctx, `UPDATE drafts SET status = `+q.arg(status)+`, decided_by = `+q.arg(t.p.UserID)+`,
		decided_at = now(), reason = nullif(`+q.arg(reason)+`, ''), published_body = nullif(`+q.arg(publishedBody)+`, ''),
		comment_id = `+q.arg(commentID)+`
		WHERE id = `+q.arg(id)+` AND status = 'proposed' AND `+cond, q.args...)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Triage is an AI agent's suggested priority, type and summary.
type Triage struct {
	ID        int64
	TicketID  int64
	OrgID     int64
	Priority  string
	Type      string
	Summary   string
	Status    string
	AgentName string
	CreatedAt time.Time
}

// NewTriage is the input for SuggestTriage.
type NewTriage struct {
	Priority string // empty for no suggestion
	Type     string // empty for no suggestion
	Summary  string
}

const triageSelect = `
	SELECT tr.id, tr.ticket_id, tr.org_id, coalesce(tr.priority, ''), coalesce(tr.type, ''), tr.summary,
		tr.status, sa.name, tr.created_at
	FROM triage_suggestions tr
	JOIN tickets t ON t.id = tr.ticket_id
	JOIN service_accounts sa ON sa.id = tr.proposed_by`

func scanTriage(row pgx.Row) (Triage, error) {
	var s Triage
	err := row.Scan(&s.ID, &s.TicketID, &s.OrgID, &s.Priority, &s.Type, &s.Summary, &s.Status, &s.AgentName, &s.CreatedAt)
	return s, notFound(err)
}

// SuggestTriage stores a suggestion from the calling AI agent and
// supersedes earlier pending ones on the ticket.
func (t *Tx) SuggestTriage(ctx context.Context, ticket Ticket, n NewTriage) (Triage, error) {
	if !t.p.IsAIAgent() || !t.p.SeesOrg(ticket.OrgID) {
		return Triage{}, ErrNotFound
	}
	if _, err := t.tx.Exec(ctx, `UPDATE triage_suggestions SET status = 'superseded'
		WHERE ticket_id = $1 AND status = 'pending'`, ticket.ID); err != nil {
		return Triage{}, err
	}
	var id int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO triage_suggestions (ticket_id, org_id, priority, type, summary, proposed_by)
		VALUES ($1, $2, nullif($3, ''), nullif($4, ''), $5, $6) RETURNING id`,
		ticket.ID, ticket.OrgID, n.Priority, n.Type, n.Summary, t.p.ServiceAccountID).Scan(&id)
	if err != nil {
		return Triage{}, err
	}
	return t.GetTriage(ctx, id)
}

// GetTriage returns a suggestion the caller may see.
func (t *Tx) GetTriage(ctx context.Context, id int64) (Triage, error) {
	q := &query{}
	cond := t.draftScope(q)
	return scanTriage(t.tx.QueryRow(ctx, triageSelect+` WHERE tr.id = `+q.arg(id)+` AND `+cond, q.args...))
}

// PendingTriage returns the pending suggestion on a ticket, if any.
func (t *Tx) PendingTriage(ctx context.Context, ticketID int64) ([]Triage, error) {
	q := &query{}
	cond := t.draftScope(q)
	rows, _ := t.tx.Query(ctx, triageSelect+` WHERE tr.ticket_id = `+q.arg(ticketID)+
		` AND tr.status = 'pending' AND `+cond+` ORDER BY tr.id`, q.args...)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Triage, error) { return scanTriage(r) })
}

// DecideTriage marks a pending suggestion applied or dismissed. Human agents only.
func (t *Tx) DecideTriage(ctx context.Context, id int64, status string) error {
	if !t.p.IsHumanAgent() {
		return ErrNotFound
	}
	tag, err := t.tx.Exec(ctx, `UPDATE triage_suggestions SET status = $2, decided_by = $3
		WHERE id = $1 AND status = 'pending'`, id, status, t.p.UserID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
