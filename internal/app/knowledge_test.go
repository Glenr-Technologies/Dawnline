// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestKnowledgeAdminPage(t *testing.T) {
	f := newFixture(t)

	if code, _ := f.sam.get("/admin/knowledge"); code != http.StatusNotFound {
		t.Errorf("agent opens the knowledge page: %d", code)
	}
	res := f.ada.post("/admin/knowledge", url.Values{"kind": {"sitemap"}, "location": {"https://docs.example.com/sitemap.xml"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("add source: %d", res.StatusCode)
	}
	// Adding a source asks the knowledge job to fetch now.
	select {
	case <-f.app.refresh:
	default:
		t.Error("no refresh was queued")
	}

	code, body := f.ada.get("/admin/knowledge")
	if code != http.StatusOK || !strings.Contains(body, "docs.example.com/sitemap.xml") {
		t.Errorf("knowledge page: %d", code)
	}
	if !strings.Contains(body, "Auto-send is off") {
		t.Error("the page should say auto-send is off")
	}
}
