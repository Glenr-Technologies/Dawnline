// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/config"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

func TestHealthEndpoints(t *testing.T) {
	a := New(&config.Config{}, testdb.New(t), slog.New(slog.DiscardHandler))
	for _, path := range []string{"/healthz", "/readyz"} {
		rec := httptest.NewRecorder()
		a.Handler().ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
}
