// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package api

import (
	"net/http"
	"strconv"

	"github.com/glenr-technologies/dawnline/internal/events"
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
	writeJSON(w, http.StatusCreated, toComment(c))
}

func (a *API) orgHistory(w http.ResponseWriter, r *http.Request, p store.Principal) {
	org, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	tickets, err := a.svc.SearchOrgHistory(r.Context(), p, org, r.URL.Query().Get("q"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	out := make([]ticketJSON, len(tickets))
	for i, t := range tickets {
		out[i] = a.ticket(t)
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
