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

// Package store holds all SQL. Every org-scoped query runs inside a Tx that
// is bound to the caller's Principal. The Tx scopes queries in SQL, and
// Postgres row-level security checks the same scope a second time.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/glenr-technologies/dawnline/migrations"
)

// ErrNotFound means the row does not exist or the caller may not see it.
// The two cases are deliberately the same, so other orgs' data stays hidden.
var ErrNotFound = errors.New("not found")

// Store is the database handle.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects to Postgres.
func Open(ctx context.Context, url string) (*Store, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// Close closes all connections.
func (s *Store) Close() { s.pool.Close() }

// Ping checks the database is reachable.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Migrate applies pending migrations. An advisory lock makes it safe when
// more than one instance starts at once.
func (s *Store) Migrate(ctx context.Context) error {
	db := stdlib.OpenDBFromPool(s.pool)
	defer db.Close()
	return migrate(ctx, db)
}

func migrate(ctx context.Context, db *sql.DB) error {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

// BypassesRLS reports whether the connected role skips row-level security.
// Superusers and roles with BYPASSRLS do, which would remove the backstop.
func (s *Store) BypassesRLS(ctx context.Context) (bool, error) {
	var bypass bool
	err := s.pool.QueryRow(ctx,
		`SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&bypass)
	return bypass, err
}

// Tx is a transaction bound to one caller.
type Tx struct {
	tx pgx.Tx
	p  Principal
}

// Principal returns the caller the transaction runs as.
func (t *Tx) Principal() Principal { return t.p }

// Tx runs fn in a transaction as caller p. It commits when fn returns nil.
func (s *Store) Tx(ctx context.Context, p Principal, fn func(*Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT
			set_config('app.all_orgs', $1, true),
			set_config('app.org_ids', $2, true),
			set_config('app.staff', $3, true)`,
			onOff(p.AllOrgs), pgArray(p.OrgIDs), onOff(p.IsStaff()))
		if err != nil {
			return fmt.Errorf("set scope: %w", err)
		}
		return fn(&Tx{tx: tx, p: p})
	})
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func pgArray(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// orgFilter returns a condition that limits col to the caller's orgs.
func (t *Tx) orgFilter(q *query, col string) string {
	if t.p.AllOrgs {
		return "true"
	}
	return col + " = ANY(" + q.arg(t.p.OrgIDs) + ")"
}

// query collects positional arguments while a statement is built.
type query struct {
	args []any
}

func (q *query) arg(v any) string {
	q.args = append(q.args, v)
	return "$" + strconv.Itoa(len(q.args))
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
