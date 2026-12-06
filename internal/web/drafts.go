// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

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
