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
	ref := r.PathValue("ref")
	err := decode(w, r, &in)
	var c store.Comment
	if err == nil {
		c, err = a.svc.AddNote(r.Context(), p, ref, in.Body)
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
		out[i] = TicketView(t)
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
func DraftView(d store.Draft) Draft {
	return Draft{
		ID: d.ID, Ticket: d.TicketRef, Body: d.Body, Status: d.Status, Agent: d.AgentName,
		DecidedBy: d.DecidedByName, DecidedAt: d.DecidedAt, Reason: d.Reason, PublishedBody: d.PublishedBody,
		CreatedAt: d.CreatedAt,
	}
}

func (a *API) proposeDraft(w http.ResponseWriter, r *http.Request, p store.Principal) {
	var in struct {
		Body string `json:"body"`
	}
	ref := r.PathValue("ref")
	err := decode(w, r, &in)
	var d store.Draft
	if err == nil {
		d, err = a.svc.ProposeDraft(r.Context(), p, ref, in.Body)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, DraftView(d))
}

func (a *API) listDrafts(w http.ResponseWriter, r *http.Request, p store.Principal) {
	drafts, err := a.svc.TicketDrafts(r.Context(), p, r.PathValue("ref"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]Draft, len(drafts))
	for i, d := range drafts {
		out[i] = DraftView(d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"drafts": out})
}

func (a *API) suggestTriage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	var in struct {
		Priority string `json:"priority"`
		Type     string `json:"type"`
		Summary  string `json:"summary"`
	}
	ref := r.PathValue("ref")
	err := decode(w, r, &in)
	var tr store.Triage
	if err == nil {
		tr, err = a.svc.SuggestTriage(r.Context(), p, ref, service.TriageInput{Priority: in.Priority, Type: in.Type, Summary: in.Summary})
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": tr.ID, "priority": tr.Priority, "type": tr.Type, "summary": tr.Summary, "status": tr.Status,
	})
}
