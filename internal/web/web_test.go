// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package web

import "testing"

func TestInitials(t *testing.T) {
	tests := map[string]string{
		"Alice Acme":                "AA",
		"dana":                      "D",
		"Triage and drafting agent": "TA",
		"  ":                        "?",
		"émile zola":                "ÉZ",
	}
	for in, want := range tests {
		if got := initials(in); got != want {
			t.Errorf("initials(%q) = %q, want %q", in, got, want)
		}
	}
}
