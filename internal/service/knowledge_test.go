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

package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

func fakeFetch(ctx context.Context, kind, location string) ([]store.Document, error) {
	if strings.Contains(location, "broken") {
		return nil, errors.New("GET failed: 500")
	}
	return []store.Document{{URL: location, Title: "Rotating API keys", Content: "To rotate an API key, open Settings and press Rotate."}}, nil
}

func TestKnowledgeSources(t *testing.T) {
	svc, seed, bot := withBot(t)

	if _, err := svc.CreateKnowledgeSource(ctx, seed.Sam, "sitemap", "https://docs.example.com/sitemap.xml"); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("agent adding a source: %v", err)
	}
	var inv *service.InvalidError
	for _, bad := range []struct{ kind, loc string }{
		{"sitemap", "ftp://docs.example.com"},
		{"sitemap", "https://a.example.com https://b.example.com"},
		{"git", "https://docs.example.com"},
		{"urls", ""},
	} {
		if _, err := svc.CreateKnowledgeSource(ctx, seed.Ada, bad.kind, bad.loc); !errors.As(err, &inv) {
			t.Errorf("%s %q: %v", bad.kind, bad.loc, err)
		}
	}
	good, err := svc.CreateKnowledgeSource(ctx, seed.Ada, "urls", "https://docs.example.com/keys\nhttps://docs.example.com/faq")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateKnowledgeSource(ctx, seed.Ada, "sitemap", "https://broken.example.com/sitemap.xml"); err != nil {
		t.Fatal(err)
	}

	if err := svc.RefreshKnowledge(ctx, fakeFetch); err != nil {
		t.Fatal(err)
	}
	sources, _ := svc.ListKnowledgeSources(ctx, seed.Ada)
	if len(sources) != 2 || sources[0].Documents != 1 || sources[1].LastError == "" {
		t.Fatalf("sources = %+v", sources)
	}

	// Staff and AI agents search the docs. Customers cannot.
	k, err := svc.SearchKnowledge(ctx, bot, "rotate key")
	if err != nil || len(k.Documents) != 1 {
		t.Fatalf("bot search = %+v, %v", k, err)
	}
	if _, err := svc.SearchKnowledge(ctx, seed.Alice, "rotate"); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("customer search: %v", err)
	}

	if err := svc.DeleteKnowledgeSource(ctx, seed.Ada, good.ID); err != nil {
		t.Fatal(err)
	}
	if k, _ := svc.SearchKnowledge(ctx, bot, "rotate"); len(k.Documents) != 0 {
		t.Error("documents survive their source")
	}
}

// resolved creates an Acme ticket and resolves it.
func resolved(t *testing.T, svc *service.Service, p store.Principal, agent store.Principal, title string) store.Ticket {
	t.Helper()
	tk := mustCreate(t, svc, p, question(title))
	if err := svc.UpdateTicket(ctx, agent, tk.Ref, service.TicketUpdate{Status: "resolved"}); err != nil {
		t.Fatal(err)
	}
	return tk
}

func TestSolutionsLibrary(t *testing.T) {
	svc, seed, bot := withBot(t)
	open := mustCreate(t, svc, seed.Alice, question("Still broken"))
	if _, err := svc.ProposeSolution(ctx, bot, open.Ref, "p", "s"); err == nil {
		t.Error("an open ticket fed the library")
	}

	tk := resolved(t, svc, seed.Alice, seed.Sam, "Webhook signature fails")
	id, err := svc.ProposeSolution(ctx, bot, tk.Ref,
		"Alice at Acme Test saw signature errors from 10.1.2.3.",
		"Use the raw body. Mail alice@example.com if it persists.")
	if err != nil {
		t.Fatal(err)
	}

	// The redaction pass ran before anything was stored.
	proposed, _ := svc.ListSolutions(ctx, seed.Sam, "proposed")
	if len(proposed) != 1 {
		t.Fatalf("proposed = %+v", proposed)
	}
	got := proposed[0].Problem + " " + proposed[0].Solution
	for _, leak := range []string{"Alice", "Acme", "10.1.2.3", "example.com"} {
		if strings.Contains(got, leak) {
			t.Errorf("entry still holds %q: %s", leak, got)
		}
	}

	// Proposed entries help nobody until a human approves them.
	if k, _ := svc.SearchKnowledge(ctx, bot, "signature"); len(k.Solutions) != 0 {
		t.Error("a proposed entry is searchable")
	}
	if err := svc.ApproveSolution(ctx, bot, id, "x", "y"); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("bot approving: %v", err)
	}
	if err := svc.ApproveSolution(ctx, seed.Sam, id, "Webhook signature check fails.", "Verify the raw request body."); err != nil {
		t.Fatal(err)
	}

	// An agent scoped to Globex can use it, but cannot see where it came from.
	globexBot, _, err := svc.CreateServiceAccount(ctx, seed.Ada, service.ServiceAccountInput{Name: "Globex bot", OrgIDs: []int64{seed.Globex}})
	if err != nil {
		t.Fatal(err)
	}
	k, err := svc.SearchKnowledge(ctx, globexBot.Principal(), "signature")
	if err != nil || len(k.Solutions) != 1 {
		t.Fatalf("globex search = %+v, %v", k, err)
	}
	if k.Solutions[0].SourceTicket != "" {
		t.Error("an AI agent sees the source ticket of a library entry")
	}
	k, _ = svc.SearchKnowledge(ctx, seed.Sam, "signature")
	if k.Solutions[0].SourceTicket != tk.Ref {
		t.Error("a human agent should see the source ticket")
	}

	if err := svc.RejectSolution(ctx, seed.Sam, id); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("rejecting a decided entry: %v", err)
	}
}

func TestAssistantAccount(t *testing.T) {
	svc, seed := newService(t)
	a, err := svc.AssistantAccount(ctx)
	if err != nil || !a.Builtin || !a.AllOrgs {
		t.Fatalf("account = %+v, %v", a, err)
	}
	b, _ := svc.AssistantAccount(ctx)
	if b.ID != a.ID {
		t.Error("a second built-in account was created")
	}
	// An admin can switch it off, and it stays off.
	if err := svc.DisableServiceAccount(ctx, seed.Ada, a.ID); err != nil {
		t.Fatal(err)
	}
	if c, _ := svc.AssistantAccount(ctx); c.ID != a.ID || c.DisabledAt == nil {
		t.Errorf("after disabling: %+v", c)
	}
}
