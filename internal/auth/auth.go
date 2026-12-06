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

// Package auth signs users in and works out who is calling.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/glenr-technologies/dawnline/internal/config"
	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// Auth holds what sign-in and caller lookup need.
type Auth struct {
	cfg   *config.Config
	store *store.Store
}

// New returns an Auth.
func New(cfg *config.Config, st *store.Store) *Auth {
	return &Auth{cfg: cfg, store: st}
}

type ctxKey int

const (
	principalKey ctxKey = iota
	userKey
)

// WithPrincipal returns ctx carrying the caller.
func WithPrincipal(ctx context.Context, p store.Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// PrincipalFrom returns the caller, if one signed in.
func PrincipalFrom(ctx context.Context) (store.Principal, bool) {
	p, ok := ctx.Value(principalKey).(store.Principal)
	return p, ok
}

// UserFrom returns the signed-in human user, if any.
func UserFrom(ctx context.Context) (store.User, bool) {
	u, ok := ctx.Value(userKey).(store.User)
	return u, ok
}

// PrincipalFor builds the principal for a human user.
// Agents and admins work across all orgs. Customers see only their own.
func (a *Auth) PrincipalFor(ctx context.Context, u store.User) (store.Principal, error) {
	p := store.Principal{UserID: u.ID, Name: u.DisplayName(), Role: u.Role}
	if p.IsHumanAgent() {
		p.AllOrgs = true
		return p, nil
	}
	err := a.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		var err error
		p.OrgIDs, err = tx.UserOrgIDs(ctx, u.ID)
		return err
	})
	return p, err
}

// SignIn records a login from the IdP (or the dev login) and starts a session.
func (a *Auth) SignIn(w http.ResponseWriter, r *http.Request, l store.Login, orgs []store.OrgRef) error {
	ctx := r.Context()
	var user store.User
	err := a.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		var err error
		if user, err = tx.UpsertLogin(ctx, l); err != nil {
			return err
		}
		if a.cfg.OrgSource == "claim" {
			if err := tx.SyncMemberships(ctx, user.ID, orgs); err != nil {
				return err
			}
		}
		return tx.Audit(ctx, "user.login", nil, nil, map[string]any{"user_id": user.ID, "role": user.Role})
	})
	if err != nil {
		return err
	}
	return a.startSession(w, r, user.ID)
}

func (a *Auth) cookieName() string {
	if a.secure() {
		return "__Host-session"
	}
	return "session"
}

func (a *Auth) secure() bool { return a.cfg.BaseURL != nil && a.cfg.BaseURL.Scheme == "https" }

func (a *Auth) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	token := randomToken()
	expires := time.Now().Add(a.cfg.SessionMaxAge)
	err := a.store.Tx(r.Context(), store.System(), func(tx *store.Tx) error {
		return tx.CreateSession(r.Context(), hashToken(token), userID, expires)
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     a.cookieName(),
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   a.secure(),
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// SignOut ends the current session.
func (a *Auth) SignOut(w http.ResponseWriter, r *http.Request) error {
	c, err := r.Cookie(a.cookieName())
	if err == nil {
		err = a.store.Tx(r.Context(), store.System(), func(tx *store.Tx) error {
			return tx.DeleteSession(r.Context(), hashToken(c.Value))
		})
	}
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.secure(), SameSite: http.SameSiteLaxMode})
	if errors.Is(err, http.ErrNoCookie) {
		return nil
	}
	return err
}

// Middleware puts the caller, if any, on the request. A bearer token
// wins over a session cookie. A bad token is rejected outright.
func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token, ok := bearerToken(r); ok {
			p, err := a.tokenPrincipal(r.Context(), token)
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", resource_metadata="`+a.ResourceMetadataURL()+`"`)
				http.Error(w, `{"error":"Invalid or expired token."}`, http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
			return
		}
		c, err := r.Cookie(a.cookieName())
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		ctx := r.Context()
		var user store.User
		err = a.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
			var err error
			user, err = tx.SessionUser(ctx, hashToken(c.Value))
			return err
		})
		if errors.Is(err, store.ErrNotFound) {
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			http.Error(w, "session lookup failed", http.StatusInternalServerError)
			return
		}
		p, err := a.PrincipalFor(ctx, user)
		if err != nil {
			http.Error(w, "session lookup failed", http.StatusInternalServerError)
			return
		}
		ctx = context.WithValue(WithPrincipal(ctx, p), userKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if len(h) < 7 || !strings.EqualFold(h[:7], "bearer ") {
		return "", false
	}
	return strings.TrimSpace(h[7:]), true
}

// tokenPrincipal resolves an API token to its caller.
func (a *Auth) tokenPrincipal(ctx context.Context, token string) (store.Principal, error) {
	var p store.Principal
	var user store.User // set for OAuth tokens, which act as the full user
	var via string
	err := a.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		switch {
		case strings.HasPrefix(token, service.AgentTokenPrefix):
			sa, err := tx.ServiceAccountByToken(ctx, service.HashToken(token))
			p = sa.Principal()
			return err
		case strings.HasPrefix(token, service.PersonalTokenPrefix):
			// A personal token works in one org only, even for staff.
			u, org, id, err := tx.APITokenUser(ctx, service.HashToken(token))
			p = store.Principal{UserID: u.ID, Name: u.DisplayName(), Role: u.Role, OrgIDs: []int64{org},
				Via: fmt.Sprintf("personal_token:%d", id)}
			return err
		case strings.HasPrefix(token, service.OAuthTokenPrefix):
			u, client, err := tx.OAuthTokenUser(ctx, service.HashToken(token), "access")
			if err != nil {
				return err
			}
			user, via = u, "oauth:"+client
			return nil
		default:
			return store.ErrNotFound
		}
	})
	if err == nil && user.ID != 0 {
		p, err = a.PrincipalFor(ctx, user)
		p.Via = via
	}
	return p, err
}

func randomToken() string { return service.NewToken("") }

func hashToken(token string) []byte { return service.HashToken(token) }
