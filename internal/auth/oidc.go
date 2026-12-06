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

package auth

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// OIDC signs users in with the installation's identity provider, using the
// authorization code flow with PKCE, state and nonce.
type OIDC struct {
	auth     *Auth
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// NewOIDC discovers the provider. It fails if the issuer can't be reached.
func NewOIDC(ctx context.Context, a *Auth) (*OIDC, error) {
	c := a.cfg.OIDC
	provider, err := oidc.NewProvider(ctx, c.Issuer)
	if err != nil {
		return nil, err
	}
	return &OIDC{
		auth: a,
		oauth: oauth2.Config{
			ClientID:     c.ClientID,
			ClientSecret: c.ClientSecret,
			Endpoint:     provider.Endpoint(),
			RedirectURL:  a.cfg.BaseURL.String() + "/auth/callback",
			Scopes:       c.Scopes,
		},
		verifier: provider.Verifier(&oidc.Config{ClientID: c.ClientID}),
	}, nil
}

// loginState travels in a short-lived cookie between login and callback.
type loginState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Next     string `json:"r"`
}

const stateCookie = "login_state"

// Login sends the browser to the IdP.
func (o *OIDC) Login(w http.ResponseWriter, r *http.Request) {
	st := loginState{
		State:    randomToken(),
		Nonce:    randomToken(),
		Verifier: oauth2.GenerateVerifier(),
		Next:     LocalPath(r.URL.Query().Get("next")),
	}
	raw, _ := json.Marshal(st)
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookie,
		Value:    base64.RawURLEncoding.EncodeToString(raw),
		Path:     "/auth/",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   o.auth.secure(),
		SameSite: http.SameSiteLaxMode,
	})
	url := o.oauth.AuthCodeURL(st.State, oidc.Nonce(st.Nonce), oauth2.S256ChallengeOption(st.Verifier))
	http.Redirect(w, r, url, http.StatusFound)
}

// Callback finishes the sign-in and redirects to where the user started.
func (o *OIDC) Callback(w http.ResponseWriter, r *http.Request) {
	st, err := o.readState(r)
	if err != nil {
		http.Error(w, "Sign-in expired. Please try again.", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: stateCookie, Path: "/auth/", MaxAge: -1})

	if e := r.URL.Query().Get("error"); e != "" {
		http.Error(w, "Sign-in failed: "+e, http.StatusUnauthorized)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("state")), []byte(st.State)) != 1 {
		http.Error(w, "Sign-in state mismatch. Please try again.", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	tok, err := o.oauth.Exchange(ctx, r.URL.Query().Get("code"), oauth2.VerifierOption(st.Verifier))
	if err != nil {
		slog.Warn("oidc code exchange failed", "err", err)
		http.Error(w, "Sign-in failed.", http.StatusUnauthorized)
		return
	}
	rawID, ok := tok.Extra("id_token").(string)
	if !ok {
		http.Error(w, "Sign-in failed: no ID token.", http.StatusUnauthorized)
		return
	}
	idToken, err := o.verifier.Verify(ctx, rawID)
	if err != nil || idToken.Nonce != st.Nonce {
		slog.Warn("oidc ID token rejected", "err", err)
		http.Error(w, "Sign-in failed: invalid ID token.", http.StatusUnauthorized)
		return
	}

	var claims map[string]any
	if err := idToken.Claims(&claims); err != nil {
		http.Error(w, "Sign-in failed.", http.StatusUnauthorized)
		return
	}
	login := loginFromClaims(idToken.Subject, claims)
	login.Role = MapRole(o.auth.cfg.OIDC, claims)
	if login.Email == "" {
		http.Error(w, "Sign-in failed: the identity provider sent no email.", http.StatusUnauthorized)
		return
	}
	if err := o.auth.SignIn(w, r, login, MapOrgs(o.auth.cfg.OIDC, claims)); err != nil {
		slog.Error("sign-in failed", "err", err)
		http.Error(w, "Sign-in failed.", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, st.Next, http.StatusFound)
}

func (o *OIDC) readState(r *http.Request) (loginState, error) {
	var st loginState
	c, err := r.Cookie(stateCookie)
	if err != nil {
		return st, err
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(raw, &st); err != nil || st.State == "" {
		return st, errors.New("bad login state")
	}
	return st, nil
}

func loginFromClaims(subject string, claims map[string]any) store.Login {
	email, _ := claims["email"].(string)
	verified, _ := claims["email_verified"].(bool)
	name, _ := claims["name"].(string)
	return store.Login{Subject: subject, Email: email, EmailVerified: verified, Name: name}
}

// LocalPath returns p if it is a path on this site, or "/" otherwise.
// It stops open redirects through ?next=. Control characters are refused
// because browsers strip them, so "/\t/evil.example" would become
// "//evil.example".
func LocalPath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") ||
		strings.ContainsFunc(p, unicode.IsControl) {
		return "/"
	}
	return p
}
