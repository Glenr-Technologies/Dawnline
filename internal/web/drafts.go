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

	"github.com/glenr-technologies/dawnline/internal/auth"
	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

func (s *Server) draftsPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if !p.IsHumanAgent() {
		s.fail(w, r, service.ErrNotFound)
		return
	}
	drafts, err := s.svc.PendingDrafts(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "drafts", "Drafts to review", drafts)
}

// approveDraft is the only way a draft reaches a customer: a signed-in
// human presses Approve in the web UI, after reading and maybe editing it.
func (s *Server) approveDraft(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if _, err := s.svc.ApproveDraft(r.Context(), p, pathID(r, "id"), r.FormValue("body")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, auth.LocalPath(r.FormValue("back")), "Reply approved and sent.")
}

func (s *Server) rejectDraft(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if err := s.svc.RejectDraft(r.Context(), p, pathID(r, "id"), r.FormValue("reason")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, auth.LocalPath(r.FormValue("back")), "Draft rejected.")
}

func (s *Server) applyTriage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	ref, err := s.svc.ApplyTriage(r.Context(), p, pathID(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, ticketURL(ref), "Suggestion applied.")
}

func (s *Server) dismissTriage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	ref, err := s.svc.DismissTriage(r.Context(), p, pathID(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, ticketURL(ref), "Suggestion dismissed.")
}
