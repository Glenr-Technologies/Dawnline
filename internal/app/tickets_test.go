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

package app

import (
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestTicketLifecycleThroughTheUI(t *testing.T) {
	f := newFixture(t)
	res := f.alice.post("/tickets", url.Values{
		"title": {"Cannot log in"}, "description": {"**Error 500** on login"},
		"type": {"incident"}, "priority": {"P1"},
	})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create = %d", res.StatusCode)
	}
	path := strings.Split(res.Header.Get("Location"), "?")[0]
	if path != "/tickets/ACME-1" {
		t.Fatalf("redirect to %q", path)
	}

	code, body := f.alice.get(path)
	if code != http.StatusOK || !strings.Contains(body, "<strong>Error 500</strong>") {
		t.Fatalf("ticket page %d, markdown not rendered", code)
	}

	f.sam.post(path+"/replies", url.Values{"body": {"We are on it."}})
	_, body = f.alice.get(path)
	if !strings.Contains(body, "We are on it.") || !strings.Contains(body, "Open") {
		t.Error("agent reply not shown or status not open")
	}
}

func TestTicketAPI(t *testing.T) {
	f := newFixture(t)
	ref := f.alice.createTicket("API ticket")

	code, js := f.alice.api("GET", "/api/v1/tickets/"+ref, nil)
	if code != http.StatusOK || js["title"] != "API ticket" || js["status"] != "new" || js["source"] != "api" {
		t.Fatalf("get = %d %v", code, js)
	}
	code, js = f.alice.api("POST", "/api/v1/tickets/"+ref+"/replies", map[string]string{"body": "More detail"})
	if code != http.StatusCreated || js["kind"] != "public" {
		t.Fatalf("reply = %d %v", code, js)
	}
	code, js = f.alice.api("POST", "/api/v1/tickets", map[string]any{"title": "x"})
	if code != http.StatusBadRequest || js["error"] == "" {
		t.Errorf("invalid create = %d %v", code, js)
	}
	code, _ = f.alice.api("POST", "/api/v1/tickets", map[string]any{"bogus": 1})
	if code != http.StatusBadRequest {
		t.Errorf("unknown field = %d, want 400", code)
	}
	code, js = f.alice.api("GET", "/api/v1/orgs", nil)
	if orgs := js["orgs"].([]any); code != http.StatusOK || len(orgs) != 1 {
		t.Errorf("orgs = %d %v", code, js)
	}
}

func TestAPIRequiresAuth(t *testing.T) {
	f := newFixture(t)
	res, err := http.Get(f.srv.URL + "/api/v1/tickets")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusUnauthorized || res.Header.Get("WWW-Authenticate") == "" {
		t.Fatalf("got %d", res.StatusCode)
	}
}

func TestOpenAPISpecIsServed(t *testing.T) {
	f := newFixture(t)
	code, body := f.alice.get("/api/v1/openapi.yaml")
	if code != http.StatusOK || !strings.HasPrefix(body, "# Copyright") || !strings.Contains(body, "openapi: 3.1.0") {
		t.Fatalf("got %d", code)
	}
}

func TestAgentWorkspace(t *testing.T) {
	f := newFixture(t)
	ref := f.alice.createTicket("Queue me")

	_, body := f.sam.get("/tickets")
	if !strings.Contains(body, "Queue") || !strings.Contains(body, "Queue me") {
		t.Fatal("agent queue does not list the ticket")
	}
	res := f.sam.post("/tickets/"+ref+"/update", url.Values{
		"status": {"waiting"}, "priority": {"P1"}, "type": {"incident"}, "assignee": {itoa(f.sam.user.ID)},
	})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("update = %d", res.StatusCode)
	}
	_, body = f.sam.get("/tickets?assignee=me")
	if !strings.Contains(body, "Queue me") {
		t.Error("assigned ticket missing from my queue")
	}
	if res := f.alice.post("/tickets/"+ref+"/update", url.Values{"status": {"closed"}}); res.StatusCode != http.StatusForbidden {
		t.Errorf("customer update = %d, want 403", res.StatusCode)
	}

	if code, body := f.ada.get("/admin/audit"); code != http.StatusOK || !strings.Contains(body, "ticket.updated") {
		t.Errorf("audit page %d", code)
	}
	if code, _ := f.sam.get("/admin/audit"); code != http.StatusForbidden {
		t.Errorf("agent audit page = %d, want 403", code)
	}
}

func TestAdminSetsUpAgentsAndWebhooks(t *testing.T) {
	f := newFixture(t)
	res := f.ada.post("/admin/agents", url.Values{"name": {"Triage bot"}, "all_orgs": {"on"}})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create agent = %d", res.StatusCode)
	}
	if code, body := f.ada.get("/admin/agents"); code != http.StatusOK || !strings.Contains(body, "Triage bot") {
		t.Errorf("agents page %d", code)
	}
	res = f.ada.post("/admin/webhooks", url.Values{"url": {"https://hooks.example.com/x"}, "event_types": {"ticket.created"}})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create webhook = %d", res.StatusCode)
	}
	if code, body := f.ada.get("/admin/webhooks"); code != http.StatusOK || !strings.Contains(body, "hooks.example.com") {
		t.Errorf("webhooks page %d", code)
	}
	for _, path := range []string{"/admin/agents", "/admin/webhooks"} {
		if code, _ := f.sam.get(path); code != http.StatusForbidden {
			t.Errorf("agent on %s = %d, want 403", path, code)
		}
	}
}

func TestBadBearerTokenIsRejected(t *testing.T) {
	f := newFixture(t)
	bad := &client{t: t, base: f.srv.URL, http: &http.Client{}, token: "dla_nope"}
	if code, _ := bad.api("GET", "/api/v1/tickets", nil); code != http.StatusUnauthorized {
		t.Errorf("bad token = %d, want 401", code)
	}
}

// The live filter script asks for just the ticket rows with X-Partial.
func TestTicketListPartial(t *testing.T) {
	f := newFixture(t)
	f.alice.createTicket("Acme printer jam")

	req, _ := http.NewRequest("GET", f.alice.base+"/tickets?status=all", nil)
	req.Header.Set("X-Partial", "true")
	res, err := f.alice.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), "Acme printer jam") {
		t.Error("partial is missing the ticket")
	}
	if strings.Contains(string(body), "<html") {
		t.Error("partial includes the full page layout")
	}

	_, page := f.alice.get("/tickets?status=all")
	if !strings.Contains(page, `src="/static/filter.js"`) || !strings.Contains(page, `data-live="ticket-list"`) {
		t.Error("full page does not wire up the live filter")
	}
}
