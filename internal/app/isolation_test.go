// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package app

// The isolation suite. Each test here guards one rule from SPEC §13.
// Never weaken one to make a change pass.

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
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
