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

package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// ServiceAccount is the identity an AI agent signs in with.
type ServiceAccount struct {
	ID          int64
	Name        string
	AllOrgs     bool
	OrgIDs      []int64
	TicketTypes []string
	Builtin     bool
	CreatedAt   time.Time
	DisabledAt  *time.Time
}

// Principal returns the principal an AI agent acts as.
func (sa ServiceAccount) Principal() Principal {
	return Principal{
		ServiceAccountID: sa.ID,
		Name:             sa.Name,
		OrgIDs:           sa.OrgIDs,
		AllOrgs:          sa.AllOrgs,
		TicketTypes:      sa.TicketTypes,
	}
}

// NewServiceAccount is the input for CreateServiceAccount.
type NewServiceAccount struct {
	Name        string
	TokenHash   []byte
	AllOrgs     bool
	OrgIDs      []int64
	TicketTypes []string
	Builtin     bool
}

const serviceAccountSelect = `
	SELECT sa.id, sa.name, sa.all_orgs,
		coalesce((SELECT array_agg(org_id ORDER BY org_id) FROM service_account_orgs WHERE service_account_id = sa.id), '{}'),
		sa.ticket_types, sa.builtin, sa.created_at, sa.disabled_at
	FROM service_accounts sa`

func scanServiceAccount(row pgx.Row) (ServiceAccount, error) {
	var sa ServiceAccount
	err := row.Scan(&sa.ID, &sa.Name, &sa.AllOrgs, &sa.OrgIDs, &sa.TicketTypes, &sa.Builtin, &sa.CreatedAt, &sa.DisabledAt)
	return sa, notFound(err)
}

// CreateServiceAccount adds an AI agent identity. Admins and the portal only.
func (t *Tx) CreateServiceAccount(ctx context.Context, n NewServiceAccount) (ServiceAccount, error) {
	if !t.p.IsAdmin() && !t.p.System {
		return ServiceAccount{}, ErrNotFound
	}
	if n.TicketTypes == nil {
		n.TicketTypes = []string{}
	}
	var id int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO service_accounts (name, token_hash, all_orgs, ticket_types, builtin)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		n.Name, n.TokenHash, n.AllOrgs, n.TicketTypes, n.Builtin).Scan(&id)
	if err != nil {
		return ServiceAccount{}, err
	}
	if len(n.OrgIDs) > 0 {
		_, err = t.tx.Exec(ctx, `INSERT INTO service_account_orgs (service_account_id, org_id)
			SELECT $1, unnest($2::bigint[])`, id, n.OrgIDs)
		if err != nil {
			return ServiceAccount{}, err
		}
	}
	return scanServiceAccount(t.tx.QueryRow(ctx, serviceAccountSelect+` WHERE sa.id = $1`, id))
}

// ListServiceAccounts returns every AI agent identity. Admins only.
func (t *Tx) ListServiceAccounts(ctx context.Context) ([]ServiceAccount, error) {
	if !t.p.IsAdmin() {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, serviceAccountSelect+` ORDER BY sa.disabled_at IS NOT NULL, sa.name`)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ServiceAccount, error) { return scanServiceAccount(r) })
}

// DisableServiceAccount revokes an AI agent's access. Admins only.
func (t *Tx) DisableServiceAccount(ctx context.Context, id int64) error {
	if !t.p.IsAdmin() {
		return ErrNotFound
	}
	tag, err := t.tx.Exec(ctx, `UPDATE service_accounts SET disabled_at = now()
		WHERE id = $1 AND disabled_at IS NULL`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ServiceAccountByToken finds an enabled service account by token hash.
// Only the portal itself may call it.
func (t *Tx) ServiceAccountByToken(ctx context.Context, tokenHash []byte) (ServiceAccount, error) {
	if !t.p.System {
		return ServiceAccount{}, ErrNotFound
	}
	return scanServiceAccount(t.tx.QueryRow(ctx, serviceAccountSelect+`
		WHERE sa.token_hash = $1 AND sa.disabled_at IS NULL`, tokenHash))
}

// BuiltinServiceAccount returns the built-in assistant's account, even
// when an admin has disabled it. Only the portal itself may call it.
func (t *Tx) BuiltinServiceAccount(ctx context.Context) (ServiceAccount, error) {
	if !t.p.System {
		return ServiceAccount{}, ErrNotFound
	}
	return scanServiceAccount(t.tx.QueryRow(ctx, serviceAccountSelect+`
		WHERE sa.builtin ORDER BY sa.id LIMIT 1`))
}
