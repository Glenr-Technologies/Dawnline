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

package store_test

import (
	"context"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

func TestRowLevelSecurityHidesOtherOrgs(t *testing.T) {
	s, seed := testdb.Seeded(t)
	acme := seed.Alice
	ctx := context.Background()

	// CountVisible skips the store's own org filter, so only RLS stands
	// between the caller and the other org's rows.
	for _, table := range []string{"orgs", "memberships"} {
		var n int
		err := s.Tx(ctx, acme, func(tx *store.Tx) error {
			var err error
			n, err = tx.CountVisible(ctx, table)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if want := map[string]int{"orgs": 1, "memberships": 2}[table]; n != want {
			t.Errorf("%s: customer sees %d rows through RLS, want %d", table, n, want)
		}
	}

	var n int
	s.Tx(ctx, store.Principal{UserID: 99, Role: store.RoleCustomer}, func(tx *store.Tx) error {
		n, _ = tx.CountVisible(ctx, "orgs")
		return nil
	})
	if n != 0 {
		t.Errorf("caller with no orgs sees %d orgs, want 0", n)
	}
}

func TestCustomerListsOnlyOwnOrgs(t *testing.T) {
	s, seed := testdb.Seeded(t)
	ctx := context.Background()
	s.Tx(ctx, seed.Alice, func(tx *store.Tx) error {
		orgs, err := tx.ListOrgs(ctx)
		if err != nil || len(orgs) != 1 || orgs[0].Name != "Acme Test" {
			t.Errorf("orgs = %+v, err %v", orgs, err)
		}
		if _, err := tx.GetOrg(ctx, seed.Globex); err != store.ErrNotFound {
			t.Errorf("GetOrg(globex) err = %v, want ErrNotFound", err)
		}
		return nil
	})
}

func TestRowLevelSecurityOnTicketsAndComments(t *testing.T) {
	s, seed := testdb.Seeded(t)
	ctx := context.Background()

	// Sam, an agent, files a ticket in each org and leaves an internal
	// note and a public reply on Acme's.
	err := s.Tx(ctx, seed.Sam, func(tx *store.Tx) error {
		for _, org := range []int64{seed.Acme, seed.Globex} {
			tk, err := tx.CreateTicket(ctx, store.NewTicket{OrgID: org, Title: "t", Description: "d",
				Type: "question", Priority: "P3", RequesterID: seed.Sam.UserID, Source: "ui"})
			if err != nil {
				return err
			}
			if org != seed.Acme {
				continue
			}
			for _, kind := range []string{"internal", "public"} {
				if _, err := tx.AddComment(ctx, store.NewComment{TicketID: tk.ID, OrgID: org, Kind: kind, Body: kind}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	counts := map[string]int{}
	s.Tx(ctx, seed.Alice, func(tx *store.Tx) error {
		for _, table := range []string{"tickets", "comments"} {
			counts[table], _ = tx.CountVisible(ctx, table)
		}
		return nil
	})
	if counts["tickets"] != 1 {
		t.Errorf("customer sees %d tickets through RLS, want 1", counts["tickets"])
	}
	if counts["comments"] != 1 {
		t.Errorf("customer sees %d comments through RLS, want only the public one", counts["comments"])
	}

	// RLS also blocks a customer from writing an internal note.
	err = s.Tx(ctx, seed.Alice, func(tx *store.Tx) error {
		tickets, _ := tx.ListTickets(ctx, store.TicketFilter{})
		_, err := tx.AddComment(ctx, store.NewComment{TicketID: tickets[0].ID, OrgID: seed.Acme, Kind: "internal", Body: "x"})
		return err
	})
	if err == nil {
		t.Error("customer wrote an internal note")
	}
}

func TestRowLevelSecurityOnAnnouncements(t *testing.T) {
	s, seed := testdb.Seeded(t)
	ctx := context.Background()
	err := s.Tx(ctx, seed.Sam, func(tx *store.Tx) error {
		_, err := tx.CreateAnnouncement(ctx, store.NewAnnouncement{Title: "a", Body: "b", Kind: "info", OrgIDs: []int64{seed.Globex}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	s.Tx(ctx, seed.Alice, func(tx *store.Tx) error {
		n, err = tx.CountVisible(ctx, "announcements")
		return err
	})
	if n != 0 {
		t.Errorf("Acme customer sees %d Globex announcements through RLS", n)
	}
}
