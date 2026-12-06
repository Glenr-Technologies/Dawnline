// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package auth

import "testing"

func TestLocalPathStopsOpenRedirects(t *testing.T) {
	tests := map[string]string{
		"":                     "/",
		"/tickets/4":           "/tickets/4",
		"https://evil.example": "/",
		"//evil.example":       "/",
		"/\\evil.example":      "/",
		"tickets":              "/",
		"/tickets?q=a b":       "/tickets?q=a b",
		// Browsers drop tabs and newlines, which turns these into //evil.example.
		"/\t/evil.example": "/",
		"/\n/evil.example": "/",
		"/\r/evil.example": "/",
	}
	for in, want := range tests {
		if got := LocalPath(in); got != want {
			t.Errorf("LocalPath(%q) = %q, want %q", in, got, want)
		}
	}
}
