// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/glenr-technologies/dawnline/internal/events"
	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

func (a *API) addNote(w http.ResponseWriter, r *http.Request, p store.Principal) {
	var in struct {
		Body string `json:"body"`
	}
	n, err := a.svc.ParseRef(r.PathValue("ref"))
	if err == nil {
		err = decode(w, r, &in)
	}
	var c store.Comment
	if err == nil {
		c, err = a.svc.AddNote(r.Context(), p, n, in.Body)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, CommentView(c))
}

func (a *API) orgHistory(w http.ResponseWriter, r *http.Request, p store.Principal) {
	org, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	tickets, err := a.svc.SearchOrgHistory(r.Context(), p, org, r.URL.Query().Get("q"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]Ticket, len(tickets))
	for i, t := range tickets {
		out[i] = TicketView(a.svc, t)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tickets": out})
}

func (a *API) listEvents(w http.ResponseWriter, r *http.Request, p store.Principal) {
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := a.svc.EventsAfter(r.Context(), p, after, limit)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]events.CloudEvent, len(list))
	next := after
	for i, e := range list {
		out[i] = events.ToCloudEvent(e, a.baseURL)
		next = e.ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out, "next": strconv.FormatInt(next, 10)})
}

// Draft is an AI draft as staff API callers see it.
type Draft struct {
	ID            int64      `json:"id"`
	Ticket        string     `json:"ticket"`
	Body          string     `json:"body"`
	Status        string     `json:"status"`
	Agent         string     `json:"agent"`
	DecidedBy     string     `json:"decided_by,omitempty"`
	DecidedAt     *time.Time `json:"decided_at,omitempty"`
	Reason        string     `json:"reason,omitempty"`
	PublishedBody string     `json:"published_body,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// DraftView is how a draft looks to staff API and MCP callers.
func DraftView(svc *service.Service, d store.Draft) Draft {
	return Draft{
		ID: d.ID, Ticket: svc.Ref(d.TicketNumber), Body: d.Body, Status: d.Status, Agent: d.AgentName,
		DecidedBy: d.DecidedByName, DecidedAt: d.DecidedAt, Reason: d.Reason, PublishedBody: d.PublishedBody,
		CreatedAt: d.CreatedAt,
	}
}

func (a *API) proposeDraft(w http.ResponseWriter, r *http.Request, p store.Principal) {
	var in struct {
		Body string `json:"body"`
	}
	n, err := a.svc.ParseRef(r.PathValue("ref"))
	if err == nil {
		err = decode(w, r, &in)
	}
	var d store.Draft
	if err == nil {
		d, err = a.svc.ProposeDraft(r.Context(), p, n, in.Body)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, DraftView(a.svc, d))
}

func (a *API) listDrafts(w http.ResponseWriter, r *http.Request, p store.Principal) {
	n, err := a.svc.ParseRef(r.PathValue("ref"))
	var drafts []store.Draft
	if err == nil {
		drafts, err = a.svc.TicketDrafts(r.Context(), p, n)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]Draft, len(drafts))
	for i, d := range drafts {
		out[i] = DraftView(a.svc, d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"drafts": out})
}

func (a *API) suggestTriage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	var in struct {
		Priority string `json:"priority"`
		Type     string `json:"type"`
		Summary  string `json:"summary"`
	}
	n, err := a.svc.ParseRef(r.PathValue("ref"))
	if err == nil {
		err = decode(w, r, &in)
	}
	var tr store.Triage
	if err == nil {
		tr, err = a.svc.SuggestTriage(r.Context(), p, n, service.TriageInput{Priority: in.Priority, Type: in.Type, Summary: in.Summary})
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": tr.ID, "priority": tr.Priority, "type": tr.Type, "summary": tr.Summary, "status": tr.Status,
	})
}
