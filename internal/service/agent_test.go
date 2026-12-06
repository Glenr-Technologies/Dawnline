// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package service_test

import (
	"errors"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

func TestAgentUpdatesTicket(t *testing.T) {
	svc, seed := newService(t)
	tk := mustCreate(t, svc, seed.Alice, question("x"))

	err := svc.UpdateTicket(ctx, seed.Sam, tk.Number, service.TicketUpdate{
		Status: "waiting", Priority: "P1", Type: "incident", AssigneeID: &seed.Sam.UserID,
	})
	if err != nil {
		t.Fatal(err)
	}
	v, _ := svc.GetTicket(ctx, seed.Sam, tk.Number)
	got := v.Ticket
	if got.Status != "waiting" || got.Priority != "P1" || got.Type != "incident" || got.AssigneeName != "Sam Support" {
		t.Errorf("ticket = %+v", got)
	}

	// Unassign.
	zero := int64(0)
	if err := svc.UpdateTicket(ctx, seed.Sam, tk.Number, service.TicketUpdate{AssigneeID: &zero}); err != nil {
		t.Fatal(err)
	}
	v, _ = svc.GetTicket(ctx, seed.Sam, tk.Number)
	if v.Ticket.AssigneeID != nil {
		t.Error("assignee not cleared")
	}

	audit, _ := svc.ListAudit(ctx, seed.Ada, 0)
	var actions []string
	for _, e := range audit {
		actions = append(actions, e.Action)
	}
	if len(actions) < 3 || actions[0] != "ticket.updated" {
		t.Errorf("audit = %v", actions)
	}
}

func TestOnlyAgentsUpdateTickets(t *testing.T) {
	svc, seed := newService(t)
	tk := mustCreate(t, svc, seed.Alice, question("x"))
	if err := svc.UpdateTicket(ctx, seed.Alice, tk.Number, service.TicketUpdate{Status: "closed"}); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("customer update err = %v", err)
	}
	// Customers can't be assignees.
	var inv *service.InvalidError
	err := svc.UpdateTicket(ctx, seed.Sam, tk.Number, service.TicketUpdate{AssigneeID: &seed.Alice.UserID})
	if !errors.As(err, &inv) {
		t.Errorf("assign to customer err = %v", err)
	}
	if err := svc.UpdateTicket(ctx, seed.Sam, tk.Number, service.TicketUpdate{Status: "closed"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateTicket(ctx, seed.Sam, tk.Number, service.TicketUpdate{Status: "open"}); !errors.As(err, &inv) {
		t.Errorf("reopening a closed ticket err = %v", err)
	}
}

func TestInternalNotesStayInternal(t *testing.T) {
	svc, seed := newService(t)
	tk := mustCreate(t, svc, seed.Alice, question("x"))
	if _, err := svc.AddNote(ctx, seed.Alice, tk.Number, "sneaky"); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("customer note err = %v", err)
	}
	if _, err := svc.AddNote(ctx, seed.Sam, tk.Number, "Customer is on the old plan."); err != nil {
		t.Fatal(err)
	}
	staff, _ := svc.GetTicket(ctx, seed.Sam, tk.Number)
	cust, _ := svc.GetTicket(ctx, seed.Alice, tk.Number)
	if len(staff.Comments) != 1 || len(cust.Comments) != 0 {
		t.Errorf("staff sees %d comments, customer sees %d", len(staff.Comments), len(cust.Comments))
	}
}

func TestQueueOrder(t *testing.T) {
	svc, seed := newService(t)
	low := mustCreate(t, svc, seed.Alice, question("low"))
	in := question("urgent")
	in.Priority = "P1"
	urgent := mustCreate(t, svc, seed.Gary, in)
	assigned := mustCreate(t, svc, seed.Alice, in)
	svc.UpdateTicket(ctx, seed.Sam, assigned.Number, service.TicketUpdate{AssigneeID: &seed.Sam.UserID})

	got, err := svc.ListTickets(ctx, seed.Sam, store.TicketFilter{Queue: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{urgent.Number, low.Number, assigned.Number}
	for i, tk := range got {
		if tk.Number != want[i] {
			t.Fatalf("queue order = %v, want %v", numbers(got), want)
		}
	}
	mine, _ := svc.ListTickets(ctx, seed.Sam, store.TicketFilter{AssigneeID: seed.Sam.UserID})
	if len(mine) != 1 {
		t.Errorf("mine = %v", numbers(mine))
	}
}

func numbers(ts []store.Ticket) []int64 {
	var out []int64
	for _, t := range ts {
		out = append(out, t.Number)
	}
	return out
}
