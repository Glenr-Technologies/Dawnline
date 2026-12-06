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

// The isolation suite. Each test here guards one rule from SPEC §13.
// Never weaken one to make a change pass.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/mail"
	"github.com/glenr-technologies/dawnline/internal/service"
)

func TestIsolationTicketLists(t *testing.T) {
	f := newFixture(t)
	f.alice.createTicket("Acme secret outage")
	f.gary.createTicket("Globex secret outage")

	for _, c := range []*client{f.alice, f.anna} {
		_, body := c.get("/tickets?status=all")
		if !strings.Contains(body, "Acme secret outage") {
			t.Errorf("%s does not see her own org's ticket", c.user.Email)
		}
		if strings.Contains(body, "Globex") {
			t.Errorf("%s sees Globex data in the UI list", c.user.Email)
		}
		_, js := c.api("GET", "/api/v1/tickets?status=all", nil)
		if n := len(js["tickets"].([]any)); n != 1 {
			t.Errorf("%s gets %d tickets from the API, want 1", c.user.Email, n)
		}
	}

	// An agent sees both.
	_, js := f.sam.api("GET", "/api/v1/tickets?status=all", nil)
	if n := len(js["tickets"].([]any)); n != 2 {
		t.Errorf("agent gets %d tickets, want 2", n)
	}
}

func TestIsolationSearch(t *testing.T) {
	f := newFixture(t)
	f.gary.createTicket("Globex kubernetes meltdown")
	_, body := f.alice.get("/tickets?status=all&q=kubernetes")
	if strings.Contains(body, "meltdown") {
		t.Error("UI search leaks another org's ticket")
	}
	_, js := f.alice.api("GET", "/api/v1/tickets?status=all&q=kubernetes", nil)
	if n := len(js["tickets"].([]any)); n != 0 {
		t.Errorf("API search returns %d tickets from another org", n)
	}
	// Filtering by the other org's ID returns nothing too.
	_, js = f.alice.api("GET", "/api/v1/tickets?status=all&org="+itoa(f.globex), nil)
	if n := len(js["tickets"].([]any)); n != 0 {
		t.Errorf("org filter returns %d tickets from another org", n)
	}
}

func TestIsolationDirectURLs(t *testing.T) {
	f := newFixture(t)
	ref := f.gary.createTicket("Globex private")

	if code, body := f.alice.get("/tickets/" + ref); code != http.StatusNotFound || strings.Contains(body, "Globex private") {
		t.Errorf("UI direct URL: %d", code)
	}
	if code, _ := f.alice.api("GET", "/api/v1/tickets/"+ref, nil); code != http.StatusNotFound {
		t.Errorf("API direct URL: %d, want 404", code)
	}
	if code, _ := f.alice.api("POST", "/api/v1/tickets/"+ref+"/replies", map[string]string{"body": "hi"}); code != http.StatusNotFound {
		t.Errorf("API reply to other org: %d, want 404", code)
	}
	if code, _ := f.alice.api("POST", "/api/v1/tickets/"+ref+"/reopen", nil); code != http.StatusNotFound {
		t.Errorf("API reopen of other org: %d, want 404", code)
	}
	if res := f.alice.post("/tickets/"+ref+"/replies", url.Values{"body": {"hi"}}); res.StatusCode != http.StatusNotFound {
		t.Errorf("UI reply to other org: %d, want 404", res.StatusCode)
	}
	code, _ := f.alice.api("POST", "/api/v1/tickets", map[string]any{
		"org": f.globex, "title": "x", "description": "y", "type": "question", "priority": "P3",
	})
	if code != http.StatusNotFound {
		t.Errorf("create in other org: %d, want 404", code)
	}

	// The same org's other member can open it.
	acme := f.alice.createTicket("Acme shared")
	if code, _ := f.anna.get("/tickets/" + acme); code != http.StatusOK {
		t.Errorf("org member direct URL: %d, want 200", code)
	}
}

