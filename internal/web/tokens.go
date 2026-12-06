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

package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/glenr-technologies/dawnline/internal/auth"
	"github.com/glenr-technologies/dawnline/internal/store"
)

func (s *Server) tokensPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	s.renderTokens(w, r, p, "")
}

// renderTokens lists the caller's tokens. A new token is shown once.
func (s *Server) renderTokens(w http.ResponseWriter, r *http.Request, p store.Principal, newToken string) {
	tokens, err := s.svc.ListAPITokens(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	orgs, err := s.svc.ListOrgs(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	grants, err := s.svc.ListOAuthGrants(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "tokens", "API tokens", map[string]any{
		"Tokens": tokens, "Orgs": orgs, "Grants": grants, "NewToken": newToken,
		"MCPURL": s.cfg.BaseURL.String() + "/mcp",
	})
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request, p store.Principal) {
	org, _ := strconv.ParseInt(r.FormValue("org"), 10, 64)
	days, _ := strconv.Atoi(r.FormValue("days"))
	_, token, err := s.svc.CreateAPIToken(r.Context(), p, org, r.FormValue("name"), days)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderTokens(w, r, p, token)
}

func (s *Server) revokeToken(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if err := s.svc.RevokeAPIToken(r.Context(), p, pathID(r, "id")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/settings/tokens", "Token revoked.")
}

func (s *Server) revokeGrant(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if err := s.svc.RevokeOAuthGrant(r.Context(), p, r.FormValue("client")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/settings/tokens", "App disconnected.")
}

// authorizePage asks the signed-in user whether an MCP or API client may
// act as them.
func (s *Server) authorizePage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	req, err := s.auth.CheckAuthorize(r.Context(), r.URL.Query())
	if errors.Is(err, auth.ErrBadAuthorize) {
		s.render(w, r, http.StatusBadRequest, "error", "Invalid request", "The app sent an invalid sign-in request.")
		return
	}
	if err != nil {
		auth.ErrorRedirect(w, r, req, err.Error())
		return
	}
	w.Header().Set("Content-Security-Policy", strings.Replace(w.Header().Get("Content-Security-Policy"),
		"form-action 'self'", "form-action 'self' "+origin(req.RedirectURI), 1))
	s.render(w, r, http.StatusOK, "authorize", "Allow access", map[string]any{
		"Client": req.Client.Name, "Query": r.URL.RawQuery,
	})
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request, p store.Principal) {
	q := r.URL.Query()
	req, err := s.auth.CheckAuthorize(r.Context(), q)
	if errors.Is(err, auth.ErrBadAuthorize) {
		s.render(w, r, http.StatusBadRequest, "error", "Invalid request", "The app sent an invalid sign-in request.")
		return
	}
	if err != nil {
		auth.ErrorRedirect(w, r, req, err.Error())
		return
	}
	// The browser follows our redirect to the app after this form posts,
	// so the CSP must allow the app's address as a form target.
	w.Header().Set("Content-Security-Policy", strings.Replace(w.Header().Get("Content-Security-Policy"),
		"form-action 'self'", "form-action 'self' "+origin(req.RedirectURI), 1))
	if r.FormValue("decision") != "allow" {
		auth.ErrorRedirect(w, r, req, "access_denied")
		return
	}
	if err := s.auth.IssueCode(w, r, p, req); err != nil {
		s.fail(w, r, err)
	}
}

// origin returns the scheme and host of a URL, for a CSP source.
func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
