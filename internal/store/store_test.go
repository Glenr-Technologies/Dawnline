// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"context"
	"testing"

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
