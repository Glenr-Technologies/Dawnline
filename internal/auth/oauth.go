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
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// The portal is the OAuth 2.1 authorization server for its own API and
// MCP endpoint, as the MCP authorization spec describes. Sign-in itself is
// handed to the installation's IdP through the normal session.

const (
	accessTTL  = time.Hour
	refreshTTL = 30 * 24 * time.Hour
)

// ResourceMetadata serves RFC 9728 protected resource metadata.
func (a *Auth) ResourceMetadata(w http.ResponseWriter, r *http.Request) {
	base := a.cfg.BaseURL.String()
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 base + "/mcp",
		"authorization_servers":    []string{base},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            a.cfg.Brand.Name,
	})
}

// ResourceMetadataURL is where clients find the metadata above.
func (a *Auth) ResourceMetadataURL() string {
	return a.cfg.BaseURL.String() + "/.well-known/oauth-protected-resource"
}

// ServerMetadata serves RFC 8414 authorization server metadata.
func (a *Auth) ServerMetadata(w http.ResponseWriter, r *http.Request) {
	base := a.cfg.BaseURL.String()
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/oauth/authorize",
		"token_endpoint":                        base + "/oauth/token",
		"registration_endpoint":                 base + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
	})
}

// Register handles dynamic client registration (RFC 7591). Every client
// is public and must use PKCE.
func (a *Auth) Register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "Body must be JSON.")
		return
	}
	if len(in.RedirectURIs) == 0 || len(in.RedirectURIs) > 10 {
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "Give between 1 and 10 redirect_uris.")
		return
	}
	for _, u := range in.RedirectURIs {
		if !validRedirect(u) {
			oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "Redirect URIs must be https, or http on localhost.")
			return
		}
	}
	name := strings.TrimSpace(in.ClientName)
	if name == "" {
		name = "MCP client"
	}
	if len(name) > 100 {
		name = name[:100]
	}
	c := store.OAuthClient{ID: service.NewToken("dlc_"), Name: name, RedirectURIs: in.RedirectURIs}
	err := a.store.Tx(r.Context(), store.System(), func(tx *store.Tx) error {
		return tx.CreateOAuthClient(r.Context(), c)
	})
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  c.ID,
		"client_name":                c.Name,
		"redirect_uris":              c.RedirectURIs,
		"token_endpoint_auth_method": "none",
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
	})
}

// validRedirect allows https, and plain http only for loopback addresses
// used by desktop clients.
func validRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Fragment != "" {
		return false
	}
	host := u.Hostname()
	loopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	return u.Scheme == "https" || (u.Scheme == "http" && loopback)
}

// AuthorizeRequest is a checked /oauth/authorize request.
type AuthorizeRequest struct {
	Client        store.OAuthClient
	RedirectURI   string
	State         string
	CodeChallenge string
}

// ErrBadAuthorize means the request can't be redirected back safely, so
// the error must be shown to the user instead.
var ErrBadAuthorize = errors.New("invalid authorization request")

// CheckAuthorize validates an authorization request's parameters.
func (a *Auth) CheckAuthorize(ctx context.Context, q url.Values) (AuthorizeRequest, error) {
	var req AuthorizeRequest
	err := a.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		var err error
		req.Client, err = tx.GetOAuthClient(ctx, q.Get("client_id"))
		return err
	})
	if err != nil {
		return req, ErrBadAuthorize
	}
	req.RedirectURI = q.Get("redirect_uri")
	if !slices.Contains(req.Client.RedirectURIs, req.RedirectURI) {
		return req, ErrBadAuthorize
	}
	req.State = q.Get("state")
	req.CodeChallenge = q.Get("code_challenge")
	switch {
	case q.Get("response_type") != "code":
		return req, errors.New("unsupported_response_type")
	case req.CodeChallenge == "" || q.Get("code_challenge_method") != "S256":
		return req, errors.New("invalid_request: PKCE with S256 is required")
	case q.Get("resource") != "" && !a.knownResource(q.Get("resource")):
		return req, errors.New("invalid_target")
	}
	return req, nil
}

