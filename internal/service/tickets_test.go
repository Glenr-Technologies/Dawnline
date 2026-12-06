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
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

var ctx = context.Background()

func newService(t *testing.T) (*service.Service, testdb.Seed) {
	st, seed := testdb.Seeded(t)
	return service.New(st), seed
}

func question(title string) service.TicketInput {
	return service.TicketInput{Title: title, Description: "It does not work.", Type: "question", Priority: "P3", Source: "ui"}
}

func mustCreate(t *testing.T, svc *service.Service, p store.Principal, in service.TicketInput) store.Ticket {
	t.Helper()
	tk, err := svc.CreateTicket(ctx, p, in)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

func status(t *testing.T, svc *service.Service, p store.Principal, ref string) string {
	t.Helper()
	v, err := svc.GetTicket(ctx, p, ref)
	if err != nil {
		t.Fatal(err)
	}
	return v.Ticket.Status
}

func TestEachOrgNumbersItsOwnTickets(t *testing.T) {
	svc, seed := newService(t)
	a1 := mustCreate(t, svc, seed.Alice, question("a1"))
	g1 := mustCreate(t, svc, seed.Gary, question("g1"))
	a2 := mustCreate(t, svc, seed.Anna, question("a2"))
	if a1.Ref != "ACME-1" || a2.Ref != "ACME-2" || g1.Ref != "GLOBEX-1" {
		t.Errorf("refs = %s, %s, %s; want ACME-1, ACME-2, GLOBEX-1", a1.Ref, a2.Ref, g1.Ref)
	}
	// References are not case sensitive.
	if v, err := svc.GetTicket(ctx, seed.Alice, "acme-2"); err != nil || v.Ticket.ID != a2.ID {
		t.Errorf("GetTicket(acme-2) = %+v, %v", v.Ticket, err)
	}
	for _, ref := range []string{"", "2", "ACME", "ACME-", "ACME-x", "ACME-0", "ACME--2", "OTHER-1"} {
		if _, err := svc.GetTicket(ctx, seed.Alice, ref); !errors.Is(err, service.ErrNotFound) {
			t.Errorf("GetTicket(%q) err = %v, want not found", ref, err)
		}
	}
}

func TestTicketNumbersHaveNoGaps(t *testing.T) {
	svc, seed := newService(t)
	// A ticket that fails after it got its number gives the number back.
	failed := errors.New("rolled back")
	err := svc.Store().Tx(ctx, seed.Alice, func(tx *store.Tx) error {
		if _, err := tx.CreateTicket(ctx, store.NewTicket{OrgID: seed.Acme, Title: "x", Description: "x",
			Type: "question", Priority: "P3", RequesterID: seed.Alice.UserID, Source: "ui"}); err != nil {
			return err
		}
		return failed
	})
	if !errors.Is(err, failed) {
		t.Fatal(err)
	}
	if tk := mustCreate(t, svc, seed.Alice, question("x")); tk.Ref != "ACME-1" {
		t.Errorf("after a rollback ref = %s, want ACME-1", tk.Ref)
	}

	// Tickets opened at the same time still get distinct, consecutive numbers.
	const n = 20
	refs := make(chan string, n)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			tk, err := svc.CreateTicket(ctx, seed.Alice, question("busy"))
			if err != nil {
				t.Error(err)
			}
			refs <- tk.Ref
		})
	}
	wg.Wait()
	close(refs)
	seen := map[string]bool{}
	for ref := range refs {
		seen[ref] = true
	}
	for i := 2; i <= n+1; i++ {
		if ref := fmt.Sprintf("ACME-%d", i); !seen[ref] {
			t.Errorf("missing %s; got %v", ref, seen)
		}
	}
}

func TestSearchFindsATicketByRef(t *testing.T) {
	svc, seed := newService(t)
	mustCreate(t, svc, seed.Alice, question("first"))
	second := mustCreate(t, svc, seed.Alice, question("second"))
	got, err := svc.ListTickets(ctx, seed.Sam, store.TicketFilter{Query: "acme-2"})
	if err != nil || len(got) != 1 || got[0].ID != second.ID {
		t.Errorf("search acme-2 = %v, %v", refs(got), err)
	}
	// A customer searching for another org's ref finds nothing.
	if got, _ := svc.ListTickets(ctx, seed.Gary, store.TicketFilter{Query: "ACME-2"}); len(got) != 0 {
		t.Errorf("Gary found %v", refs(got))
	}
}

func TestCreateTicketDefaultsToTheOnlyOrg(t *testing.T) {
	svc, seed := newService(t)
	tk := mustCreate(t, svc, seed.Alice, question("Login fails"))
	if tk.OrgID != seed.Acme || tk.Status != "new" || tk.RequesterID != seed.Alice.UserID {
		t.Errorf("ticket = %+v", tk)
	}
}

