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

// Announcement is news for all orgs or for some of them.
type Announcement struct {
	ID          int64
	Title       string
	Body        string
	Kind        string // info, maintenance or incident
	AllOrgs     bool
	OrgIDs      []int64
	BannerUntil *time.Time
	Email       bool
	CreatedAt   time.Time
}

// NewAnnouncement is the input for CreateAnnouncement.
type NewAnnouncement struct {
	Title       string
	Body        string
	Kind        string
	OrgIDs      []int64 // empty means all orgs
	BannerUntil *time.Time
	Email       bool
}

// CreateAnnouncement publishes an announcement. Human agents only.
func (t *Tx) CreateAnnouncement(ctx context.Context, n NewAnnouncement) (Announcement, error) {
	if !t.p.IsHumanAgent() {
		return Announcement{}, ErrNotFound
	}
	var id int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO announcements (title, body, kind, all_orgs, banner_until, email, author_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		n.Title, n.Body, n.Kind, len(n.OrgIDs) == 0, n.BannerUntil, n.Email, t.p.UserID).Scan(&id)
	if err != nil {
		return Announcement{}, err
	}
	if len(n.OrgIDs) > 0 {
		_, err = t.tx.Exec(ctx, `INSERT INTO announcement_orgs (announcement_id, org_id)
			SELECT $1, unnest($2::bigint[])`, id, n.OrgIDs)
		if err != nil {
			return Announcement{}, err
		}
	}
	return t.GetAnnouncement(ctx, id)
}

// visibleAnnouncements limits announcements to those meant for the caller.
func (t *Tx) visibleAnnouncements(q *query) string {
	if t.p.AllOrgs {
		return "true"
	}
	return `(a.all_orgs OR EXISTS (SELECT 1 FROM announcement_orgs ao
		WHERE ao.announcement_id = a.id AND ao.org_id = ANY(` + q.arg(t.p.OrgIDs) + `)))`
}

const announcementSelect = `
	SELECT a.id, a.title, a.body, a.kind, a.all_orgs,
		coalesce((SELECT array_agg(org_id ORDER BY org_id) FROM announcement_orgs WHERE announcement_id = a.id), '{}'),
		a.banner_until, a.email, a.created_at
	FROM announcements a`

func scanAnnouncements(rows pgx.Rows) ([]Announcement, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Announcement, error) {
		var a Announcement
		err := r.Scan(&a.ID, &a.Title, &a.Body, &a.Kind, &a.AllOrgs, &a.OrgIDs, &a.BannerUntil, &a.Email, &a.CreatedAt)
		return a, err
	})
}

// GetAnnouncement returns one announcement the caller may see.
func (t *Tx) GetAnnouncement(ctx context.Context, id int64) (Announcement, error) {
	q := &query{}
	cond := t.visibleAnnouncements(q)
	rows, _ := t.tx.Query(ctx, announcementSelect+` WHERE a.id = `+q.arg(id)+` AND `+cond, q.args...)
	list, err := scanAnnouncements(rows)
	if err != nil {
		return Announcement{}, err
	}
	if len(list) == 0 {
		return Announcement{}, ErrNotFound
	}
	return list[0], nil
}

// ListAnnouncements returns the newest announcements the caller may see.
// With bannersOnly, it returns only those whose banner is still showing.
func (t *Tx) ListAnnouncements(ctx context.Context, bannersOnly bool) ([]Announcement, error) {
	q := &query{}
	where := t.visibleAnnouncements(q)
	if bannersOnly {
		where += " AND a.banner_until > now()"
	}
	rows, _ := t.tx.Query(ctx, announcementSelect+` WHERE `+where+` ORDER BY a.created_at DESC LIMIT 50`, q.args...)
	return scanAnnouncements(rows)
}
