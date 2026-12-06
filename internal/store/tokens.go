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
	"time"

	"github.com/jackc/pgx/v5"
)

// APIToken is a personal token scoped to one org.
type APIToken struct {
	ID         int64
	OrgID      int64
	OrgName    string
	Name       string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	LastUsedAt *time.Time
	CreatedAt  time.Time
}

// Active reports whether the token still works.
func (t APIToken) Active() bool { return t.RevokedAt == nil && t.ExpiresAt.After(time.Now()) }

// CreateAPIToken stores a personal token for the calling user.
func (t *Tx) CreateAPIToken(ctx context.Context, orgID int64, name string, hash []byte, expires time.Time) (APIToken, error) {
	if t.p.UserID == 0 || !t.p.SeesOrg(orgID) {
		return APIToken{}, ErrNotFound
	}
	var id int64
	err := t.tx.QueryRow(ctx, `INSERT INTO api_tokens (user_id, org_id, name, token_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, t.p.UserID, orgID, name, hash, expires).Scan(&id)
	if err != nil {
		return APIToken{}, err
	}
	list, err := t.ListAPITokens(ctx)
	for _, tok := range list {
		if tok.ID == id {
			return tok, err
		}
	}
	return APIToken{}, notFoundIfNil(err)
}

// ListAPITokens returns the calling user's tokens, newest first.
func (t *Tx) ListAPITokens(ctx context.Context) ([]APIToken, error) {
	rows, _ := t.tx.Query(ctx, `
		SELECT a.id, a.org_id, o.name, a.name, a.expires_at, a.revoked_at, a.last_used_at, a.created_at
		FROM api_tokens a JOIN orgs o ON o.id = a.org_id
		WHERE a.user_id = $1 ORDER BY a.created_at DESC`, t.p.UserID)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (APIToken, error) {
		var a APIToken
		err := r.Scan(&a.ID, &a.OrgID, &a.OrgName, &a.Name, &a.ExpiresAt, &a.RevokedAt, &a.LastUsedAt, &a.CreatedAt)
		return a, err
	})
}

// RevokeAPIToken revokes one of the calling user's tokens.
func (t *Tx) RevokeAPIToken(ctx context.Context, id int64) error {
	tag, err := t.tx.Exec(ctx, `UPDATE api_tokens SET revoked_at = now()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL`, id, t.p.UserID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// APITokenUser resolves a live personal token to its user, org and ID, and
// records the use. The user must still belong to the org, unless they are
// staff. Only the portal itself may call it.
func (t *Tx) APITokenUser(ctx context.Context, hash []byte) (User, int64, int64, error) {
	if !t.p.System {
		return User{}, 0, 0, ErrNotFound
	}
	var userID, orgID, tokenID int64
	err := t.tx.QueryRow(ctx, `
		UPDATE api_tokens a SET last_used_at = now()
		FROM users u
		WHERE a.token_hash = $1 AND a.revoked_at IS NULL AND a.expires_at > now() AND u.id = a.user_id
		  AND (u.role IN ('agent', 'admin')
		       OR EXISTS (SELECT 1 FROM memberships m WHERE m.user_id = a.user_id AND m.org_id = a.org_id))
		RETURNING a.user_id, a.org_id, a.id`, hash).Scan(&userID, &orgID, &tokenID)
	if err != nil {
		return User{}, 0, 0, notFound(err)
	}
	u, err := t.GetUser(ctx, userID)
	return u, orgID, tokenID, err
}

// OAuthClient is a dynamically registered OAuth client.
type OAuthClient struct {
	ID           string
	Name         string
	RedirectURIs []string
}

// CreateOAuthClient registers a client. Only the portal itself may call it.
func (t *Tx) CreateOAuthClient(ctx context.Context, c OAuthClient) error {
	if !t.p.System {
		return ErrNotFound
	}
	_, err := t.tx.Exec(ctx, `INSERT INTO oauth_clients (id, name, redirect_uris) VALUES ($1, $2, $3)`,
		c.ID, c.Name, c.RedirectURIs)
	return err
}

// GetOAuthClient returns a registered client.
func (t *Tx) GetOAuthClient(ctx context.Context, id string) (OAuthClient, error) {
	var c OAuthClient
	err := t.tx.QueryRow(ctx, `SELECT id, name, redirect_uris FROM oauth_clients WHERE id = $1`, id).
		Scan(&c.ID, &c.Name, &c.RedirectURIs)
	return c, notFound(err)
}

// OAuthCode is a pending authorization code.
type OAuthCode struct {
	ClientID      string
	UserID        int64
	RedirectURI   string
	CodeChallenge string
}

// CreateOAuthCode stores a code for the calling user, valid for ten minutes.
func (t *Tx) CreateOAuthCode(ctx context.Context, hash []byte, c OAuthCode) error {
	if t.p.UserID == 0 {
		return ErrNotFound
	}
	_, err := t.tx.Exec(ctx, `INSERT INTO oauth_codes (code_hash, client_id, user_id, redirect_uri, code_challenge, expires_at)
		VALUES ($1, $2, $3, $4, $5, now() + interval '10 minutes')`, hash, c.ClientID, t.p.UserID, c.RedirectURI, c.CodeChallenge)
	return err
}

// TakeOAuthCode returns a live code and deletes it, so it works only once.
// Only the portal itself may call it.
func (t *Tx) TakeOAuthCode(ctx context.Context, hash []byte) (OAuthCode, error) {
	if !t.p.System {
		return OAuthCode{}, ErrNotFound
	}
	var c OAuthCode
	err := t.tx.QueryRow(ctx, `DELETE FROM oauth_codes WHERE code_hash = $1 AND expires_at > now()
		RETURNING client_id, user_id, redirect_uri, code_challenge`, hash).
		Scan(&c.ClientID, &c.UserID, &c.RedirectURI, &c.CodeChallenge)
	return c, notFound(err)
}

// CreateOAuthToken stores an access or refresh token. Only the portal itself may call it.
func (t *Tx) CreateOAuthToken(ctx context.Context, hash []byte, kind, clientID string, userID int64, expires time.Time) error {
	if !t.p.System {
		return ErrNotFound
	}
	_, err := t.tx.Exec(ctx, `INSERT INTO oauth_tokens (token_hash, kind, client_id, user_id, expires_at)
		VALUES ($1, $2, $3, $4, $5)`, hash, kind, clientID, userID, expires)
	return err
}

// OAuthTokenUser resolves a live token of the given kind to its user and
// client. Only the portal itself may call it.
func (t *Tx) OAuthTokenUser(ctx context.Context, hash []byte, kind string) (User, string, error) {
	if !t.p.System {
		return User{}, "", ErrNotFound
	}
	var userID int64
	var clientID string
	err := t.tx.QueryRow(ctx, `SELECT user_id, client_id FROM oauth_tokens
		WHERE token_hash = $1 AND kind = $2 AND revoked_at IS NULL AND expires_at > now()`, hash, kind).
		Scan(&userID, &clientID)
	if err != nil {
		return User{}, "", notFound(err)
	}
	u, err := t.GetUser(ctx, userID)
	return u, clientID, err
}

// RevokeOAuthToken revokes a token, such as a refresh token being rotated.
func (t *Tx) RevokeOAuthToken(ctx context.Context, hash []byte) error {
	if !t.p.System {
		return ErrNotFound
	}
	tag, err := t.tx.Exec(ctx, `UPDATE oauth_tokens SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, hash)
	if err == nil && tag.RowsAffected() == 0 {
		return errors.New("store: token already revoked")
	}
	return err
}

