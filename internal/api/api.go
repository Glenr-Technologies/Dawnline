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

// Package api serves the REST API at /api/v1. It is described in
// openapi.yaml and calls the same service layer as the UI.
package api

import (
	_ "embed"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/glenr-technologies/dawnline/internal/auth"
	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

//go:embed openapi.yaml
var openapi []byte

// API serves the REST endpoints.
type API struct {
	svc     *service.Service
	baseURL string
	log     *slog.Logger
}

// New returns an API. baseURL is the portal's address, used in events.
func New(svc *service.Service, baseURL string, log *slog.Logger) *API {
	return &API{svc: svc, baseURL: baseURL, log: log}
}

// Register adds the API routes to mux.
func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Write(openapi)
	})
	mux.HandleFunc("GET /api/v1/orgs", a.authed(a.listOrgs))
	mux.HandleFunc("GET /api/v1/tickets", a.authed(a.listTickets))
	mux.HandleFunc("POST /api/v1/tickets", a.authed(a.createTicket))
	mux.HandleFunc("GET /api/v1/tickets/{ref}", a.authed(a.getTicket))
	mux.HandleFunc("POST /api/v1/tickets/{ref}/replies", a.authed(a.reply))
	mux.HandleFunc("POST /api/v1/tickets/{ref}/reopen", a.authed(a.reopen))
	mux.HandleFunc("GET /api/v1/announcements", a.authed(a.listAnnouncements))

	// The Agent API: what AI agents use, scoped by their service account.
	mux.HandleFunc("POST /api/v1/tickets/{ref}/notes", a.authed(a.addNote))
	mux.HandleFunc("GET /api/v1/orgs/{id}/history", a.authed(a.orgHistory))
	mux.HandleFunc("GET /api/v1/events", a.authed(a.listEvents))
	mux.HandleFunc("POST /api/v1/tickets/{ref}/drafts", a.authed(a.proposeDraft))
	mux.HandleFunc("GET /api/v1/tickets/{ref}/drafts", a.authed(a.listDrafts))
	mux.HandleFunc("POST /api/v1/tickets/{ref}/triage", a.authed(a.suggestTriage))
	mux.HandleFunc("GET /api/v1/knowledge", a.authed(a.searchKnowledge))
	mux.HandleFunc("POST /api/v1/tickets/{ref}/solutions", a.authed(a.proposeSolution))
	// There is deliberately no route to approve a draft. Approval happens
	// only in the web UI, so a human always reads the text first.
}

type handler func(w http.ResponseWriter, r *http.Request, p store.Principal)

// authed rejects calls without a valid session or token.
func (a *API) authed(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
			writeError(w, http.StatusUnauthorized, "Authentication required.")
			return
		}
		h(w, r, p)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// fail maps service errors to HTTP. Anything outside the caller's scope
// is a 404, never a 403, so other orgs' tickets can't be probed.
func (a *API) fail(w http.ResponseWriter, r *http.Request, err error) {
	var inv *service.InvalidError
	switch {
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, "Not found.")
	case errors.Is(err, service.ErrForbidden):
		writeError(w, http.StatusForbidden, "Not allowed.")
	case errors.As(err, &inv):
		writeError(w, http.StatusBadRequest, inv.Msg)
	default:
		a.log.Error("api request failed", "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "Something went wrong.")
	}
}

// decode reads a JSON body of at most 1 MB.
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return &service.InvalidError{Msg: "Invalid JSON: " + err.Error()}
	}
	return nil
}

// Org is an org as API callers see it.
type Org struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Ticket is a ticket as API callers see it.
type Ticket struct {
	Ref         string     `json:"ref"`
	Org         Org        `json:"org"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Type        string     `json:"type"`
	Priority    string     `json:"priority"`
	Status      string     `json:"status"`
	Source      string     `json:"source"`
	Requester   string     `json:"requester"`
	Assignee    string     `json:"assignee,omitempty"`
	FollowUpOf  string     `json:"follow_up_of,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
	ClosedAt    *time.Time `json:"closed_at,omitempty"`
	Comments    []Comment  `json:"comments,omitempty"`
}

