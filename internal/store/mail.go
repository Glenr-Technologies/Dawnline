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

	"github.com/jackc/pgx/v5"
)

// Recipient is someone the portal emails.
type Recipient struct {
	Email string
	Name  string
}

// GetComment returns one comment. Only the portal itself may call it.
func (t *Tx) GetComment(ctx context.Context, id int64) (Comment, error) {
	if !t.p.System {
		return Comment{}, ErrNotFound
	}
	list, err := t.listComments(ctx, "c.id = $1", id)
	if err != nil {
		return Comment{}, err
	}
	if len(list) == 0 {
		return Comment{}, ErrNotFound
	}
	return list[0], nil
}

// TicketRequester returns the customer who raised a ticket, if they are
// still a member of its org. Someone who left the org gets no more mail
// about its tickets. Only the portal itself may call it.
func (t *Tx) TicketRequester(ctx context.Context, ticketID int64) (Recipient, error) {
	if !t.p.System {
		return Recipient{}, ErrNotFound
	}
	var r Recipient
	err := t.tx.QueryRow(ctx, `
		SELECT u.email, u.name FROM tickets tk
		JOIN users u ON u.id = tk.requester_id
		JOIN memberships m ON m.user_id = u.id AND m.org_id = tk.org_id
		WHERE tk.id = $1`, ticketID).Scan(&r.Email, &r.Name)
	return r, notFound(err)
}

// TicketAssignee returns the human agent a ticket is assigned to.
// Only the portal itself may call it.
func (t *Tx) TicketAssignee(ctx context.Context, ticketID int64) (Recipient, error) {
	if !t.p.System {
		return Recipient{}, ErrNotFound
	}
	var r Recipient
	err := t.tx.QueryRow(ctx, `
		SELECT u.email, u.name FROM tickets tk JOIN users u ON u.id = tk.assignee_id
		WHERE tk.id = $1 AND u.role IN ('agent', 'admin')`, ticketID).Scan(&r.Email, &r.Name)
	return r, notFound(err)
}

// AnnouncementRecipients returns the members of the orgs an emailed
// announcement is for. Only the portal itself may call it.
func (t *Tx) AnnouncementRecipients(ctx context.Context, id int64) ([]Recipient, error) {
	if !t.p.System {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, `
		SELECT DISTINCT u.email, u.name FROM announcements a
		JOIN memberships m ON a.all_orgs
			OR m.org_id IN (SELECT org_id FROM announcement_orgs WHERE announcement_id = a.id)
		JOIN users u ON u.id = m.user_id
		WHERE a.id = $1 AND a.email AND u.role = 'customer'
		ORDER BY u.email`, id)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Recipient, error) {
		var rc Recipient
		err := r.Scan(&rc.Email, &rc.Name)
		return rc, err
	})
}
