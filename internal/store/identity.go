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
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Org is a customer organisation.
type Org struct {
	ID           int64
	ExternalID   *string
	Name         string
	TicketPrefix string // tickets are numbered PREFIX-1, PREFIX-2, ...
	TicketCount  int64  // tickets opened so far
	CreatedAt    time.Time
}

// OrgRef names an org as the IdP sees it.
type OrgRef struct {
	ExternalID string
	Name       string
}

// User is a human who signs in.
type User struct {
	ID          int64
	Subject     *string
	Email       string
	Name        string
	Role        Role
	CreatedAt   time.Time
	LastLoginAt *time.Time
}

// DisplayName is the name, or the email when the name is blank.
func (u User) DisplayName() string {
	if u.Name != "" {
		return u.Name
	}
	return u.Email
}

// Login describes a user as the IdP reported them at sign-in.
type Login struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Role          Role
}

const userColumns = `id, subject, email, name, role, created_at, last_login_at`

func scanUser(row pgx.Row) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Subject, &u.Email, &u.Name, &u.Role, &u.CreatedAt, &u.LastLoginAt)
	return u, notFound(err)
}

// UpsertLogin finds or creates the user for a sign-in and records the login.
// A user added by hand (no subject yet) is matched by verified email.
// Only the portal itself may call it.
func (t *Tx) UpsertLogin(ctx context.Context, l Login) (User, error) {
	if !t.p.System {
		return User{}, errors.New("store: UpsertLogin needs the system principal")
	}
	u, err := scanUser(t.tx.QueryRow(ctx, `
		UPDATE users SET email = $2, name = $3, role = $4, last_login_at = now()
		WHERE subject = $1
		RETURNING `+userColumns, l.Subject, l.Email, l.Name, l.Role))
	if err == nil || !errors.Is(err, ErrNotFound) {
		return u, err
	}
	if l.EmailVerified {
		u, err = scanUser(t.tx.QueryRow(ctx, `
			UPDATE users SET subject = $1, name = $3, role = $4, last_login_at = now()
			WHERE subject IS NULL AND lower(email) = lower($2)
			RETURNING `+userColumns, l.Subject, l.Email, l.Name, l.Role))
		if err == nil || !errors.Is(err, ErrNotFound) {
			return u, err
		}
	}
	return scanUser(t.tx.QueryRow(ctx, `
		INSERT INTO users (subject, email, name, role, last_login_at)
		VALUES ($1, $2, $3, $4, now())
		RETURNING `+userColumns, l.Subject, l.Email, l.Name, l.Role))
}

// SyncMemberships makes the user's memberships match orgs exactly,
// creating orgs it has not seen before. Only the portal itself may call it.
func (t *Tx) SyncMemberships(ctx context.Context, userID int64, orgs []OrgRef) error {
	if !t.p.System {
		return errors.New("store: SyncMemberships needs the system principal")
	}
	ids := make([]int64, 0, len(orgs))
	for _, o := range orgs {
		var id int64
		err := t.tx.QueryRow(ctx, `
			UPDATE orgs SET name = $2 WHERE external_id = $1 RETURNING id`, o.ExternalID, o.Name).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			var prefix string
			if prefix, err = t.freePrefix(ctx, o.Name); err == nil {
				err = t.tx.QueryRow(ctx, `
					INSERT INTO orgs (external_id, name, ticket_prefix) VALUES ($1, $2, $3)
					RETURNING id`, o.ExternalID, o.Name, prefix).Scan(&id)
			}
		}
		if err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if _, err := t.tx.Exec(ctx,
		`DELETE FROM memberships WHERE user_id = $1 AND NOT org_id = ANY($2)`, userID, ids); err != nil {
		return err
	}
	_, err := t.tx.Exec(ctx, `
		INSERT INTO memberships (org_id, user_id) SELECT unnest($2::bigint[]), $1
		ON CONFLICT DO NOTHING`, userID, ids)
	return err
}

