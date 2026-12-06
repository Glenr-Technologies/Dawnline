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

package testdb

import (
	"context"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// Seed is synthetic data for service and store tests.
type Seed struct {
	Alice, Anna store.Principal // Acme Test customers
	Gary        store.Principal // Globex Test customer
	Sam         store.Principal // human agent
	Ada         store.Principal // admin

	Acme, Globex int64 // org IDs
}

// Seeded returns a fresh store with Acme Test and Globex Test in it.
func Seeded(t testing.TB) (*store.Store, Seed) {
	t.Helper()
	s := New(t)
	var seed Seed
	users := []struct {
		email, name string
		role        store.Role
		org         string
		p           *store.Principal
	}{
		{"alice@example.com", "Alice Acme", store.RoleCustomer, "Acme Test", &seed.Alice},
		{"anna@example.com", "Anna Acme", store.RoleCustomer, "Acme Test", &seed.Anna},
		{"gary@example.com", "Gary Globex", store.RoleCustomer, "Globex Test", &seed.Gary},
		{"sam@example.com", "Sam Support", store.RoleAgent, "", &seed.Sam},
		{"ada@example.com", "Ada Admin", store.RoleAdmin, "", &seed.Ada},
	}
	ctx := context.Background()
	err := s.Tx(ctx, store.System(), func(tx *store.Tx) error {
		for _, u := range users {
			user, err := tx.UpsertLogin(ctx, store.Login{Subject: u.email, Email: u.email, Name: u.name, Role: u.role})
			if err != nil {
				return err
			}
			var orgs []store.OrgRef
			if u.org != "" {
				orgs = []store.OrgRef{{ExternalID: u.org, Name: u.org}}
			}
			if err := tx.SyncMemberships(ctx, user.ID, orgs); err != nil {
				return err
			}
			p := store.Principal{UserID: user.ID, Name: u.name, Role: u.role}
			if u.role == store.RoleCustomer {
				if p.OrgIDs, err = tx.UserOrgIDs(ctx, user.ID); err != nil {
					return err
				}
			} else {
				p.AllOrgs = true
			}
			*u.p = p
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	seed.Acme, seed.Globex = seed.Alice.OrgIDs[0], seed.Gary.OrgIDs[0]
	return s, seed
}