func TestIsolationInternalNotes(t *testing.T) {
	f := newFixture(t)
	ref := f.alice.createTicket("Needs a note")
	f.sam.post("/tickets/"+ref+"/notes", url.Values{"body": {"STAFF-ONLY-NOTE"}})

	if _, body := f.sam.get("/tickets/" + ref); !strings.Contains(body, "STAFF-ONLY-NOTE") {
		t.Fatal("agent does not see the note")
	}
	for _, c := range []*client{f.alice, f.anna} {
		if _, body := c.get("/tickets/" + ref); strings.Contains(body, "STAFF-ONLY-NOTE") {
			t.Errorf("%s sees an internal note in the UI", c.user.Email)
		}
		if _, js := c.api("GET", "/api/v1/tickets/"+ref, nil); strings.Contains(fmtJSON(js), "STAFF-ONLY-NOTE") {
			t.Errorf("%s sees an internal note through the API", c.user.Email)
		}
	}
	if res := f.alice.post("/tickets/"+ref+"/notes", url.Values{"body": {"x"}}); res.StatusCode != http.StatusForbidden {
		t.Errorf("customer posting a note: %d, want 403", res.StatusCode)
	}
}

func TestIsolationAnnouncements(t *testing.T) {
	f := newFixture(t)
	res := f.sam.post("/announcements", url.Values{
		"title": {"Acme maintenance window"}, "body": {"Tonight."}, "kind": {"maintenance"},
		"orgs": {itoa(f.acme)}, "banner_hours": {"4"},
	})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("publish = %d", res.StatusCode)
	}
	if _, body := f.anna.get("/tickets"); !strings.Contains(body, "Acme maintenance window") {
		t.Error("Acme member does not see the banner")
	}
	for _, path := range []string{"/tickets", "/announcements"} {
		if _, body := f.gary.get(path); strings.Contains(body, "Acme maintenance") {
			t.Errorf("Globex customer sees Acme's announcement on %s", path)
		}
	}
	if _, js := f.grace.api("GET", "/api/v1/announcements", nil); len(js["announcements"].([]any)) != 0 {
		t.Error("Globex customer gets Acme's announcement from the API")
	}
	if res := f.alice.post("/announcements", url.Values{"title": {"x"}, "body": {"y"}, "kind": {"info"}}); res.StatusCode != http.StatusForbidden {
		t.Errorf("customer publish = %d, want 403", res.StatusCode)
	}
}

func TestIsolationAIAgentScope(t *testing.T) {
	f := newFixture(t)
	acme := f.alice.createTicket("Acme outage")
	globex := f.gary.createTicket("Globex outage")

	if code, js := f.bot.api("GET", "/api/v1/tickets/"+acme, nil); code != http.StatusOK || js["title"] != "Acme outage" {
		t.Fatalf("bot reading its own org: %d", code)
	}
	if code, _ := f.bot.api("GET", "/api/v1/tickets/"+globex, nil); code != http.StatusNotFound {
		t.Errorf("bot reading another org: %d, want 404", code)
	}
	if _, js := f.bot.api("GET", "/api/v1/tickets?status=all", nil); len(js["tickets"].([]any)) != 1 {
		t.Errorf("bot list: %v", js)
	}
	if code, _ := f.bot.api("GET", "/api/v1/orgs/"+itoa(f.globex)+"/history?q=outage", nil); code != http.StatusNotFound {
		t.Errorf("bot searching another org's history: %d, want 404", code)
	}
	if _, js := f.bot.api("GET", "/api/v1/orgs/"+itoa(f.acme)+"/history?q=outage", nil); len(js["tickets"].([]any)) != 1 {
		t.Errorf("bot history of own org: %v", js)
	}
	if code, _ := f.bot.api("POST", "/api/v1/tickets/"+globex+"/notes", map[string]string{"body": "x"}); code != http.StatusNotFound {
		t.Errorf("bot note on another org: %d, want 404", code)
	}

	// The bot's notes reach staff, never customers.
	if code, _ := f.bot.api("POST", "/api/v1/tickets/"+acme+"/notes", map[string]string{"body": "BOT-FINDING"}); code != http.StatusCreated {
		t.Fatalf("bot note: %d", code)
	}
	if _, body := f.sam.get("/tickets/" + acme); !strings.Contains(body, "BOT-FINDING") || !strings.Contains(body, "Acme bot") {
		t.Error("agent does not see the bot's note")
	}
	if _, body := f.alice.get("/tickets/" + acme); strings.Contains(body, "BOT-FINDING") {
		t.Error("customer sees the bot's note")
	}

	// It can't act like a human.
	if code, _ := f.bot.api("POST", "/api/v1/tickets/"+acme+"/replies", map[string]string{"body": "Hi!"}); code != http.StatusForbidden {
		t.Errorf("bot public reply: %d, want 403", code)
	}
	if code, _ := f.bot.api("POST", "/api/v1/tickets", map[string]any{"title": "x", "description": "y", "type": "question", "priority": "P3"}); code != http.StatusForbidden {
		t.Errorf("bot create ticket: %d, want 403", code)
	}
}