func (a *Auth) knownResource(r string) bool {
	base := a.cfg.BaseURL.String()
	return strings.TrimRight(r, "/") == base+"/mcp" || strings.TrimRight(r, "/") == base
}

// ErrorRedirect sends an OAuth error back to the client.
func ErrorRedirect(w http.ResponseWriter, r *http.Request, req AuthorizeRequest, code string) {
	u, _ := url.Parse(req.RedirectURI)
	q := u.Query()
	q.Set("error", code)
	if req.State != "" {
		q.Set("state", req.State)
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// IssueCode creates an authorization code for the signed-in user and
// redirects back to the client.
func (a *Auth) IssueCode(w http.ResponseWriter, r *http.Request, p store.Principal, req AuthorizeRequest) error {
	code := service.NewToken("")
	err := a.store.Tx(r.Context(), p, func(tx *store.Tx) error {
		err := tx.CreateOAuthCode(r.Context(), service.HashToken(code), store.OAuthCode{
			ClientID: req.Client.ID, RedirectURI: req.RedirectURI, CodeChallenge: req.CodeChallenge,
		})
		if err != nil {
			return err
		}
		return tx.Audit(r.Context(), "oauth.authorized", nil, nil, map[string]any{"client_id": req.Client.ID, "client": req.Client.Name})
	})
	if err != nil {
		return err
	}
	u, _ := url.Parse(req.RedirectURI)
	q := u.Query()
	q.Set("code", code)
	if req.State != "" {
		q.Set("state", req.State)
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
	return nil
}

// Token is the token endpoint: it trades a code or a refresh token for
// a new access token and refresh token.
func (a *Auth) Token(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "")
		return
	}
	ctx := r.Context()
	var userID int64
	clientID := r.PostForm.Get("client_id")

	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		var code store.OAuthCode
		err := a.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
			var err error
			code, err = tx.TakeOAuthCode(ctx, service.HashToken(r.PostForm.Get("code")))
			return err
		})
		if err != nil || code.ClientID != clientID || code.RedirectURI != r.PostForm.Get("redirect_uri") ||
			!pkceMatches(r.PostForm.Get("code_verifier"), code.CodeChallenge) {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "The code is invalid, used or expired.")
			return
		}
		userID = code.UserID

	case "refresh_token":
		hash := service.HashToken(r.PostForm.Get("refresh_token"))
		err := a.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
			u, owner, err := tx.OAuthTokenUser(ctx, hash, "refresh")
			if err != nil || owner != clientID {
				return store.ErrNotFound
			}
			userID = u.ID
			// Refresh tokens rotate: each one works once.
			return tx.RevokeOAuthToken(ctx, hash)
		})
		if err != nil {
			oauthError(w, http.StatusBadRequest, "invalid_grant", "The refresh token is invalid or expired.")
			return
		}

	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "")
		return
	}

	access, refresh := service.NewToken(service.OAuthTokenPrefix), service.NewToken(service.OAuthTokenPrefix)
	now := time.Now()
	err := a.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		if err := tx.CreateOAuthToken(ctx, service.HashToken(access), "access", clientID, userID, now.Add(accessTTL)); err != nil {
			return err
		}
		return tx.CreateOAuthToken(ctx, service.HashToken(refresh), "refresh", clientID, userID, now.Add(refreshTTL))
	})
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"token_type":    "Bearer",
		"expires_in":    int(accessTTL.Seconds()),
		"refresh_token": refresh,
	})
}

// pkceMatches checks an S256 code verifier against its challenge.
func pkceMatches(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	got := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(got), []byte(challenge)) == 1
}

func oauthError(w http.ResponseWriter, status int, code, desc string) {
	body := map[string]string{"error": code}
	if desc != "" {
		body["error_description"] = desc
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
