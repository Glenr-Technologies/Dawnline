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

// Event is one entry in the outbox. Data holds IDs and metadata only.
type Event struct {
	ID        int64
	Type      string
	OrgID     *int64
	Data      map[string]any
	CreatedAt time.Time
}

// AddEvent writes an event to the outbox. Call it in the same transaction
// as the change it describes.
func (t *Tx) AddEvent(ctx context.Context, typ string, orgID *int64, data map[string]any) error {
	_, err := t.tx.Exec(ctx, `INSERT INTO events (type, org_id, data) VALUES ($1, $2, $3)`, typ, orgID, data)
	return err
}

func scanEvents(rows pgx.Rows) ([]Event, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Event, error) {
		var e Event
		err := r.Scan(&e.ID, &e.Type, &e.OrgID, &e.Data, &e.CreatedAt)
		return e, err
	})
}

// EventsAfter returns events after the cursor that the caller may see:
// installation-wide events and events of its orgs and ticket types.
// Staff only; customers never read events.
func (t *Tx) EventsAfter(ctx context.Context, after int64, limit int) ([]Event, error) {
	if !t.p.IsStaff() {
		return nil, ErrNotFound
	}
	q := &query{}
	where := "e.id > " + q.arg(after) + " AND (e.org_id IS NULL OR " + t.orgFilter(q, "e.org_id") + ")"
	if len(t.p.TicketTypes) > 0 {
		where += " AND (e.data->>'ticket_type' IS NULL OR e.data->>'ticket_type' = ANY(" + q.arg(t.p.TicketTypes) + "))"
	}
	rows, _ := t.tx.Query(ctx, `SELECT e.id, e.type, e.org_id, e.data, e.created_at FROM events e
		WHERE `+where+` ORDER BY e.id LIMIT `+q.arg(limit), q.args...)
	return scanEvents(rows)
}

// Webhook is an admin's subscription to events.
type Webhook struct {
	ID          int64
	URL         string
	Secret      string
	EventTypes  []string
	TicketTypes []string
	Priorities  []string
	OrgIDs      []int64
	CreatedAt   time.Time
}

// Matches reports whether the webhook wants event e.
func (w Webhook) Matches(e Event) bool {
	str := func(k string) string { s, _ := e.Data[k].(string); return s }
	return matchAny(w.EventTypes, e.Type) &&
		matchAny(w.TicketTypes, str("ticket_type")) &&
		matchAny(w.Priorities, str("priority")) &&
		(len(w.OrgIDs) == 0 || (e.OrgID != nil && containsID(w.OrgIDs, *e.OrgID)))
}

// matchAny is true when the filter is empty or holds v.
func matchAny(filter []string, v string) bool {
	if len(filter) == 0 {
		return true
	}
	for _, f := range filter {
		if f == v {
			return true
		}
	}
	return false
}

func containsID(ids []int64, id int64) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

const webhookSelect = `SELECT id, url, secret, event_types, ticket_types, priorities, org_ids, created_at FROM webhooks`

func scanWebhooks(rows pgx.Rows) ([]Webhook, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Webhook, error) {
		var w Webhook
		err := r.Scan(&w.ID, &w.URL, &w.Secret, &w.EventTypes, &w.TicketTypes, &w.Priorities, &w.OrgIDs, &w.CreatedAt)
		return w, err
	})
}

func (t *Tx) adminOrSystem() bool { return t.p.IsAdmin() || t.p.System }

// CreateWebhook adds a subscription. Admins only.
func (t *Tx) CreateWebhook(ctx context.Context, w Webhook) (Webhook, error) {
	if !t.p.IsAdmin() {
		return Webhook{}, ErrNotFound
	}
	for _, s := range []*[]string{&w.EventTypes, &w.TicketTypes, &w.Priorities} {
		if *s == nil {
			*s = []string{}
		}
	}
	if w.OrgIDs == nil {
		w.OrgIDs = []int64{}
	}
	err := t.tx.QueryRow(ctx, `
		INSERT INTO webhooks (url, secret, event_types, ticket_types, priorities, org_ids)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, created_at`,
		w.URL, w.Secret, w.EventTypes, w.TicketTypes, w.Priorities, w.OrgIDs).Scan(&w.ID, &w.CreatedAt)
	return w, err
}

// ListWebhooks returns every subscription. Admins and the portal only.
func (t *Tx) ListWebhooks(ctx context.Context) ([]Webhook, error) {
	if !t.adminOrSystem() {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, webhookSelect+` ORDER BY id`)
	return scanWebhooks(rows)
}