func TestCreateTicketValidates(t *testing.T) {
	svc, seed := newService(t)
	bad := []service.TicketInput{
		{Description: "d", Type: "question", Priority: "P3", Source: "ui"},
		{Title: "t", Type: "question", Priority: "P3", Source: "ui"},
		{Title: "t", Description: "d", Type: "rant", Priority: "P3", Source: "ui"},
		{Title: "t", Description: "d", Type: "question", Priority: "P0", Source: "ui"},
	}
	for _, in := range bad {
		var inv *service.InvalidError
		if _, err := svc.CreateTicket(ctx, seed.Alice, in); !errors.As(err, &inv) {
			t.Errorf("CreateTicket(%+v) err = %v, want InvalidError", in, err)
		}
	}
	// An agent works across orgs, so must name one.
	var inv *service.InvalidError
	if _, err := svc.CreateTicket(ctx, seed.Sam, question("x")); !errors.As(err, &inv) {
		t.Errorf("agent without org err = %v", err)
	}
}

func TestCustomerCannotCreateInAnotherOrg(t *testing.T) {
	svc, seed := newService(t)
	in := question("x")
	in.OrgID = seed.Globex
	if _, err := svc.CreateTicket(ctx, seed.Alice, in); !errors.Is(err, service.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestReplyMovesStatus(t *testing.T) {
	svc, seed := newService(t)
	tk := mustCreate(t, svc, seed.Alice, question("x"))

	// An agent reply on a new ticket opens it.
	if _, err := svc.Reply(ctx, seed.Sam, tk.Ref, "Looking."); err != nil {
		t.Fatal(err)
	}
	if got := status(t, svc, seed.Alice, tk.Ref); got != "open" {
		t.Fatalf("after agent reply status = %s, want open", got)
	}

	// Anna is in the same org, so she sees and can reply to Alice's ticket.
	if _, err := svc.Reply(ctx, seed.Anna, tk.Ref, "Same here."); err != nil {
		t.Fatalf("org member reply: %v", err)
	}
}

func TestCustomerReplyReopensResolved(t *testing.T) {
	svc, seed := newService(t)
	st := svc.Store()
	tk := mustCreate(t, svc, seed.Alice, question("x"))
	for _, from := range []string{"waiting", "resolved"} {
		st.Tx(ctx, seed.Sam, func(tx *store.Tx) error { return tx.SetTicketStatus(ctx, tk.ID, from) })
		if _, err := svc.Reply(ctx, seed.Alice, tk.Ref, "Still broken."); err != nil {
			t.Fatal(err)
		}
		if got := status(t, svc, seed.Alice, tk.Ref); got != "open" {
			t.Errorf("customer reply on %s: status = %s, want open", from, got)
		}
	}
}

func TestReopenAndClosed(t *testing.T) {
	svc, seed := newService(t)
	st := svc.Store()
	tk := mustCreate(t, svc, seed.Alice, question("x"))

	var inv *service.InvalidError
	if err := svc.Reopen(ctx, seed.Alice, tk.Ref); !errors.As(err, &inv) {
		t.Errorf("reopen of a new ticket err = %v", err)
	}
	st.Tx(ctx, seed.Sam, func(tx *store.Tx) error { return tx.SetTicketStatus(ctx, tk.ID, "resolved") })
	if err := svc.Reopen(ctx, seed.Alice, tk.Ref); err != nil {
		t.Fatal(err)
	}

	st.Tx(ctx, seed.Sam, func(tx *store.Tx) error { return tx.SetTicketStatus(ctx, tk.ID, "closed") })
	if _, err := svc.Reply(ctx, seed.Alice, tk.Ref, "hi"); !errors.As(err, &inv) {
		t.Errorf("reply on closed err = %v, want InvalidError", err)
	}

	in := question("Follow-up")
	in.FollowUpOf = tk.Ref
	follow := mustCreate(t, svc, seed.Alice, in)
	if follow.FollowUpOf != tk.Ref {
		t.Errorf("follow-up links to %q, want %s", follow.FollowUpOf, tk.Ref)
	}
}

func TestFollowUpOfAnotherOrgsTicketIsHidden(t *testing.T) {
	svc, seed := newService(t)
	globex := mustCreate(t, svc, seed.Gary, question("x"))
	in := question("y")
	in.FollowUpOf = globex.Ref
	if _, err := svc.CreateTicket(ctx, seed.Alice, in); !errors.Is(err, service.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestAutoClose(t *testing.T) {
	svc, seed := newService(t)
	tk := mustCreate(t, svc, seed.Alice, question("x"))
	svc.Store().Tx(ctx, seed.Sam, func(tx *store.Tx) error { return tx.SetTicketStatus(ctx, tk.ID, "resolved") })

	if n, err := svc.AutoClose(ctx, time.Hour); err != nil || n != 0 {
		t.Fatalf("fresh resolve closed %d, err %v", n, err)
	}
	if n, err := svc.AutoClose(ctx, -time.Second); err != nil || n != 1 {
		t.Fatalf("auto-close closed %d, err %v", n, err)
	}
	if got := status(t, svc, seed.Alice, tk.Ref); got != "closed" {
		t.Errorf("status = %s, want closed", got)
	}
}

func TestSearch(t *testing.T) {
	svc, seed := newService(t)
	mustCreate(t, svc, seed.Alice, question("Database timeout on login"))
	mustCreate(t, svc, seed.Alice, question("Invoice address"))
	got, err := svc.ListTickets(ctx, seed.Alice, store.TicketFilter{Query: "timeouts"})
	if err != nil || len(got) != 1 || got[0].Title != "Database timeout on login" {
		t.Fatalf("search = %+v, %v", got, err)
	}
}
