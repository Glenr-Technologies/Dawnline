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

// Package app wires the portal together: config, store, services and HTTP.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/glenr-technologies/dawnline/internal/api"
	"github.com/glenr-technologies/dawnline/internal/assistant"
	"github.com/glenr-technologies/dawnline/internal/auth"
	"github.com/glenr-technologies/dawnline/internal/config"
	"github.com/glenr-technologies/dawnline/internal/events"
	"github.com/glenr-technologies/dawnline/internal/mail"
	"github.com/glenr-technologies/dawnline/internal/mcp"
	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/web"
)

// App is a running portal.
type App struct {
	cfg     *config.Config
	store   *store.Store
	log     *slog.Logger
	svc     *service.Service
	auth    *auth.Auth
	handler http.Handler

	dispatcher *events.Dispatcher
	mcp        *mcp.Server
	assistant  *assistant.Assistant // nil when off
	mailer     *mail.Notifier       // nil without SMTP

	// refresh asks the knowledge job to fetch now.
	refresh chan struct{}
}

// Version is the portal's version, set at build time with -ldflags.
var Version = "dev"

// New builds the portal. It reaches the identity provider when one is set.
func New(ctx context.Context, cfg *config.Config, st *store.Store, log *slog.Logger) (*App, error) {
	a := &App{cfg: cfg, store: st, log: log, refresh: make(chan struct{}, 1)}
	a.svc = service.New(st)
	a.auth = auth.New(cfg, st)
	a.dispatcher = &events.Dispatcher{
		Store: st, BaseURL: cfg.BaseURL.String(), Log: log,
		Client: &http.Client{Timeout: 15 * time.Second},
	}

	if cfg.Assistant.Enabled {
		llm, err := assistant.NewLLM(cfg.Assistant, &http.Client{Timeout: 2 * time.Minute})
		if err != nil {
			return nil, err
		}
		a.assistant = assistant.New(a.svc, llm)
	}

	if cfg.SMTP.Enabled() {
		a.mailer = &mail.Notifier{
			Store: st, BaseURL: cfg.BaseURL.String(), Brand: cfg.Brand.Name, SupportEmail: cfg.Brand.SupportEmail,
			Sender: &mail.SMTP{Cfg: cfg.SMTP, FromName: cfg.Brand.Name},
		}
	}

	var oidc *auth.OIDC
	if cfg.OIDC.Issuer != "" {
		var err error
		if oidc, err = auth.NewOIDC(ctx, a.auth); err != nil {
			return nil, fmt.Errorf("oidc discovery: %w", err)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.healthz)
	mux.HandleFunc("GET /readyz", a.readyz)
	mux.HandleFunc("GET /brand-colour.css", a.brandColour)
	ui := web.New(cfg, a.svc, a.auth, oidc, log)
	ui.RefreshKnowledge = a.RefreshKnowledge
	ui.Register(mux)
	api.New(a.svc, cfg.BaseURL.String(), log).Register(mux)

	a.mcp = mcp.New(a.svc, a.auth, Version, log)
	mux.Handle("/mcp", a.mcp)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", a.auth.ResourceMetadata)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", a.auth.ResourceMetadata)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", a.auth.ServerMetadata)
	mux.HandleFunc("POST /oauth/register", a.auth.Register)
	mux.HandleFunc("POST /oauth/token", a.auth.Token)

	// Requests run through these from the outside in.
	var h http.Handler = mux
	h = a.rateLimit(newLimiter(10, 60), h)
	h = a.auth.Middleware(h)
	h = http.NewCrossOriginProtection().Handler(h)
	h = securityHeaders(h)
	h = a.logRequests(h)
	a.handler = h
	return a, nil
}

// Handler returns the root HTTP handler.
func (a *App) Handler() http.Handler { return a.handler }

// Service returns the service layer, for tests and background jobs.
func (a *App) Service() *service.Service { return a.svc }

// healthz says the process is up. It does not touch the database.
func (a *App) healthz(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("ok\n"))
}

// readyz says the portal can serve traffic, which needs the database.
func (a *App) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.store.Ping(ctx); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok\n"))
}

// brandColour serves the installation's colour as CSS, so pages need no
// inline styles and the CSP can forbid them.
func (a *App) brandColour(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css")
	w.Header().Set("Cache-Control", "max-age=300")
	// Both colours are checked as hex at start-up, so they are safe in CSS.
	fmt.Fprintf(w, ":root { --brand: %s; --nav: %s; }\n", a.cfg.Brand.Color, a.cfg.Brand.NavColor)
}
