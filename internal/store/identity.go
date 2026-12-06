// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Org is a customer organisation.
type Org struct {
	ID         int64
	ExternalID *string
	Name       string
	CreatedAt  time.Time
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
			INSERT INTO orgs (external_id, name) VALUES ($1, $2)
			ON CONFLICT (external_id) DO UPDATE SET name = excluded.name
			RETURNING id`, o.ExternalID, o.Name).Scan(&id)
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

func scanOrg(row pgx.Row) (Org, error) {
	var o Org
	err := row.Scan(&o.ID, &o.ExternalID, &o.Name, &o.CreatedAt)
	return o, notFound(err)
}

// ListOrgs returns the orgs the caller can see.
func (t *Tx) ListOrgs(ctx context.Context) ([]Org, error) {
	q := &query{}
	rows, _ := t.tx.Query(ctx, `SELECT id, external_id, name, created_at FROM orgs
		WHERE `+t.orgFilter(q, "id")+` ORDER BY name`, q.args...)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Org, error) { return scanOrg(r) })
}

// GetOrg returns one org the caller can see.
func (t *Tx) GetOrg(ctx context.Context, id int64) (Org, error) {
	q := &query{}
	cond := t.orgFilter(q, "id")
	return scanOrg(t.tx.QueryRow(ctx, `SELECT id, external_id, name, created_at FROM orgs
		WHERE id = `+q.arg(id)+` AND `+cond, q.args...))
}

// CreateOrg adds an org by hand. Admins only.
func (t *Tx) CreateOrg(ctx context.Context, name string) (Org, error) {
	if !t.p.IsAdmin() {
		return Org{}, ErrNotFound
	}
	return scanOrg(t.tx.QueryRow(ctx, `INSERT INTO orgs (name) VALUES ($1)
		RETURNING id, external_id, name, created_at`, name))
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
