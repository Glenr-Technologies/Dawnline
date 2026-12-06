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
)

func TestAgentUpdatesTicket(t *testing.T) {
	svc, seed := newService(t)
	tk := mustCreate(t, svc, seed.Alice, question("x"))

	err := svc.UpdateTicket(ctx, seed.Sam, tk.Ref, service.TicketUpdate{
		Status: "waiting", Priority: "P1", Type: "incident", AssigneeID: &seed.Sam.UserID,
	})
	if err != nil {
		t.Fatal(err)
	}
	v, _ := svc.GetTicket(ctx, seed.Sam, tk.Ref)
	got := v.Ticket
	if got.Status != "waiting" || got.Priority != "P1" || got.Type != "incident" || got.AssigneeName != "Sam Support" {
		t.Errorf("ticket = %+v", got)
	}

	// Unassign.
	zero := int64(0)
	if err := svc.UpdateTicket(ctx, seed.Sam, tk.Ref, service.TicketUpdate{AssigneeID: &zero}); err != nil {
		t.Fatal(err)
	}
	v, _ = svc.GetTicket(ctx, seed.Sam, tk.Ref)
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
	if err := svc.UpdateTicket(ctx, seed.Alice, tk.Ref, service.TicketUpdate{Status: "closed"}); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("customer update err = %v", err)
	}
	// Customers can't be assignees.
	var inv *service.InvalidError
	err := svc.UpdateTicket(ctx, seed.Sam, tk.Ref, service.TicketUpdate{AssigneeID: &seed.Alice.UserID})
	if !errors.As(err, &inv) {
		t.Errorf("assign to customer err = %v", err)
	}
	if err := svc.UpdateTicket(ctx, seed.Sam, tk.Ref, service.TicketUpdate{Status: "closed"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateTicket(ctx, seed.Sam, tk.Ref, service.TicketUpdate{Status: "open"}); !errors.As(err, &inv) {
		t.Errorf("reopening a closed ticket err = %v", err)
	}
}

func TestInternalNotesStayInternal(t *testing.T) {
	svc, seed := newService(t)
	tk := mustCreate(t, svc, seed.Alice, question("x"))
	if _, err := svc.AddNote(ctx, seed.Alice, tk.Ref, "sneaky"); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("customer note err = %v", err)
	}
	if _, err := svc.AddNote(ctx, seed.Sam, tk.Ref, "Customer is on the old plan."); err != nil {
		t.Fatal(err)
	}
	staff, _ := svc.GetTicket(ctx, seed.Sam, tk.Ref)
	cust, _ := svc.GetTicket(ctx, seed.Alice, tk.Ref)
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
	svc.UpdateTicket(ctx, seed.Sam, assigned.Ref, service.TicketUpdate{AssigneeID: &seed.Sam.UserID})

	got, err := svc.ListTickets(ctx, seed.Sam, store.TicketFilter{Queue: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{urgent.Ref, low.Ref, assigned.Ref}
	for i, tk := range got {
		if tk.Ref != want[i] {
			t.Fatalf("queue order = %v, want %v", refs(got), want)
		}
	}
	mine, _ := svc.ListTickets(ctx, seed.Sam, store.TicketFilter{AssigneeID: seed.Sam.UserID})
	if len(mine) != 1 {
		t.Errorf("mine = %v", refs(mine))
	}
}

func refs(ts []store.Ticket) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.Ref)
	}
	return out
}

func TestAIAgentTicketTypeScope(t *testing.T) {
	svc, seed := newService(t)
	sa, _, err := svc.CreateServiceAccount(ctx, seed.Ada, service.ServiceAccountInput{
		Name: "Incident bot", AllOrgs: true, TicketTypes: []string{"incident"},
	})
	if err != nil {
		t.Fatal(err)
	}
	bot := sa.Principal()
	q := mustCreate(t, svc, seed.Alice, question("A question"))
	in := question("An incident")
	in.Type = "incident"
	inc := mustCreate(t, svc, seed.Gary, in)

	if _, err := svc.GetTicket(ctx, bot, q.Ref); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("bot reads a question: %v", err)
	}
	if _, err := svc.GetTicket(ctx, bot, inc.Ref); err != nil {
		t.Errorf("bot reads an incident: %v", err)
	}
	events, _ := svc.EventsAfter(ctx, bot, 0, 0)
	if len(events) != 1 {
		t.Errorf("bot sees %d events, want only the incident's", len(events))
	}
	if err := svc.UpdateTicket(ctx, bot, inc.Ref, service.TicketUpdate{Status: "closed"}); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("bot changing status: %v", err)
	}
}

func TestServiceAccountNeedsScope(t *testing.T) {
	svc, seed := newService(t)
	var inv *service.InvalidError
	if _, _, err := svc.CreateServiceAccount(ctx, seed.Ada, service.ServiceAccountInput{Name: "x"}); !errors.As(err, &inv) {
		t.Errorf("no scope err = %v", err)
	}
	if _, _, err := svc.CreateServiceAccount(ctx, seed.Sam, service.ServiceAccountInput{Name: "x", AllOrgs: true}); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("agent creating service account err = %v", err)
	}
}