// Comment is a comment as API callers see it.
type Comment struct {
	ID         int64     `json:"id"`
	Kind       string    `json:"kind"`
	Body       string    `json:"body"`
	Author     string    `json:"author"`
	Staff      bool      `json:"staff"`
	ReviewedBy string    `json:"reviewed_by,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// TicketView is how a ticket looks to API and MCP callers.
func TicketView(t store.Ticket) Ticket {
	j := Ticket{
		Ref: t.Ref, Org: Org{t.OrgID, t.OrgName}, Title: t.Title,
		Description: t.Description, Type: t.Type, Priority: t.Priority, Status: t.Status,
		Source: t.Source, Requester: t.RequesterName, Assignee: t.AssigneeName, FollowUpOf: t.FollowUpOf,
		CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, ResolvedAt: t.ResolvedAt, ClosedAt: t.ClosedAt,
	}
	return j
}

// CommentView is how a comment looks to API and MCP callers.
func CommentView(c store.Comment) Comment {
	return Comment{ID: c.ID, Kind: c.Kind, Body: c.Body, Author: c.AuthorName, Staff: c.AuthorStaff,
		ReviewedBy: c.ReviewedBy, CreatedAt: c.CreatedAt}
}

func (a *API) listOrgs(w http.ResponseWriter, r *http.Request, p store.Principal) {
	orgs, err := a.svc.ListOrgs(r.Context(), p)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]Org, len(orgs))
	for i, o := range orgs {
		out[i] = Org{o.ID, o.Name}
	}
	writeJSON(w, http.StatusOK, map[string]any{"orgs": out})
}

func (a *API) listTickets(w http.ResponseWriter, r *http.Request, p store.Principal) {
	q := r.URL.Query()
	status := q.Get("status")
	if status == "" {
		status = "active"
	}
	statuses, ok := service.StatusGroups[status]
	if !ok {
		writeError(w, http.StatusBadRequest, "status must be active, resolved, closed or all.")
		return
	}
	f := store.TicketFilter{Statuses: statuses, Query: q.Get("q"), Type: q.Get("type"), Priority: q.Get("priority")}
	f.OrgID, _ = strconv.ParseInt(q.Get("org"), 10, 64)
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	tickets, err := a.svc.ListTickets(r.Context(), p, f)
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

type newTicket struct {
	Org         int64  `json:"org"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Priority    string `json:"priority"`
	FollowUpOf  string `json:"follow_up_of"`
}

func (a *API) createTicket(w http.ResponseWriter, r *http.Request, p store.Principal) {
	var in newTicket
	if err := decode(w, r, &in); err != nil {
		a.fail(w, r, err)
		return
	}
	ti := service.TicketInput{OrgID: in.Org, Title: in.Title, Description: in.Description,
		Type: in.Type, Priority: in.Priority, Source: "api", FollowUpOf: in.FollowUpOf}
	t, err := a.svc.CreateTicket(r.Context(), p, ti)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, TicketView(t))
}

func (a *API) getTicket(w http.ResponseWriter, r *http.Request, p store.Principal) {
	v, err := a.svc.GetTicket(r.Context(), p, r.PathValue("ref"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	j := TicketView(v.Ticket)
	j.Comments = make([]Comment, len(v.Comments))
	for i, c := range v.Comments {
		j.Comments[i] = CommentView(c)
	}
	writeJSON(w, http.StatusOK, j)
}

func (a *API) reply(w http.ResponseWriter, r *http.Request, p store.Principal) {
	var in struct {
		Body string `json:"body"`
	}
	ref := r.PathValue("ref")
	err := decode(w, r, &in)
	var c store.Comment
	if err == nil {
		c, err = a.svc.Reply(r.Context(), p, ref, in.Body)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, CommentView(c))
}

func (a *API) reopen(w http.ResponseWriter, r *http.Request, p store.Principal) {
	err := a.svc.Reopen(r.Context(), p, r.PathValue("ref"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Announcement is an announcement as API callers see it.
type Announcement struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	Kind        string     `json:"kind"`
	BannerUntil *time.Time `json:"banner_until,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (a *API) listAnnouncements(w http.ResponseWriter, r *http.Request, p store.Principal) {
	list, err := a.svc.ListAnnouncements(r.Context(), p)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]Announcement, len(list))
	for i, an := range list {
		out[i] = Announcement{an.ID, an.Title, an.Body, an.Kind, an.BannerUntil, an.CreatedAt}
	}
	writeJSON(w, http.StatusOK, map[string]any{"announcements": out})
}
