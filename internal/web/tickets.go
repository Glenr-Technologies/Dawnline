// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"net/http"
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
	followUp, _ := strconv.ParseInt(r.URL.Query().Get("follow_up"), 10, 64)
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
	in.FollowUpOf, _ = strconv.ParseInt(r.FormValue("follow_up"), 10, 64)
	t, err := s.svc.CreateTicket(r.Context(), p, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, s.ticketURL(t.Number), "Ticket "+s.svc.Ref(t.Number)+" created.")
}

func (s *Server) ticketURL(number int64) string {
	return "/tickets/" + s.svc.Ref(number)
}

// ticketNumber reads the {ref} path value.
func (s *Server) ticketNumber(r *http.Request) (int64, error) {
	return s.svc.ParseRef(r.PathValue("ref"))
}

func (s *Server) ticketPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	n, err := s.ticketNumber(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v, err := s.svc.GetTicket(r.Context(), p, n)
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
		if data["Drafts"], err = s.svc.TicketDrafts(r.Context(), p, n); err != nil {
			s.fail(w, r, err)
			return
		}
		if data["Triage"], err = s.svc.PendingTriage(r.Context(), p, n); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.render(w, r, http.StatusOK, "ticket", s.svc.Ref(v.Ticket.Number)+" "+v.Ticket.Title, data)
}

func (s *Server) updateTicket(w http.ResponseWriter, r *http.Request, p store.Principal) {
	n, err := s.ticketNumber(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u := service.TicketUpdate{
		Status: r.FormValue("status"), Priority: r.FormValue("priority"), Type: r.FormValue("type"),
	}
	if v, ok := r.Form["assignee"]; ok {
		id, _ := strconv.ParseInt(v[0], 10, 64)
		u.AssigneeID = &id
	}
	if err := s.svc.UpdateTicket(r.Context(), p, n, u); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, s.ticketURL(n), "Ticket updated.")
}

func (s *Server) addNote(w http.ResponseWriter, r *http.Request, p store.Principal) {
	n, err := s.ticketNumber(r)
	if err == nil {
		_, err = s.svc.AddNote(r.Context(), p, n, r.FormValue("body"))
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, s.ticketURL(n), "Note added.")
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
	n, err := s.ticketNumber(r)
	if err == nil {
		_, err = s.svc.Reply(r.Context(), p, n, r.FormValue("body"))
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, s.ticketURL(n), "Reply sent.")
}

func (s *Server) reopen(w http.ResponseWriter, r *http.Request, p store.Principal) {
	n, err := s.ticketNumber(r)
	if err == nil {
		err = s.svc.Reopen(r.Context(), p, n)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, s.ticketURL(n), "Ticket reopened.")
}
