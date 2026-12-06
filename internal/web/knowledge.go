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

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// solutionsPage shows proposed library entries for review, and the
// approved library.
func (s *Server) solutionsPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if !p.IsHumanAgent() {
		s.fail(w, r, service.ErrNotFound) // customers don't learn the page exists
		return
	}
	proposed, err := s.svc.ListSolutions(r.Context(), p, "proposed")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	approved, err := s.svc.ListSolutions(r.Context(), p, "approved")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "solutions", "Solutions library", map[string]any{
		"Proposed": proposed, "Approved": approved,
	})
}

func (s *Server) approveSolution(w http.ResponseWriter, r *http.Request, p store.Principal) {
	err := s.svc.ApproveSolution(r.Context(), p, pathID(r, "id"), r.FormValue("problem"), r.FormValue("solution"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/solutions", "Entry added to the library.")
}

func (s *Server) rejectSolution(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if err := s.svc.RejectSolution(r.Context(), p, pathID(r, "id")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/solutions", "Entry rejected.")
}

// knowledgePage shows the knowledge sources and the assistant's settings.
func (s *Server) knowledgePage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if !p.IsAdmin() {
		s.fail(w, r, service.ErrNotFound)
		return
	}
	sources, err := s.svc.ListKnowledgeSources(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "knowledge", "AI knowledge", map[string]any{
		"Sources": sources, "Assistant": s.cfg.Assistant,
	})
}

func (s *Server) createSource(w http.ResponseWriter, r *http.Request, p store.Principal) {
	_, err := s.svc.CreateKnowledgeSource(r.Context(), p, r.FormValue("kind"), r.FormValue("location"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.refreshKnowledge()
	back(w, r, "/admin/knowledge", "Source added. It is being fetched now.")
}

func (s *Server) deleteSource(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if err := s.svc.DeleteKnowledgeSource(r.Context(), p, pathID(r, "id")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/admin/knowledge", "Source deleted.")
}

func (s *Server) refreshSources(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if !p.IsAdmin() {
		s.fail(w, r, service.ErrForbidden)
		return
	}
	s.refreshKnowledge()
	back(w, r, "/admin/knowledge", "Refresh started.")
}

func (s *Server) refreshKnowledge() {
	if s.RefreshKnowledge != nil {
		s.RefreshKnowledge()
	}
}
