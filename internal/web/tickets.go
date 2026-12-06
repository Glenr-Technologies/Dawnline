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
	"net/url"
	"strconv"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

var statusLabels = map[string]string{
	"new": "New", "open": "Open", "waiting": "Waiting on customer", "resolved": "Resolved", "closed": "Closed",
}

func statusLabel(s string) string { return statusLabels[s] }

// listFilter reads the ticket list filters from the query string.
func listFilter(r *http.Request, p store.Principal) (store.TicketFilter, map[string]string) {
	q := r.URL.Query()
	form := map[string]string{
		"status": q.Get("status"), "q": q.Get("q"), "org": q.Get("org"),
		"type": q.Get("type"), "priority": q.Get("priority"), "assignee": q.Get("assignee"),
	}
	if _, ok := service.StatusGroups[form["status"]]; !ok {
		form["status"] = "active"
	}
	f := store.TicketFilter{
		Statuses: service.StatusGroups[form["status"]],
		Query:    form["q"],
		Type:     form["type"],
		Priority: form["priority"],
	}
	f.OrgID, _ = strconv.ParseInt(form["org"], 10, 64)
	// Agents get the queue: unassigned first, then priority, then age.
	if p.IsHumanAgent() {
		f.Queue = true
		switch form["assignee"] {
		case "me":
			f.AssigneeID = p.UserID
		case "unassigned":
			f.Unassigned = true
		}
	}
	return f, form
}

func (s *Server) ticketsPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	f, form := listFilter(r, p)
	tickets, err := s.svc.ListTickets(r.Context(), p, f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	orgs, err := s.svc.ListOrgs(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "tickets", "Tickets", map[string]any{
		"Tickets": tickets, "Orgs": orgs, "Form": form,
		"Types": store.TicketTypes, "Priorities": store.Priorities,
	})
}

func (s *Server) newTicketPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	orgs, err := s.svc.ListOrgs(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	followUp := r.URL.Query().Get("follow_up")
	if _, _, ok := store.ParseRef(followUp); !ok {
		followUp = ""
	}
	s.render(w, r, http.StatusOK, "ticket_new", "New ticket", map[string]any{
		"Orgs": orgs, "FollowUp": followUp, "Org": r.URL.Query().Get("org"),
	})
}

func (s *Server) createTicket(w http.ResponseWriter, r *http.Request, p store.Principal) {
	in := service.TicketInput{
		Title:       r.FormValue("title"),
		Description: r.FormValue("description"),
		Type:        r.FormValue("type"),
		Priority:    r.FormValue("priority"),
		Source:      "ui",
	}
	in.OrgID, _ = strconv.ParseInt(r.FormValue("org"), 10, 64)
	in.FollowUpOf = r.FormValue("follow_up")
	t, err := s.svc.CreateTicket(r.Context(), p, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, ticketURL(t.Ref), "Ticket "+t.Ref+" created.")
}

func ticketURL(ref string) string {
	return "/tickets/" + url.PathEscape(ref)
}

func (s *Server) ticketPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	ref := r.PathValue("ref")
	v, err := s.svc.GetTicket(r.Context(), p, ref)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data := map[string]any{"Ticket": v.Ticket, "Comments": v.Comments}
	if p.IsHumanAgent() {
		if data["Agents"], err = s.svc.ListAgents(r.Context(), p); err != nil {
			s.fail(w, r, err)
			return
		}
		data["Statuses"], data["Types"], data["Priorities"] = store.Statuses, store.TicketTypes, store.Priorities
		if data["Drafts"], err = s.svc.TicketDrafts(r.Context(), p, ref); err != nil {
			s.fail(w, r, err)
			return
		}
		if data["Triage"], err = s.svc.PendingTriage(r.Context(), p, ref); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.render(w, r, http.StatusOK, "ticket", v.Ticket.Ref+" "+v.Ticket.Title, data)
}

func (s *Server) updateTicket(w http.ResponseWriter, r *http.Request, p store.Principal) {
	ref := r.PathValue("ref")
	u := service.TicketUpdate{
		Status: r.FormValue("status"), Priority: r.FormValue("priority"), Type: r.FormValue("type"),
	}
	if v, ok := r.Form["assignee"]; ok {
		id, _ := strconv.ParseInt(v[0], 10, 64)
		u.AssigneeID = &id
	}
	if err := s.svc.UpdateTicket(r.Context(), p, ref, u); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, ticketURL(ref), "Ticket updated.")
}

func (s *Server) addNote(w http.ResponseWriter, r *http.Request, p store.Principal) {
	ref := r.PathValue("ref")
	_, err := s.svc.AddNote(r.Context(), p, ref, r.FormValue("body"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, ticketURL(ref), "Note added.")
}

func (s *Server) auditPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	entries, err := s.svc.ListAudit(r.Context(), p, before)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var next int64
	if len(entries) == 100 {
		next = entries[len(entries)-1].ID
	}
	s.render(w, r, http.StatusOK, "audit", "Audit log", map[string]any{"Entries": entries, "Next": next})
}

func (s *Server) reply(w http.ResponseWriter, r *http.Request, p store.Principal) {
	ref := r.PathValue("ref")
	_, err := s.svc.Reply(r.Context(), p, ref, r.FormValue("body"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, ticketURL(ref), "Reply sent.")
}

func (s *Server) reopen(w http.ResponseWriter, r *http.Request, p store.Principal) {
	ref := r.PathValue("ref")
	err := s.svc.Reopen(r.Context(), p, ref)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, ticketURL(ref), "Ticket reopened.")
}
