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
