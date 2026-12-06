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
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Ticket types, priorities and statuses.
var (
	TicketTypes = []string{"question", "incident", "request"}
	Priorities  = []string{"P1", "P2", "P3", "P4"}
	Statuses    = []string{"new", "open", "waiting", "resolved", "closed"}
)

// Ticket is a support request from an org.
type Ticket struct {
	ID            int64
	Number        int64  // counts up from 1 within the org
	Ref           string // what people see, such as ACME-42
	OrgID         int64
	OrgName       string
	Title         string
	Description   string
	Type          string
	Priority      string
	Status        string
	RequesterID   int64
	RequesterName string
	AssigneeID    *int64
	AssigneeName  string
	Source        string
	FollowUpOf    string // ref of the closed ticket this follows, or ""
	CreatedAt     time.Time
	UpdatedAt     time.Time
	ResolvedAt    *time.Time
	ClosedAt      *time.Time
}

// NewTicket is the input for CreateTicket.
type NewTicket struct {
	OrgID       int64
	Title       string
	Description string
	Type        string
	Priority    string
	RequesterID int64
	Source      string
	FollowUpOf  *int64 // ticket ID
}

// TicketFilter narrows ListTickets. Zero values mean no filter.
type TicketFilter struct {
	OrgID      int64
	Statuses   []string
	Type       string
	Priority   string
	AssigneeID int64
	Unassigned bool
	Query      string // full-text search
	Queue      bool   // order as an agent's queue
	Limit      int
}

const ticketSelect = `
	SELECT t.id, t.number, o.ticket_prefix || '-' || t.number, t.org_id, o.name, t.title, t.description, t.type, t.priority, t.status,
		t.requester_id, coalesce(nullif(r.name, ''), r.email), t.assignee_id,
		coalesce(nullif(a.name, ''), a.email, ''), t.source, coalesce(o.ticket_prefix || '-' || f.number, ''),
		t.created_at, t.updated_at, t.resolved_at, t.closed_at
	FROM tickets t
	JOIN orgs o ON o.id = t.org_id
	JOIN users r ON r.id = t.requester_id
	LEFT JOIN users a ON a.id = t.assignee_id
	LEFT JOIN tickets f ON f.id = t.follow_up_of`

func scanTicket(row pgx.Row) (Ticket, error) {
	var t Ticket
	err := row.Scan(&t.ID, &t.Number, &t.Ref, &t.OrgID, &t.OrgName, &t.Title, &t.Description, &t.Type,
		&t.Priority, &t.Status, &t.RequesterID, &t.RequesterName, &t.AssigneeID, &t.AssigneeName,
		&t.Source, &t.FollowUpOf, &t.CreatedAt, &t.UpdatedAt, &t.ResolvedAt, &t.ClosedAt)
	return t, notFound(err)
}

func scanTickets(rows pgx.Rows) ([]Ticket, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Ticket, error) { return scanTicket(r) })
}

// ticketScope limits tickets to the caller's orgs and, for AI agents,
// to the ticket types they are scoped to.
func (t *Tx) ticketScope(q *query) string {
	cond := t.orgFilter(q, "t.org_id")
	if len(t.p.TicketTypes) > 0 {
		cond += " AND t.type = ANY(" + q.arg(t.p.TicketTypes) + ")"
	}
	return cond
}

// CreateTicket adds a ticket in one of the caller's orgs and gives it the
// org's next number. Bumping the org's counter locks its row until the
// transaction ends, so two tickets never share a number, and a rollback
// hands the number back.
func (t *Tx) CreateTicket(ctx context.Context, n NewTicket) (Ticket, error) {
	if !t.p.SeesOrg(n.OrgID) {
		return Ticket{}, ErrNotFound
	}
	var id int64
	err := t.tx.QueryRow(ctx, `
		WITH next AS (
			UPDATE orgs SET last_ticket_number = last_ticket_number + 1
			WHERE id = $1 RETURNING last_ticket_number
		)
		INSERT INTO tickets (org_id, number, title, description, type, priority, requester_id, source, follow_up_of)
		SELECT $1, last_ticket_number, $2, $3, $4, $5, $6, $7, $8 FROM next
		RETURNING id`,
		n.OrgID, n.Title, n.Description, n.Type, n.Priority, n.RequesterID, n.Source, n.FollowUpOf).Scan(&id)
	if err != nil {
		return Ticket{}, notFound(err)
	}
	return t.GetTicket(ctx, id)
}

// GetTicket returns a ticket by ID.
func (t *Tx) GetTicket(ctx context.Context, id int64) (Ticket, error) {
	q := &query{}
	cond := t.ticketScope(q)
	return scanTicket(t.tx.QueryRow(ctx, ticketSelect+` WHERE t.id = `+q.arg(id)+` AND `+cond, q.args...))
}

