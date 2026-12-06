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

package mail

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

var ctx = context.Background()

// outbox records what would have been sent.
type outbox struct {
	sent []Message
	fail bool
}

func (o *outbox) Send(ctx context.Context, m Message) error {
	if o.fail {
		return errors.New("smtp down")
	}
	o.sent = append(o.sent, m)
	return nil
}

func (o *outbox) to(email string) []Message {
	var out []Message
	for _, m := range o.sent {
		if m.To.Email == email {
			out = append(out, m)
		}
	}
	return out
}

func setup(t *testing.T) (*service.Service, testdb.Seed, *Notifier, *outbox) {
	st, seed := testdb.Seeded(t)
	svc := service.New(st)
	box := &outbox{}
	n := &Notifier{Store: st, Sender: box, BaseURL: "https://support.example.com", Brand: "Support"}
	if err := n.RunOnce(ctx); err != nil { // sets the cursor
		t.Fatal(err)
	}
	return svc, seed, n, box
}

func ticket(t *testing.T, svc *service.Service, p store.Principal) store.Ticket {
	t.Helper()
	tk, err := svc.CreateTicket(ctx, p, service.TicketInput{
		Title: "Checkout fails", Description: "It does not work.", Type: "incident", Priority: "P2", Source: "ui",
	})
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func run(t *testing.T, n *Notifier) {
	t.Helper()
	if err := n.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestRepliesAndStatusGoToTheRequesterOnly(t *testing.T) {
	svc, seed, n, box := setup(t)
	tk := ticket(t, svc, seed.Alice)

	// The customer's own reply and an internal note send nothing.
	if _, err := svc.Reply(ctx, seed.Alice, tk.Ref, "More detail."); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddNote(ctx, seed.Sam, tk.Ref, "INTERNAL-ONLY guess"); err != nil {
		t.Fatal(err)
	}
	run(t, n)
	if len(box.sent) != 0 {
		t.Fatalf("sent %+v", box.sent)
	}

	if _, err := svc.Reply(ctx, seed.Sam, tk.Ref, "We are on it."); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateTicket(ctx, seed.Sam, tk.Ref, service.TicketUpdate{Status: "resolved"}); err != nil {
		t.Fatal(err)
	}
	run(t, n)
	if len(box.sent) != 2 || len(box.to("alice@example.com")) != 2 {
		t.Fatalf("sent %+v", box.sent)
	}
	reply := box.sent[0]
	if reply.Subject != "[ACME-1] New reply: Checkout fails" || !strings.Contains(reply.Body, "We are on it.") ||
		!strings.Contains(reply.Body, "https://support.example.com/tickets/ACME-1") {
		t.Errorf("reply mail = %+v", reply)
	}
	if !strings.Contains(box.sent[1].Subject, "Ticket resolved") {
		t.Errorf("status mail = %+v", box.sent[1])
	}
	for _, m := range box.sent {
		if strings.Contains(m.Body, "INTERNAL-ONLY") {
			t.Error("an internal note was emailed")
		}
	}
}

func TestNoMailAfterLeavingTheOrg(t *testing.T) {
	svc, seed, n, box := setup(t)
	tk := ticket(t, svc, seed.Alice)
	if err := svc.RemoveMember(ctx, seed.Ada, seed.Acme, seed.Alice.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reply(ctx, seed.Sam, tk.Ref, "Hello?"); err != nil {
		t.Fatal(err)
	}
	run(t, n)
	if len(box.sent) != 0 {
		t.Errorf("a former member got %+v", box.sent)
	}
}

func TestDraftsNotifyTheAssigneeNotTheCustomer(t *testing.T) {
	svc, seed, n, box := setup(t)
	tk := ticket(t, svc, seed.Alice)
	sa, _, err := svc.CreateServiceAccount(ctx, seed.Ada, service.ServiceAccountInput{Name: "Bot", OrgIDs: []int64{seed.Acme}})
	if err != nil {
		t.Fatal(err)
	}
	bot := sa.Principal()

	// Unassigned: nobody is mailed; the draft waits on the Drafts page.
	if _, err := svc.ProposeDraft(ctx, bot, tk.Ref, "DRAFT-TEXT one"); err != nil {
		t.Fatal(err)
	}
	run(t, n)
	if len(box.sent) != 0 {
		t.Fatalf("sent %+v", box.sent)
	}

	if err := svc.UpdateTicket(ctx, seed.Sam, tk.Ref, service.TicketUpdate{AssigneeID: &seed.Sam.UserID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ProposeDraft(ctx, bot, tk.Ref, "DRAFT-TEXT two"); err != nil {
		t.Fatal(err)
	}
	run(t, n)
	if len(box.sent) != 1 || box.sent[0].To.Email != "sam@example.com" || !strings.Contains(box.sent[0].Subject, "AI draft to review") {
		t.Fatalf("sent %+v", box.sent)
	}
	if strings.Contains(box.sent[0].Body, "DRAFT-TEXT") {
		t.Error("draft text left the portal by email")
	}
}

func TestAnnouncementsReachOnlyTheirOrgs(t *testing.T) {
	svc, seed, n, box := setup(t)
	publish := func(email bool, orgs ...int64) {
		_, err := svc.PublishAnnouncement(ctx, seed.Sam, service.AnnouncementInput{
			Title: "Maintenance", Body: "Tonight 22:00 UTC.", Kind: "maintenance", OrgIDs: orgs, Email: email,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	publish(false)
	publish(true, seed.Acme)
	run(t, n)
	if len(box.sent) != 2 || len(box.to("alice@example.com")) != 1 || len(box.to("anna@example.com")) != 1 {
		t.Fatalf("sent %+v", box.sent)
	}
	if len(box.to("gary@example.com")) != 0 {
		t.Error("Globex got Acme's announcement")
	}

	box.sent = nil
	publish(true)
	run(t, n)
	if len(box.sent) != 3 || len(box.to("sam@example.com")) != 0 {
		t.Errorf("announcement for all: %+v", box.sent)
	}
}

func TestRetriesThenGivesUp(t *testing.T) {
	svc, seed, n, box := setup(t)
	tk := ticket(t, svc, seed.Alice)
	if _, err := svc.Reply(ctx, seed.Sam, tk.Ref, "Hi"); err != nil {
		t.Fatal(err)
	}
	box.fail = true
	for i := 1; i < maxTries; i++ {
		if err := n.RunOnce(ctx); err == nil {
			t.Fatalf("try %d: want an error", i)
		}
	}
	if err := n.RunOnce(ctx); err != nil {
		t.Fatalf("last try should move on: %v", err)
	}
	box.fail = false
	run(t, n)
	if len(box.sent) != 0 {
		t.Error("a dropped message was sent later")
	}
}

func TestFooterCarriesBrandAndSupportEmail(t *testing.T) {
	svc, seed, n, box := setup(t)
	n.Brand = "Acme Help"
	n.SupportEmail = "help@example.com"
	tk := ticket(t, svc, seed.Alice)
	if _, err := svc.Reply(ctx, seed.Sam, tk.Ref, "We are on it."); err != nil {
		t.Fatal(err)
	}
	run(t, n)
	if len(box.sent) != 1 {
		t.Fatalf("sent %+v", box.sent)
	}
	body := box.sent[0].Body
	if !strings.Contains(body, "\n--\nAcme Help\n") || !strings.Contains(body, "Need help? Email help@example.com.") {
		t.Errorf("footer missing brand or support email:\n%s", body)
	}
}
