// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

// Package app wires the portal together: config, store, services and HTTP.
package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/glenr-technologies/dawnline/internal/config"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// App is a running portal.
type App struct {
	cfg   *config.Config
	store *store.Store
	log   *slog.Logger
	mux   *http.ServeMux
}

// New builds the portal.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *App {
	a := &App{cfg: cfg, store: st, log: log, mux: http.NewServeMux()}
	a.mux.HandleFunc("GET /healthz", a.healthz)
	a.mux.HandleFunc("GET /readyz", a.readyz)
	return a
}

// Handler returns the root HTTP handler.
func (a *App) Handler() http.Handler { return a.mux }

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