// GetTicketByRef returns a ticket by its reference, such as ACME-42.
// Case does not matter.
func (t *Tx) GetTicketByRef(ctx context.Context, ref string) (Ticket, error) {
	prefix, number, ok := ParseRef(ref)
	if !ok {
		return Ticket{}, ErrNotFound
	}
	q := &query{}
	cond := t.ticketScope(q)
	return scanTicket(t.tx.QueryRow(ctx, ticketSelect+` WHERE o.ticket_prefix = `+q.arg(prefix)+
		` AND t.number = `+q.arg(number)+` AND `+cond, q.args...))
}

// ParseRef splits a reference such as "acme-42" into ACME and 42.
func ParseRef(ref string) (prefix string, number int64, ok bool) {
	prefix, num, found := strings.Cut(strings.ToUpper(strings.TrimSpace(ref)), "-")
	n, err := strconv.ParseInt(num, 10, 64)
	if !found || prefix == "" || err != nil || n <= 0 {
		return "", 0, false
	}
	return prefix, n, true
}

// ListTickets returns the caller's tickets that match f.
func (t *Tx) ListTickets(ctx context.Context, f TicketFilter) ([]Ticket, error) {
	q := &query{}
	where := []string{t.ticketScope(q)}
	if f.OrgID != 0 {
		where = append(where, "t.org_id = "+q.arg(f.OrgID))
	}
	if len(f.Statuses) > 0 {
		where = append(where, "t.status = ANY("+q.arg(f.Statuses)+")")
	}
	if f.Type != "" {
		where = append(where, "t.type = "+q.arg(f.Type))
	}
	if f.Priority != "" {
		where = append(where, "t.priority = "+q.arg(f.Priority))
	}
	if f.AssigneeID != 0 {
		where = append(where, "t.assignee_id = "+q.arg(f.AssigneeID))
	}
	if f.Unassigned {
		where = append(where, "t.assignee_id IS NULL")
	}
	if f.Query != "" {
		// A search for a reference such as ACME-42 also finds that ticket.
		match := "t.search @@ websearch_to_tsquery('english', " + q.arg(f.Query) + ")"
		if prefix, number, ok := ParseRef(f.Query); ok {
			match = "(" + match + " OR (o.ticket_prefix = " + q.arg(prefix) + " AND t.number = " + q.arg(number) + "))"
		}
		where = append(where, match)
	}
	// The queue shows unassigned tickets first, then by priority, then oldest first.
	order := "t.updated_at DESC"
	if f.Queue {
		order = "t.assignee_id IS NOT NULL, t.priority, t.created_at"
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, _ := t.tx.Query(ctx, ticketSelect+` WHERE `+strings.Join(where, " AND ")+
		` ORDER BY `+order+` LIMIT `+q.arg(limit), q.args...)
	return scanTickets(rows)
}

// SetTicketStatus changes a ticket's status and stamps resolved or closed times.
func (t *Tx) SetTicketStatus(ctx context.Context, id int64, status string) error {
	q := &query{}
	s := q.arg(status)
	cond := t.orgFilter(q, "org_id")
	tag, err := t.tx.Exec(ctx, `
		UPDATE tickets SET status = `+s+`, updated_at = now(),
			resolved_at = CASE
				WHEN `+s+` = 'resolved' AND status <> 'resolved' THEN now()
				WHEN `+s+` IN ('new', 'open', 'waiting') THEN NULL
				ELSE resolved_at END,
			closed_at = CASE WHEN `+s+` = 'closed' THEN now() END
		WHERE id = `+q.arg(id)+` AND `+cond, q.args...)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// TicketChanges are the fields an agent may change. Nil means unchanged.
type TicketChanges struct {
	Type       *string
	Priority   *string
	AssigneeID *int64 // 0 clears the assignee
}

// UpdateTicket applies agent changes to a ticket.
func (t *Tx) UpdateTicket(ctx context.Context, id int64, c TicketChanges) error {
	q := &query{}
	set := []string{"updated_at = now()"}
	if c.Type != nil {
		set = append(set, "type = "+q.arg(*c.Type))
	}
	if c.Priority != nil {
		set = append(set, "priority = "+q.arg(*c.Priority))
	}
	if c.AssigneeID != nil {
		set = append(set, "assignee_id = nullif("+q.arg(*c.AssigneeID)+"::bigint, 0)")
	}
	cond := t.orgFilter(q, "org_id")
	tag, err := t.tx.Exec(ctx, `UPDATE tickets SET `+strings.Join(set, ", ")+
		` WHERE id = `+q.arg(id)+` AND `+cond, q.args...)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// CloseResolvedBefore closes tickets resolved before cutoff and returns
// them. Only the portal itself may call it.
func (t *Tx) CloseResolvedBefore(ctx context.Context, cutoff time.Time) ([]Ticket, error) {
	if !t.p.System {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, `
		UPDATE tickets SET status = 'closed', closed_at = now(), updated_at = now()
		WHERE status = 'resolved' AND resolved_at < $1 RETURNING id`, cutoff)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	out := make([]Ticket, 0, len(ids))
	for _, id := range ids {
		tk, err := t.GetTicket(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, tk)
	}
	return out, nil
}

// Comment is a public reply or an internal note on a ticket.
type Comment struct {
	ID          int64
	TicketID    int64
	OrgID       int64
	Kind        string // "public" or "internal"
	Body        string
	UserID      *int64
	AgentID     *int64
	AuthorName  string
	AuthorStaff bool // written by support staff or an AI agent
	ReviewedBy  string
	CreatedAt   time.Time
}

// NewComment is the input for AddComment.
type NewComment struct {
	TicketID int64
	OrgID    int64
	Kind     string
	Body     string
	DraftID  *int64 // set when an approved AI draft is published
}

// AddComment adds a comment written by the caller.
func (t *Tx) AddComment(ctx context.Context, n NewComment) (Comment, error) {
	if !t.p.SeesOrg(n.OrgID) {
		return Comment{}, ErrNotFound
	}
	var userID, agentID, reviewedBy *int64
	if t.p.UserID != 0 {
		userID = &t.p.UserID
	}
	if t.p.ServiceAccountID != 0 {
		agentID = &t.p.ServiceAccountID
	}
	if n.DraftID != nil {
		// The human who approves an AI draft posts it and is its reviewer.
		// The AI agent that wrote it is recorded too.
		reviewedBy = userID
		err := t.tx.QueryRow(ctx, `SELECT proposed_by FROM drafts WHERE id = $1`, *n.DraftID).Scan(&agentID)
		if err != nil {
			return Comment{}, notFound(err)
		}
	}
	var id int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO comments (ticket_id, org_id, kind, body, user_id, agent_id, reviewed_by, draft_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
		n.TicketID, n.OrgID, n.Kind, n.Body, userID, agentID, reviewedBy, n.DraftID).Scan(&id)
	if err != nil {
		return Comment{}, err
	}
	_, err = t.tx.Exec(ctx, `UPDATE tickets SET updated_at = now() WHERE id = $1`, n.TicketID)
	if err != nil {
		return Comment{}, err
	}
	comments, err := t.listComments(ctx, "c.id = $1", id)
	if err != nil || len(comments) == 0 {
		return Comment{}, notFoundIfNil(err)
	}
	return comments[0], nil
}

// ListComments returns a ticket's comments, oldest first. Customers get
// public comments only.
func (t *Tx) ListComments(ctx context.Context, ticketID int64) ([]Comment, error) {
	return t.listComments(ctx, "c.ticket_id = $1", ticketID)
}

func (t *Tx) listComments(ctx context.Context, cond string, arg int64) ([]Comment, error) {
	q := &query{args: []any{arg}}
	where := cond + " AND " + t.orgFilter(q, "c.org_id")
	if !t.p.IsStaff() {
		where += " AND c.kind = 'public'"
	}
	rows, _ := t.tx.Query(ctx, `
		SELECT c.id, c.ticket_id, c.org_id, c.kind, c.body, c.user_id, c.agent_id,
			coalesce(nullif(u.name, ''), u.email, sa.name, 'AI agent'),
			c.agent_id IS NOT NULL OR coalesce(u.role IN ('agent', 'admin'), false),
			coalesce(nullif(rv.name, ''), rv.email, ''), c.created_at
		FROM comments c
		LEFT JOIN users u ON u.id = c.user_id
		LEFT JOIN service_accounts sa ON sa.id = c.agent_id
		LEFT JOIN users rv ON rv.id = c.reviewed_by
		WHERE `+where+` ORDER BY c.created_at, c.id`, q.args...)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Comment, error) {
		var c Comment
		err := r.Scan(&c.ID, &c.TicketID, &c.OrgID, &c.Kind, &c.Body, &c.UserID, &c.AgentID,
			&c.AuthorName, &c.AuthorStaff, &c.ReviewedBy, &c.CreatedAt)
		return c, err
	})
}

func notFoundIfNil(err error) error {
	if err == nil {
		return ErrNotFound
	}
	return err
}
