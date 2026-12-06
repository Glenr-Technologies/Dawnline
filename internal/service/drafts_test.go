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
	"errors"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

// withBot returns a service, the seed and an AI agent scoped to Acme.
func withBot(t *testing.T) (*service.Service, testdb.Seed, store.Principal) {
	svc, seed := newService(t)
	sa, _, err := svc.CreateServiceAccount(ctx, seed.Ada, service.ServiceAccountInput{Name: "Acme bot", OrgIDs: []int64{seed.Acme}})
	if err != nil {
		t.Fatal(err)
	}
	return svc, seed, sa.Principal()
}

func TestDraftApprovalPublishesWithLabel(t *testing.T) {
	svc, seed, bot := withBot(t)
	tk := mustCreate(t, svc, seed.Alice, question("How do I reset my key?"))

	d, err := svc.ProposeDraft(ctx, bot, tk.Ref, "Go to Settings > Keys.")
	if err != nil {
		t.Fatal(err)
	}
	// The customer sees nothing yet.
	if v, _ := svc.GetTicket(ctx, seed.Alice, tk.Ref); len(v.Comments) != 0 {
		t.Fatal("customer sees an unapproved draft")
	}
	if _, err := svc.TicketDrafts(ctx, seed.Alice, tk.Ref); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("customer listing drafts: %v", err)
	}

	c, err := svc.ApproveDraft(ctx, seed.Sam, d.ID, "Go to Settings > API keys and press Reset.")
	if err != nil {
		t.Fatal(err)
	}
	if c.Kind != "public" || c.ReviewedBy != "Sam Support" || c.AuthorName != "Sam Support" {
		t.Errorf("published comment = %+v", c)
	}
	v, _ := svc.GetTicket(ctx, seed.Alice, tk.Ref)
	if len(v.Comments) != 1 || v.Ticket.Status != "open" {
		t.Errorf("customer sees %d comments, status %s", len(v.Comments), v.Ticket.Status)
	}
	drafts, _ := svc.TicketDrafts(ctx, seed.Sam, tk.Ref)
	if got := drafts[0]; got.Status != "approved" || !got.Edited() || got.Body != "Go to Settings > Keys." {
		t.Errorf("draft record = %+v", got)
	}

	var inv *service.InvalidError
	if _, err := svc.ApproveDraft(ctx, seed.Sam, d.ID, "again"); !errors.As(err, &inv) {
		t.Errorf("approving twice: %v", err)
	}
}

func TestOnlyHumansApproveAndOnlyBotsPropose(t *testing.T) {
	svc, seed, bot := withBot(t)
	tk := mustCreate(t, svc, seed.Alice, question("x"))
	d, _ := svc.ProposeDraft(ctx, bot, tk.Ref, "Answer")

	for name, p := range map[string]store.Principal{"customer": seed.Alice, "bot": bot} {
		if _, err := svc.ApproveDraft(ctx, p, d.ID, "Answer"); !errors.Is(err, service.ErrForbidden) {
			t.Errorf("%s approving: %v", name, err)
		}
	}
	if _, err := svc.ProposeDraft(ctx, seed.Sam, tk.Ref, "x"); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("human proposing: %v", err)
	}
}

func TestRejectAndSupersede(t *testing.T) {
	svc, seed, bot := withBot(t)
	tk := mustCreate(t, svc, seed.Alice, question("x"))
	first, _ := svc.ProposeDraft(ctx, bot, tk.Ref, "First try")
	second, _ := svc.ProposeDraft(ctx, bot, tk.Ref, "Second try")

	var inv *service.InvalidError
	if err := svc.RejectDraft(ctx, seed.Sam, second.ID, " "); !errors.As(err, &inv) {
		t.Errorf("reject without reason: %v", err)
	}
	if err := svc.RejectDraft(ctx, seed.Sam, second.ID, "Ask for the logs first."); err != nil {
		t.Fatal(err)
	}
	drafts, _ := svc.TicketDrafts(ctx, bot, tk.Ref)
	if drafts[0].ID != first.ID || drafts[0].Status != "superseded" || drafts[1].Reason != "Ask for the logs first." {
		t.Errorf("drafts = %+v", drafts)
	}
	pending, _ := svc.PendingDrafts(ctx, seed.Sam)
	if len(pending) != 0 {
		t.Errorf("%d drafts still pending", len(pending))
	}
	events, _ := svc.EventsAfter(ctx, bot, 0, 0)
	var rejected bool
	for _, e := range events {
		rejected = rejected || e.Type == "draft.rejected"
	}
	if !rejected {
		t.Error("no draft.rejected event for the agent")
	}
}

func TestTriageApplyAndDismiss(t *testing.T) {
	svc, seed, bot := withBot(t)
	tk := mustCreate(t, svc, seed.Alice, question("Site is down"))

	tr, err := svc.SuggestTriage(ctx, bot, tk.Ref, service.TriageInput{Priority: "p1", Type: "Incident", Summary: "Outage."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyTriage(ctx, bot, tr.ID); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("bot applying its own triage: %v", err)
	}
	if _, err := svc.ApplyTriage(ctx, seed.Sam, tr.ID); err != nil {
		t.Fatal(err)
	}
	v, _ := svc.GetTicket(ctx, seed.Sam, tk.Ref)
	if v.Ticket.Priority != "P1" || v.Ticket.Type != "incident" {
		t.Errorf("ticket after apply = %s %s", v.Ticket.Priority, v.Ticket.Type)
	}

	tr2, _ := svc.SuggestTriage(ctx, bot, tk.Ref, service.TriageInput{Priority: "P4"})
	if _, err := svc.DismissTriage(ctx, seed.Sam, tr2.ID); err != nil {
		t.Fatal(err)
	}
	if v, _ := svc.GetTicket(ctx, seed.Sam, tk.Ref); v.Ticket.Priority != "P1" {
		t.Error("dismissed suggestion was applied")
	}
	if pending, _ := svc.PendingTriage(ctx, seed.Sam, tk.Ref); len(pending) != 0 {
		t.Errorf("%d suggestions still pending", len(pending))
	}
}

func TestAutoSendCannotBeTurnedOn(t *testing.T) {
	st, seed := testdb.Seeded(t)
	err := st.Tx(ctx, store.System(), func(tx *store.Tx) error {
		return tx.EnableAutoSendForTest(ctx, seed.Acme)
	})
	if err == nil {
		t.Fatal("auto-send was enabled; v1 must keep it off")
	}
}