// UserOrgIDs returns the IDs of the orgs a user belongs to.
func (t *Tx) UserOrgIDs(ctx context.Context, userID int64) ([]int64, error) {
	rows, _ := t.tx.Query(ctx, `SELECT org_id FROM memberships WHERE user_id = $1 ORDER BY org_id`, userID)
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// GetUser returns a user by ID.
func (t *Tx) GetUser(ctx context.Context, id int64) (User, error) {
	return scanUser(t.tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

// UserByEmail finds a user by email, ignoring case.
func (t *Tx) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(t.tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE lower(email) = lower($1)`, email))
}

// ListAgents returns the human agents and admins, for assignment.
func (t *Tx) ListAgents(ctx context.Context) ([]User, error) {
	if !t.p.IsStaff() {
		return nil, nil
	}
	rows, _ := t.tx.Query(ctx, `SELECT `+userColumns+` FROM users
		WHERE role IN ('agent', 'admin') ORDER BY name, email`)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (User, error) { return scanUser(r) })
}

const orgColumns = `id, external_id, name, ticket_prefix, last_ticket_number, created_at`

func scanOrg(row pgx.Row) (Org, error) {
	var o Org
	err := row.Scan(&o.ID, &o.ExternalID, &o.Name, &o.TicketPrefix, &o.TicketCount, &o.CreatedAt)
	return o, notFound(err)
}

// ListOrgs returns the orgs the caller can see.
func (t *Tx) ListOrgs(ctx context.Context) ([]Org, error) {
	q := &query{}
	rows, _ := t.tx.Query(ctx, `SELECT `+orgColumns+` FROM orgs
		WHERE `+t.orgFilter(q, "id")+` ORDER BY name`, q.args...)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Org, error) { return scanOrg(r) })
}

// GetOrg returns one org the caller can see.
func (t *Tx) GetOrg(ctx context.Context, id int64) (Org, error) {
	q := &query{}
	cond := t.orgFilter(q, "id")
	return scanOrg(t.tx.QueryRow(ctx, `SELECT `+orgColumns+` FROM orgs
		WHERE id = `+q.arg(id)+` AND `+cond, q.args...))
}

// ErrPrefixTaken means another org already uses the ticket prefix.
var ErrPrefixTaken = errors.New("store: ticket prefix taken")

// CreateOrg adds an org by hand. An empty prefix is made from the name.
// Admins only.
func (t *Tx) CreateOrg(ctx context.Context, name, prefix string) (Org, error) {
	if !t.p.IsAdmin() {
		return Org{}, ErrNotFound
	}
	if prefix == "" {
		var err error
		if prefix, err = t.freePrefix(ctx, name); err != nil {
			return Org{}, err
		}
	}
	o, err := scanOrg(t.tx.QueryRow(ctx, `INSERT INTO orgs (name, ticket_prefix) VALUES ($1, $2)
		RETURNING `+orgColumns, name, prefix))
	return o, prefixTaken(err)
}

// SetTicketPrefix changes an org's prefix. Only while the org has no
// tickets, so a reference never changes once someone has seen it.
// Admins only.
func (t *Tx) SetTicketPrefix(ctx context.Context, orgID int64, prefix string) (Org, error) {
	if !t.p.IsAdmin() {
		return Org{}, ErrNotFound
	}
	o, err := scanOrg(t.tx.QueryRow(ctx, `UPDATE orgs SET ticket_prefix = $2
		WHERE id = $1 AND last_ticket_number = 0 RETURNING `+orgColumns, orgID, prefix))
	return o, prefixTaken(err)
}

func prefixTaken(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.ConstraintName == "orgs_ticket_prefix_key" {
		return ErrPrefixTaken
	}
	return err
}

// freePrefix makes an unused ticket prefix from an org name: "Acme Test"
// gives ACME, or ACME2 if ACME is taken. Callers must see all orgs.
func (t *Tx) freePrefix(ctx context.Context, name string) (string, error) {
	base := PrefixFromName(name)
	for i := 1; ; i++ {
		prefix := base
		if i > 1 {
			prefix += strconv.Itoa(i)
		}
		var taken bool
		err := t.tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orgs WHERE ticket_prefix = $1)`, prefix).Scan(&taken)
		if err != nil || !taken {
			return prefix, err
		}
	}
}

// PrefixFromName suggests a ticket prefix: the first word's letters,
// upper-cased, at most six, or ORG when that is too short or offensive.
// It does not check that the prefix is free.
func PrefixFromName(name string) string {
	word, _, _ := strings.Cut(strings.TrimSpace(name), " ")
	var b strings.Builder
	for _, r := range strings.ToUpper(word) {
		if r >= 'A' && r <= 'Z' && b.Len() < 6 {
			b.WriteRune(r)
		}
	}
	if b.Len() < 2 || OffensivePrefix(b.String()) {
		return "ORG"
	}
	return b.String()
}

// OrgMembers lists the users in an org the caller can see.
func (t *Tx) OrgMembers(ctx context.Context, orgID int64) ([]User, error) {
	q := &query{}
	cond := t.orgFilter(q, "m.org_id")
	rows, _ := t.tx.Query(ctx, `SELECT u.id, u.subject, u.email, u.name, u.role, u.created_at, u.last_login_at
		FROM users u JOIN memberships m ON m.user_id = u.id
		WHERE m.org_id = `+q.arg(orgID)+` AND `+cond+` ORDER BY u.name, u.email`, q.args...)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (User, error) { return scanUser(r) })
}

// AddMember adds a user to an org by email, creating the user if needed.
// The user links to their IdP account at first sign-in. Admins only.
func (t *Tx) AddMember(ctx context.Context, orgID int64, email string) (User, error) {
	if !t.p.IsAdmin() {
		return User{}, ErrNotFound
	}
	email = strings.TrimSpace(email)
	u, err := scanUser(t.tx.QueryRow(ctx, `
		INSERT INTO users (email) VALUES ($1)
		ON CONFLICT (lower(email)) DO UPDATE SET email = users.email
		RETURNING `+userColumns, email))
	if err != nil {
		return User{}, err
	}
	_, err = t.tx.Exec(ctx, `INSERT INTO memberships (org_id, user_id) VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, orgID, u.ID)
	return u, err
}

// RemoveMember takes a user out of an org. Admins only.
func (t *Tx) RemoveMember(ctx context.Context, orgID, userID int64) error {
	if !t.p.IsAdmin() {
		return ErrNotFound
	}
	_, err := t.tx.Exec(ctx, `DELETE FROM memberships WHERE org_id = $1 AND user_id = $2`, orgID, userID)
	return err
}

// CreateSession stores a new session for a user.
func (t *Tx) CreateSession(ctx context.Context, tokenHash []byte, userID int64, expires time.Time) error {
	_, err := t.tx.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expires)
	return err
}

// SessionUser returns the user of a live session.
func (t *Tx) SessionUser(ctx context.Context, tokenHash []byte) (User, error) {
	return scanUser(t.tx.QueryRow(ctx, `
		SELECT u.id, u.subject, u.email, u.name, u.role, u.created_at, u.last_login_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, tokenHash))
}

// DeleteSession ends a session.
func (t *Tx) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := t.tx.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

// DeleteExpiredSessions removes sessions past their expiry.
func (t *Tx) DeleteExpiredSessions(ctx context.Context) error {
	_, err := t.tx.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	return err
}