func TestIsolationEvents(t *testing.T) {
	f := newFixture(t)
	f.alice.createTicket("ACME-SECRET-TITLE")
	f.gary.createTicket("GLOBEX-SECRET-TITLE")

	code, js := f.bot.api("GET", "/api/v1/events?after=0", nil)
	if code != http.StatusOK {
		t.Fatalf("events: %d", code)
	}
	evs := js["events"].([]any)
	if len(evs) != 1 {
		t.Fatalf("bot sees %d events, want only Acme's 1", len(evs))
	}
	raw := fmtJSON(js)
	if strings.Contains(raw, "SECRET") || strings.Contains(raw, "Details of") {
		t.Errorf("event payload carries ticket text: %s", raw)
	}
	if code, _ := f.alice.api("GET", "/api/v1/events", nil); code != http.StatusForbidden {
		t.Errorf("customer reading events: %d, want 403", code)
	}
	if _, js := f.ada.api("GET", "/api/v1/events?after=0", nil); len(js["events"].([]any)) != 2 {
		t.Errorf("admin sees %d events, want 2", len(js["events"].([]any)))
	}
}

func TestIsolationWebhookPayloads(t *testing.T) {
	f := newFixture(t)
	got := make(chan string, 10)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- string(b)
	}))
	defer receiver.Close()

	_, err := f.app.Service().CreateWebhook(context.Background(), f.ada.p,
		service.WebhookInput{URL: receiver.URL, OrgIDs: []int64{f.acme}}, true)
	if err != nil {
		t.Fatal(err)
	}
	f.alice.createTicket("ACME-SECRET-TITLE")
	f.gary.createTicket("GLOBEX-SECRET-TITLE")
	if err := f.app.dispatcher.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	close(got)
	var bodies []string
	for b := range got {
		bodies = append(bodies, b)
	}
	if len(bodies) != 1 {
		t.Fatalf("receiver got %d deliveries, want only Acme's 1", len(bodies))
	}
	if strings.Contains(bodies[0], "SECRET") || strings.Contains(bodies[0], "Details of") {
		t.Errorf("webhook payload carries ticket text: %s", bodies[0])
	}
}

