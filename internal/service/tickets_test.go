// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

var ctx = context.Background()

func newService(t *testing.T) (*service.Service, testdb.Seed) {
	st, seed := testdb.Seeded(t)
	return service.New(st, "TST"), seed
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

func status(t *testing.T, svc *service.Service, p store.Principal, n int64) string {
	t.Helper()
	v, err := svc.GetTicket(ctx, p, n)
	if err != nil {
		t.Fatal(err)
	}
	return v.Ticket.Status
}

func TestRefs(t *testing.T) {
	svc := service.New(nil, "TST")
	if got := svc.Ref(42); got != "TST-42" {
		t.Errorf("Ref = %q", got)
	}
	for in, want := range map[string]int64{"TST-42": 42, "tst-42": 42, "42": 42} {
		if got, err := svc.ParseRef(in); err != nil || got != want {
			t.Errorf("ParseRef(%q) = %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "OTHER-1", "TST-x", "-1", "0"} {
		if _, err := svc.ParseRef(in); !errors.Is(err, service.ErrNotFound) {
			t.Errorf("ParseRef(%q) err = %v, want not found", in, err)
		}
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
	if _, err := svc.Reply(ctx, seed.Sam, tk.Number, "Looking."); err != nil {
		t.Fatal(err)
	}
	if got := status(t, svc, seed.Alice, tk.Number); got != "open" {
		t.Fatalf("after agent reply status = %s, want open", got)
	}

	// Anna is in the same org, so she sees and can reply to Alice's ticket.
	if _, err := svc.Reply(ctx, seed.Anna, tk.Number, "Same here."); err != nil {
		t.Fatalf("org member reply: %v", err)
	}
}

func TestCustomerReplyReopensResolved(t *testing.T) {
	svc, seed := newService(t)
	st := svc.Store()
	tk := mustCreate(t, svc, seed.Alice, question("x"))
	for _, from := range []string{"waiting", "resolved"} {
		st.Tx(ctx, seed.Sam, func(tx *store.Tx) error { return tx.SetTicketStatus(ctx, tk.ID, from) })
		if _, err := svc.Reply(ctx, seed.Alice, tk.Number, "Still broken."); err != nil {
			t.Fatal(err)
		}
		if got := status(t, svc, seed.Alice, tk.Number); got != "open" {
			t.Errorf("customer reply on %s: status = %s, want open", from, got)
		}
	}
}

func TestReopenAndClosed(t *testing.T) {
	svc, seed := newService(t)
	st := svc.Store()
	tk := mustCreate(t, svc, seed.Alice, question("x"))

	var inv *service.InvalidError
	if err := svc.Reopen(ctx, seed.Alice, tk.Number); !errors.As(err, &inv) {
		t.Errorf("reopen of a new ticket err = %v", err)
	}
	st.Tx(ctx, seed.Sam, func(tx *store.Tx) error { return tx.SetTicketStatus(ctx, tk.ID, "resolved") })
	if err := svc.Reopen(ctx, seed.Alice, tk.Number); err != nil {
		t.Fatal(err)
	}

	st.Tx(ctx, seed.Sam, func(tx *store.Tx) error { return tx.SetTicketStatus(ctx, tk.ID, "closed") })
	if _, err := svc.Reply(ctx, seed.Alice, tk.Number, "hi"); !errors.As(err, &inv) {
		t.Errorf("reply on closed err = %v, want InvalidError", err)
	}

	in := question("Follow-up")
	in.FollowUpOf = tk.Number
	follow := mustCreate(t, svc, seed.Alice, in)
	if follow.FollowUpOf == nil || *follow.FollowUpOf != tk.Number {
		t.Errorf("follow-up links to %v, want %d", follow.FollowUpOf, tk.Number)
	}
}

func TestFollowUpOfAnotherOrgsTicketIsHidden(t *testing.T) {
	svc, seed := newService(t)
	globex := mustCreate(t, svc, seed.Gary, question("x"))
	in := question("y")
	in.FollowUpOf = globex.Number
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
	if got := status(t, svc, seed.Alice, tk.Number); got != "closed" {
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