// DeleteExpiredOAuth removes expired codes and tokens.
func (t *Tx) DeleteExpiredOAuth(ctx context.Context) error {
	if _, err := t.tx.Exec(ctx, `DELETE FROM oauth_codes WHERE expires_at <= now()`); err != nil {
		return err
	}
	_, err := t.tx.Exec(ctx, `DELETE FROM oauth_tokens WHERE expires_at <= now() - interval '1 day'`)
	return err
}

// OAuthGrant is an app the user has let act as them.
type OAuthGrant struct {
	ClientID   string
	ClientName string
	LastIssued time.Time
}

// ListOAuthGrants returns the apps holding live tokens for the caller.
func (t *Tx) ListOAuthGrants(ctx context.Context) ([]OAuthGrant, error) {
	rows, _ := t.tx.Query(ctx, `
		SELECT c.id, c.name, max(o.created_at) FROM oauth_tokens o JOIN oauth_clients c ON c.id = o.client_id
		WHERE o.user_id = $1 AND o.revoked_at IS NULL AND o.expires_at > now()
		GROUP BY c.id, c.name ORDER BY c.name`, t.p.UserID)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (OAuthGrant, error) {
		var g OAuthGrant
		err := r.Scan(&g.ClientID, &g.ClientName, &g.LastIssued)
		return g, err
	})
}

// RevokeOAuthGrant revokes all of the caller's tokens for one app.
func (t *Tx) RevokeOAuthGrant(ctx context.Context, clientID string) error {
	_, err := t.tx.Exec(ctx, `UPDATE oauth_tokens SET revoked_at = now()
		WHERE user_id = $1 AND client_id = $2 AND revoked_at IS NULL`, t.p.UserID, clientID)
	return err
}