func TestIsolationDrafts(t *testing.T) {
	f := newFixture(t)
	ref := f.alice.createTicket("Needs an answer")
	other := f.gary.createTicket("Globex question")

	code, js := f.bot.api("POST", "/api/v1/tickets/"+ref+"/drafts", map[string]string{"body": "DRAFT-TEXT"})
	if code != http.StatusCreated {
		t.Fatalf("propose: %d %v", code, js)
	}
	draftID := int64(js["id"].(float64))
	if code, _ := f.bot.api("POST", "/api/v1/tickets/"+other+"/drafts", map[string]string{"body": "x"}); code != http.StatusNotFound {
		t.Errorf("draft on another org: %d, want 404", code)
	}
	if code, _ := f.bot.api("POST", "/api/v1/tickets/"+ref+"/triage", map[string]string{"priority": "P1", "summary": "TRIAGE-TEXT"}); code != http.StatusCreated {
		t.Errorf("triage: %d", code)
	}

	// Customers see neither the draft nor the triage, anywhere.
	for _, c := range []*client{f.alice, f.anna} {
		if _, body := c.get("/tickets/" + ref); strings.Contains(body, "DRAFT-TEXT") || strings.Contains(body, "TRIAGE-TEXT") {
			t.Errorf("%s sees AI proposals in the UI", c.user.Email)
		}
		if _, js := c.api("GET", "/api/v1/tickets/"+ref, nil); strings.Contains(fmtJSON(js), "DRAFT-TEXT") {
			t.Errorf("%s sees the draft through the API", c.user.Email)
		}
		if code, _ := c.api("GET", "/api/v1/tickets/"+ref+"/drafts", nil); code != http.StatusForbidden {
			t.Errorf("%s listing drafts: %d, want 403", c.user.Email, code)
		}
		if code, _ := c.get("/drafts"); code != http.StatusNotFound {
			t.Errorf("%s on the drafts page: %d, want 404", c.user.Email, code)
		}
	}

	// No API route approves a draft. Only a human in the UI can.
	for _, path := range []string{"/api/v1/drafts/" + itoa(draftID) + "/approve", "/api/v1/tickets/" + ref + "/drafts/" + itoa(draftID) + "/approve"} {
		if code, _ := f.bot.api("POST", path, map[string]string{"body": "x"}); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
			t.Errorf("API approve route %s answered %d", path, code)
		}
	}
	if res := f.alice.post("/drafts/"+itoa(draftID)+"/approve", url.Values{"body": {"x"}}); res.StatusCode != http.StatusForbidden {
		t.Errorf("customer approving: %d, want 403", res.StatusCode)
	}

	if _, body := f.sam.get("/tickets/" + ref); !strings.Contains(body, "DRAFT-TEXT") || !strings.Contains(body, "TRIAGE-TEXT") {
		t.Fatal("agent does not see the draft and triage")
	}
	res := f.sam.post("/drafts/"+itoa(draftID)+"/approve", url.Values{"body": {"APPROVED-TEXT"}, "back": {"/tickets/" + ref}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("approve: %d", res.StatusCode)
	}
	_, body := f.alice.get("/tickets/" + ref)
	if !strings.Contains(body, "APPROVED-TEXT") || !strings.Contains(body, "Prepared with AI assistance, reviewed by Sam Support") {
		t.Error("approved reply missing or unlabelled for the customer")
	}
	if strings.Contains(body, "DRAFT-TEXT") {
		t.Error("customer sees the original draft text")
	}
}

func TestIsolationMCP(t *testing.T) {
	f := newFixture(t)
	globex := f.gary.createTicket("GLOBEX-MCP-SECRET")
	f.alice.createTicket("Acme via MCP")

	for _, c := range []*client{f.alice, f.anna, f.bot} {
		res := c.tool("get_ticket", map[string]any{"ref": globex})
		if res["isError"] != true || strings.Contains(fmtJSON(res), "GLOBEX-MCP-SECRET") {
			t.Errorf("%s reads a Globex ticket through MCP", c.p.Name)
		}
	}
	list := f.alice.tool("list_tickets", map[string]any{"status": "all", "query": "secret"})
	if strings.Contains(fmtJSON(list), "GLOBEX") {
		t.Error("MCP search leaks another org's ticket")
	}
	if res := f.alice.tool("add_reply", map[string]any{"ref": globex, "body": "x"}); res["isError"] != true {
		t.Error("customer replied to another org's ticket through MCP")
	}
	if res := f.bot.tool("search_org_history", map[string]any{"org_id": f.globex, "query": "secret"}); res["isError"] != true {
		t.Error("AI agent searched another org's history through MCP")
	}
	if res := f.bot.tool("propose_reply", map[string]any{"ref": globex, "body": "x"}); res["isError"] != true {
		t.Error("AI agent drafted on another org's ticket through MCP")
	}
}