// DeleteWebhook removes a subscription and its delivery log. Admins only.
func (t *Tx) DeleteWebhook(ctx context.Context, id int64) error {
	if !t.p.IsAdmin() {
		return ErrNotFound
	}
	tag, err := t.tx.Exec(ctx, `DELETE FROM webhooks WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// FanOut creates deliveries for events not yet fanned out and returns how
// many events it handled. Only the portal itself may call it.
func (t *Tx) FanOut(ctx context.Context, limit int) (int, error) {
	if !t.p.System {
		return 0, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, `SELECT id, type, org_id, data, created_at FROM events
		WHERE NOT fanned_out ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	events, err := scanEvents(rows)
	if err != nil || len(events) == 0 {
		return 0, err
	}
	hooks, err := t.ListWebhooks(ctx)
	if err != nil {
		return 0, err
	}
	ids := make([]int64, len(events))
	for i, e := range events {
		ids[i] = e.ID
		for _, w := range hooks {
			if !w.Matches(e) {
				continue
			}
			if _, err := t.tx.Exec(ctx, `INSERT INTO deliveries (webhook_id, event_id) VALUES ($1, $2)
				ON CONFLICT DO NOTHING`, w.ID, e.ID); err != nil {
				return 0, err
			}
		}
	}
	_, err = t.tx.Exec(ctx, `UPDATE events SET fanned_out = true WHERE id = ANY($1)`, ids)
	return len(events), err
}

// Delivery is one attempt series to send an event to a webhook.
type Delivery struct {
	ID          int64
	WebhookID   int64
	WebhookURL  string
	Secret      string
	Event       Event
	Status      string
	Attempts    int
	NextAttempt time.Time
	LastStatus  *int
	LastError   *string
	CreatedAt   time.Time
	DeliveredAt *time.Time
}

const deliverySelect = `
	SELECT d.id, d.webhook_id, w.url, w.secret, e.id, e.type, e.org_id, e.data, e.created_at,
		d.status, d.attempts, d.next_attempt_at, d.last_status, d.last_error, d.created_at, d.delivered_at
	FROM deliveries d JOIN webhooks w ON w.id = d.webhook_id JOIN events e ON e.id = d.event_id`

func scanDelivery(row pgx.Row) (Delivery, error) {
	var d Delivery
	e := &d.Event
	err := row.Scan(&d.ID, &d.WebhookID, &d.WebhookURL, &d.Secret, &e.ID, &e.Type, &e.OrgID, &e.Data, &e.CreatedAt,
		&d.Status, &d.Attempts, &d.NextAttempt, &d.LastStatus, &d.LastError, &d.CreatedAt, &d.DeliveredAt)
	return d, notFound(err)
}

// NextDueDelivery locks and returns one delivery that is due, or
// ErrNotFound when none is. Only the portal itself may call it.
func (t *Tx) NextDueDelivery(ctx context.Context) (Delivery, error) {
	if !t.p.System {
		return Delivery{}, ErrNotFound
	}
	return scanDelivery(t.tx.QueryRow(ctx, deliverySelect+`
		WHERE d.status = 'pending' AND d.next_attempt_at <= now()
		ORDER BY d.next_attempt_at LIMIT 1 FOR UPDATE OF d SKIP LOCKED`))
}

// RecordAttempt stores the result of one delivery attempt.
// status is the new delivery status; next is when to try again.
func (t *Tx) RecordAttempt(ctx context.Context, id int64, status string, httpStatus int, errText string, next time.Time) error {
	if !t.p.System {
		return ErrNotFound
	}
	_, err := t.tx.Exec(ctx, `
		UPDATE deliveries SET status = $2, attempts = attempts + 1, last_status = nullif($3, 0),
			last_error = nullif($4, ''), next_attempt_at = $5,
			delivered_at = CASE WHEN $2 = 'delivered' THEN now() END
		WHERE id = $1`, id, status, httpStatus, errText, next)
	return err
}

// ListDeliveries returns the newest deliveries, optionally only one status.
// Admins only.
func (t *Tx) ListDeliveries(ctx context.Context, status string, limit int) ([]Delivery, error) {
	if !t.p.IsAdmin() {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, deliverySelect+` WHERE $1 = '' OR d.status = $1 ORDER BY d.id DESC LIMIT $2`, status, limit)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Delivery, error) { return scanDelivery(r) })
}

// RetryDelivery puts a dead delivery back in the queue, with a fresh
// 24-hour retry window. Admins only.
func (t *Tx) RetryDelivery(ctx context.Context, id int64) error {
	if !t.p.IsAdmin() {
		return ErrNotFound
	}
	tag, err := t.tx.Exec(ctx, `UPDATE deliveries SET status = 'pending', attempts = 0,
		next_attempt_at = now(), created_at = now() WHERE id = $1 AND status = 'dead'`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
