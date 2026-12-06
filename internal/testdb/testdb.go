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

// Package testdb gives each test its own migrated Postgres database.
//
// Set TEST_DATABASE_URL to a role that can create databases and roles.
// Tests connect as a plain role, never a superuser, so row-level
// security applies to them just as it does in production.
package testdb

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/url"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/migrations"
)

const (
	appRole     = "dawnline_test_app"
	appPassword = "dawnline_test_app"
)

var (
	templateOnce sync.Once
	templateName string
	templateErr  error
)

// New returns a store on a fresh database. The database is dropped when
// the test ends.
func New(t testing.TB) *store.Store {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Fatal("TEST_DATABASE_URL is not set; tests need a real Postgres (see docs/INSTALL.md)")
	}
	ctx := context.Background()

	templateOnce.Do(func() { templateName, templateErr = makeTemplate(ctx, adminURL) })
	if templateErr != nil {
		t.Fatalf("prepare template database: %v", templateErr)
	}

	name := "dawnline_test_" + randomSuffix()
	admin := mustConnect(t, adminURL)
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+templateName+" OWNER "+appRole); err != nil {
		t.Fatalf("create test database: %v", err)
	}

	s, err := store.Open(ctx, roleURL(adminURL, name))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() {
		s.Close()
		admin := mustConnect(t, adminURL)
		defer admin.Close(ctx)
		_, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	return s
}

// makeTemplate creates a migrated database once per test binary.
// Copying it is much faster than migrating for every test.
func makeTemplate(ctx context.Context, adminURL string) (string, error) {
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return "", err
	}
	defer admin.Close(ctx)

	var exists bool
	if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)", appRole).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		// Another test binary may create the role at the same moment.
		_, _ = admin.Exec(ctx, "CREATE ROLE "+appRole+" LOGIN PASSWORD '"+appPassword+"'")
	}

	// The template is named after the migrations, so later runs reuse it.
	final := "dawnline_tmpl_" + migrationsHash()
	if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", final).Scan(&exists); err != nil {
		return "", err
	}
	if exists {
		return final, nil
	}

	// Build under a temporary name so no one copies a half-migrated database.
	name := "dawnline_build_" + randomSuffix()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name+" OWNER "+appRole); err != nil {
		return "", err
	}
	s, err := store.Open(ctx, roleURL(adminURL, name))
	if err != nil {
		return "", err
	}
	err = s.Migrate(ctx)
	s.Close()
	if err != nil {
		return "", err
	}
	if _, err := admin.Exec(ctx, "ALTER DATABASE "+name+" RENAME TO "+final); err != nil {
		// Another test binary won the race. Use its template.
		_, _ = admin.Exec(ctx, "DROP DATABASE "+name)
	}
	return final, nil
}

func migrationsHash() string {
	h := sha256.New()
	entries, _ := fs.ReadDir(migrations.FS, ".")
	for _, e := range entries {
		b, _ := fs.ReadFile(migrations.FS, e.Name())
		h.Write([]byte(e.Name()))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// roleURL points adminURL at database db and logs in as the test app role.
func roleURL(adminURL, db string) string {
	u, err := url.Parse(adminURL)
	if err != nil {
		panic(err)
	}
	u.User = url.UserPassword(appRole, appPassword)
	u.Path = "/" + db
	return u.String()
}

func mustConnect(t testing.TB, u string) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(context.Background(), u)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	return c
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
