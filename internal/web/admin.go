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

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// formIDs reads a multi-select of IDs.
func formIDs(r *http.Request, name string) []int64 {
	r.ParseForm()
	var ids []int64
	for _, v := range r.Form[name] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s *Server) agentsPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	s.renderAgents(w, r, p, "")
}

// renderAgents shows the service accounts. A new token is shown once.
func (s *Server) renderAgents(w http.ResponseWriter, r *http.Request, p store.Principal, newToken string) {
	accounts, err := s.svc.ListServiceAccounts(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	orgs, err := s.svc.ListOrgs(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	names := map[int64]string{}
	for _, o := range orgs {
		names[o.ID] = o.Name
	}
	s.render(w, r, http.StatusOK, "agents", "AI agents", map[string]any{
		"Accounts": accounts, "Orgs": orgs, "OrgNames": names, "Types": store.TicketTypes, "NewToken": newToken,
	})
}

func (s *Server) createAgent(w http.ResponseWriter, r *http.Request, p store.Principal) {
	r.ParseForm()
	in := service.ServiceAccountInput{
		Name:        r.FormValue("name"),
		AllOrgs:     r.FormValue("all_orgs") == "on",
		OrgIDs:      formIDs(r, "orgs"),
		TicketTypes: r.Form["types"],
	}
	_, token, err := s.svc.CreateServiceAccount(r.Context(), p, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderAgents(w, r, p, token)
}

func (s *Server) disableAgent(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if err := s.svc.DisableServiceAccount(r.Context(), p, pathID(r, "id")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/admin/agents", "Service account disabled.")
}

func (s *Server) webhooksPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	s.renderWebhooks(w, r, p, "")
}

func (s *Server) renderWebhooks(w http.ResponseWriter, r *http.Request, p store.Principal, newSecret string) {
	hooks, err := s.svc.ListWebhooks(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	status := r.URL.Query().Get("deliveries")
	deliveries, err := s.svc.ListDeliveries(r.Context(), p, status)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	orgs, err := s.svc.ListOrgs(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "webhooks", "Webhooks", map[string]any{
		"Webhooks": hooks, "Deliveries": deliveries, "Status": status, "NewSecret": newSecret,
		"Orgs": orgs, "EventTypes": service.EventTypes, "Types": store.TicketTypes, "Priorities": store.Priorities,
	})
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request, p store.Principal) {
	r.ParseForm()
	in := service.WebhookInput{
		URL:         r.FormValue("url"),
		EventTypes:  r.Form["event_types"],
		TicketTypes: r.Form["ticket_types"],
		Priorities:  r.Form["priorities"],
		OrgIDs:      formIDs(r, "orgs"),
	}
	hook, err := s.svc.CreateWebhook(r.Context(), p, in, !s.cfg.Production())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderWebhooks(w, r, p, hook.Secret)
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if err := s.svc.DeleteWebhook(r.Context(), p, pathID(r, "id")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/admin/webhooks", "Webhook deleted.")
}

func (s *Server) retryDelivery(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if err := s.svc.RetryDelivery(r.Context(), p, pathID(r, "id")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/admin/webhooks?deliveries=dead", "Delivery queued again.")
}
