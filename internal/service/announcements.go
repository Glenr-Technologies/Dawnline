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

package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// AnnouncementInput is an announcement as an agent writes it.
type AnnouncementInput struct {
	Title       string
	Body        string
	Kind        string     // info, maintenance or incident
	OrgIDs      []int64    // empty means all orgs
	BannerUntil *time.Time // show a banner until then; nil for no banner
	Email       bool       // also email the orgs' members
}

// PublishAnnouncement publishes news to all orgs or to some. Human agents only.
func (s *Service) PublishAnnouncement(ctx context.Context, p store.Principal, in AnnouncementInput) (store.Announcement, error) {
	if !p.IsHumanAgent() {
		return store.Announcement{}, ErrForbidden
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(in.Body)
	switch {
	case in.Title == "" || utf8.RuneCountInString(in.Title) > maxTitle:
		return store.Announcement{}, invalid("Title is required and must be at most %d characters.", maxTitle)
	case in.Body == "" || utf8.RuneCountInString(in.Body) > maxBody:
		return store.Announcement{}, invalid("Text is required and must be at most %d characters.", maxBody)
	case in.Kind != "info" && in.Kind != "maintenance" && in.Kind != "incident":
		return store.Announcement{}, invalid("Kind must be info, maintenance or incident.")
	case in.BannerUntil != nil && in.BannerUntil.Before(time.Now()):
		return store.Announcement{}, invalid("The banner end time is in the past.")
	}

	var a store.Announcement
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		for _, id := range in.OrgIDs {
			if _, err := tx.GetOrg(ctx, id); err != nil {
				return invalid("Unknown org.")
			}
		}
		var err error
		a, err = tx.CreateAnnouncement(ctx, store.NewAnnouncement{
			Title: in.Title, Body: in.Body, Kind: in.Kind, OrgIDs: in.OrgIDs,
			BannerUntil: in.BannerUntil, Email: in.Email,
		})
		if err != nil {
			return err
		}
		err = tx.Audit(ctx, "announcement.published", nil, nil,
			map[string]any{"announcement_id": a.ID, "orgs": in.OrgIDs, "email": in.Email})
		if err != nil {
			return err
		}
		return tx.AddEvent(ctx, "announcement.published", nil, map[string]any{"announcement_id": a.ID, "kind": a.Kind})
	})
	return a, err
}

// ListAnnouncements returns the announcements meant for the caller.
func (s *Service) ListAnnouncements(ctx context.Context, p store.Principal) ([]store.Announcement, error) {
	return s.announcements(ctx, p, false)
}

// Banners returns the announcements whose banner is showing for the caller.
func (s *Service) Banners(ctx context.Context, p store.Principal) ([]store.Announcement, error) {
	return s.announcements(ctx, p, true)
}

func (s *Service) announcements(ctx context.Context, p store.Principal, bannersOnly bool) ([]store.Announcement, error) {
	var out []store.Announcement
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListAnnouncements(ctx, bannersOnly)
		return err
	})
	return out, err
}