// AI retrieval: an answer for one org may use only that org's tickets,
// approved library entries and the knowledge sources.
func TestIsolationAIRetrieval(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	svc := f.app.Service()
	resolve := func(ref string) {
		if err := svc.UpdateTicket(ctx, f.sam.p, ref, service.TicketUpdate{Status: "resolved"}); err != nil {
			t.Fatal(err)
		}
	}
	globex := f.gary.createTicket("GLOBEX-LIB-SECRET")
	resolve(globex)
	acme := f.alice.createTicket("Acme cache fix")
	resolve(acme)

	// The Acme bot cannot draft a library entry from a Globex ticket.
	if res := f.bot.tool("propose_solution", map[string]any{"ref": globex, "problem": "p", "solution": "s"}); res["isError"] != true {
		t.Error("AI agent proposed a library entry from another org's ticket")
	}
	if code, _ := f.bot.api("POST", "/api/v1/tickets/"+globex+"/solutions", map[string]any{"problem": "p", "solution": "s"}); code != http.StatusNotFound {
		t.Errorf("REST propose on another org's ticket: %d", code)
	}

	res := f.bot.tool("propose_solution", map[string]any{"ref": acme, "problem": "Stale cache", "solution": "Flush the cache."})
	if res["isError"] == true {
		t.Fatalf("propose_solution: %s", fmtJSON(res))
	}
	sa, token, err := svc.CreateServiceAccount(ctx, f.ada.p, service.ServiceAccountInput{Name: "Globex bot", OrgIDs: []int64{f.globex}})
	if err != nil {
		t.Fatal(err)
	}
	globexBot := &client{t: t, base: f.srv.URL, http: &http.Client{}, token: token, p: sa.Principal()}

	// Until a human approves it, the entry reaches no one.
	if got := fmtJSON(globexBot.tool("search_knowledge", map[string]any{"query": "cache"})); strings.Contains(got, "Flush") {
		t.Error("an unapproved library entry crossed orgs")
	}
	proposed, _ := svc.ListSolutions(ctx, f.sam.p, "proposed")
	if len(proposed) != 1 {
		t.Fatalf("proposed = %+v", proposed)
	}
	r := f.sam.post(fmt.Sprintf("/solutions/%d/approve", proposed[0].ID), url.Values{
		"problem": {"Stale cache"}, "solution": {"Flush the cache."},
	})
	if r.StatusCode != http.StatusSeeOther {
		t.Fatalf("approve: %d", r.StatusCode)
	}

	// Approved, it crosses orgs, without a link back to Acme's ticket.
	got := fmtJSON(globexBot.tool("search_knowledge", map[string]any{"query": "cache"}))
	if !strings.Contains(got, "Flush") || strings.Contains(got, acme) {
		t.Errorf("globex search_knowledge = %s", got)
	}
	if code, body := globexBot.api("GET", "/api/v1/knowledge?q=cache", nil); code != http.StatusOK || strings.Contains(fmtJSON(body), acme) {
		t.Errorf("REST knowledge: %d %s", code, fmtJSON(body))
	}

	// Customers have no route to the library or the knowledge search.
	for _, c := range []*client{f.alice, f.gary} {
		if code, _ := c.get("/solutions"); code != http.StatusNotFound {
			t.Errorf("%s opens the solutions page: %d", c.p.Name, code)
		}
		if code, _ := c.api("GET", "/api/v1/knowledge?q=cache", nil); code == http.StatusOK {
			t.Errorf("%s searches knowledge", c.p.Name)
		}
	}
}

// mailbox records notifications instead of sending them.
type mailbox struct{ sent []mail.Message }

func (m *mailbox) Send(ctx context.Context, msg mail.Message) error {
	m.sent = append(m.sent, msg)
	return nil
}

// Emails: each message goes to one person, and only about their own org.
func TestIsolationEmail(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	box := &mailbox{}
	n := &mail.Notifier{Store: f.store, Sender: box, BaseURL: f.srv.URL, Brand: "Support"}
	if err := n.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}

	acme := f.alice.createTicket("Acme mail")
	globex := f.gary.createTicket("GLOBEX-MAIL-SECRET")
	for _, ref := range []string{acme, globex} {
		if code, _ := f.sam.api("POST", "/api/v1/tickets/"+ref+"/replies", map[string]any{"body": "Reply on " + ref}); code != http.StatusCreated {
			t.Fatalf("agent reply on %s: %d", ref, code)
		}
	}
	if code, _ := f.sam.api("POST", "/api/v1/tickets/"+acme+"/notes", map[string]any{"body": "NOTE-SECRET"}); code != http.StatusCreated {
		t.Fatalf("note: %d", code)
	}
	if err := n.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, m := range box.sent {
		body := m.Subject + m.Body
		if strings.Contains(body, "NOTE-SECRET") {
			t.Error("an internal note was emailed")
		}
		if m.To.Email != "gary@example.com" && strings.Contains(body, "GLOBEX") {
			t.Errorf("%s got a Globex ticket by email", m.To.Email)
		}
	}
	if len(box.sent) != 2 {
		t.Errorf("want one mail per requester, got %d", len(box.sent))
	}
}
