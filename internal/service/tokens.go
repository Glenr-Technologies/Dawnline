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

package service

import (
	"context"
	"strings"
	"time"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// CreateAPIToken makes a personal token for the caller, scoped to one of
// their orgs. The token is returned once; only its hash is kept.
func (s *Service) CreateAPIToken(ctx context.Context, p store.Principal, orgID int64, name string, days int) (store.APIToken, string, error) {
	if p.UserID == 0 {
		return store.APIToken{}, "", ErrForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return store.APIToken{}, "", invalid("Give the token a name of at most 100 characters.")
	}
	if days < 1 || days > 365 {
		return store.APIToken{}, "", invalid("Tokens last between 1 and 365 days.")
	}
	token := NewToken(PersonalTokenPrefix)
	var t store.APIToken
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if _, err := tx.GetOrg(ctx, orgID); err != nil {
			return err
		}
		var err error
		t, err = tx.CreateAPIToken(ctx, orgID, name, HashToken(token), time.Now().Add(time.Duration(days)*24*time.Hour))
		if err != nil {
			return err
		}
		return tx.Audit(ctx, "api_token.created", &orgID, nil, map[string]any{"token_id": t.ID, "days": days})
	})
	return t, token, err
}

// ListAPITokens returns the caller's personal tokens.
func (s *Service) ListAPITokens(ctx context.Context, p store.Principal) ([]store.APIToken, error) {
	var out []store.APIToken
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListAPITokens(ctx)
		return err
	})
	return out, err
}

// RevokeAPIToken revokes one of the caller's personal tokens.
func (s *Service) RevokeAPIToken(ctx context.Context, p store.Principal, id int64) error {
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if err := tx.RevokeAPIToken(ctx, id); err != nil {
			return err
		}
		return tx.Audit(ctx, "api_token.revoked", nil, nil, map[string]any{"token_id": id})
	})
}

// ListOAuthGrants returns the apps the caller has connected with OAuth.
func (s *Service) ListOAuthGrants(ctx context.Context, p store.Principal) ([]store.OAuthGrant, error) {
	var out []store.OAuthGrant
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListOAuthGrants(ctx)
		return err
	})
	return out, err
}

// RevokeOAuthGrant disconnects an app from the caller's account.
func (s *Service) RevokeOAuthGrant(ctx context.Context, p store.Principal, clientID string) error {
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if err := tx.RevokeOAuthGrant(ctx, clientID); err != nil {
			return err
		}
		return tx.Audit(ctx, "oauth.revoked", nil, nil, map[string]any{"client_id": clientID})
	})
}
