// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"net/http"
	"strconv"
	"time"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

func (s *Server) announcementsPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	list, err := s.svc.ListAnnouncements(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data := map[string]any{"Announcements": list}
	if p.IsHumanAgent() {
		orgs, err := s.svc.ListOrgs(r.Context(), p)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		data["Orgs"] = orgs
		data["Mail"] = s.cfg.SMTP.Enabled()
	}
	s.render(w, r, http.StatusOK, "announcements", "Announcements", data)
}

func (s *Server) publishAnnouncement(w http.ResponseWriter, r *http.Request, p store.Principal) {
	r.ParseForm()
	in := service.AnnouncementInput{
		Title: r.FormValue("title"),
		Body:  r.FormValue("body"),
		Kind:  r.FormValue("kind"),
		Email: r.FormValue("email") == "on",
	}
	for _, v := range r.Form["orgs"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			in.OrgIDs = append(in.OrgIDs, id)
		}
	}
	if hours, _ := strconv.Atoi(r.FormValue("banner_hours")); hours > 0 {
		until := time.Now().Add(time.Duration(hours) * time.Hour)
		in.BannerUntil = &until
	}
	if _, err := s.svc.PublishAnnouncement(r.Context(), p, in); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/announcements", "Announcement published.")
}
