// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"context"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

// seedOrgs makes Acme Test and Globex Test with one customer each.
func seedOrgs(t *testing.T, s *store.Store) (acme, globex store.Principal) {
	t.Helper()
	ctx := context.Background()
	for _, who := range []struct {
		email, org string
		p          *store.Principal
	}{
		{"alice@example.com", "Acme Test", &acme},
		{"gary@example.com", "Globex Test", &globex},
	} {
		err := s.Tx(ctx, store.System(), func(tx *store.Tx) error {
			u, err := tx.UpsertLogin(ctx, store.Login{Subject: who.email, Email: who.email, Role: store.RoleCustomer})
			if err != nil {
				return err
			}
			if err := tx.SyncMemberships(ctx, u.ID, []store.OrgRef{{ExternalID: who.org, Name: who.org}}); err != nil {
				return err
			}
			ids, err := tx.UserOrgIDs(ctx, u.ID)
			*who.p = store.Principal{UserID: u.ID, Role: store.RoleCustomer, OrgIDs: ids}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return acme, globex
}

func TestRowLevelSecurityHidesOtherOrgs(t *testing.T) {
	s := testdb.New(t)
	acme, _ := seedOrgs(t, s)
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
		if n != 1 {
			t.Errorf("%s: customer sees %d rows through RLS, want 1", table, n)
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
	s := testdb.New(t)
	acme, globex := seedOrgs(t, s)
	ctx := context.Background()
	s.Tx(ctx, acme, func(tx *store.Tx) error {
		orgs, err := tx.ListOrgs(ctx)
		if err != nil || len(orgs) != 1 || orgs[0].Name != "Acme Test" {
			t.Errorf("orgs = %+v, err %v", orgs, err)
		}
		if _, err := tx.GetOrg(ctx, globex.OrgIDs[0]); err != store.ErrNotFound {
			t.Errorf("GetOrg(globex) err = %v, want ErrNotFound", err)
		}
		return nil
	})
}
