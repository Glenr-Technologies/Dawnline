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
	"fmt"
	"slices"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

func TestTestRoleDoesNotBypassRLS(t *testing.T) {
	s := testdb.New(t)
	bypass, err := s.BypassesRLS(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if bypass {
		t.Fatal("tests must run as a role that row-level security applies to")
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	s := testdb.New(t)
	if err := s.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// Upgrading an installation gives every existing org a unique prefix and
// renumbers its tickets from 1, whatever the org names look like.
func TestTicketPrefixMigrationOnExistingData(t *testing.T) {
	ctx := context.Background()
	s := testdb.New(t)
	if err := store.MigrateTo(ctx, s, 8); err != nil {
		t.Fatal(err)
	}
	// Org names synced from an IdP are often bare IDs, which have no
	// letters to make a prefix from, mixed with one-letter names.
	err := store.ExecAllOrgs(ctx, s, `
		INSERT INTO orgs (id, name) VALUES
			(1, '10442'), (2, '10443'), (3, 'X'), (4, '10444'), (5, 'Acme Test'), (6, 'Acme Labs');
		INSERT INTO users (id, email) VALUES (1, 'alice@example.com');
		INSERT INTO tickets (org_id, title, description, type, priority, requester_id, source) VALUES
			(5, 'a', 'a', 'question', 'P3', 1, 'ui'),
			(6, 'b', 'b', 'question', 'P3', 1, 'ui'),
			(5, 'c', 'c', 'question', 'P3', 1, 'ui');`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("migrate existing data: %v", err)
	}

	var refs []string
	err = s.Tx(ctx, store.System(), func(tx *store.Tx) error {
		orgs, err := tx.ListOrgs(ctx)
		for _, o := range orgs {
			refs = append(refs, fmt.Sprintf("%s=%s/%d", o.Name, o.TicketPrefix, o.TicketCount))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"10442=ORG/0", "10443=ORG2/0", "10444=ORG4/0", "Acme Labs=ACME2/1", "Acme Test=ACME/2", "X=ORG3/0"}
	if !slices.Equal(refs, want) {
		t.Errorf("orgs after upgrade = %v, want %v", refs, want)
	}
}
