// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"strings"
	"testing"
)

func TestMarkdownIsSanitised(t *testing.T) {
	tests := []struct{ in, mustNot, must string }{
		{"<script>alert(1)</script>", "<script", ""},
		{"[x](javascript:alert(1))", "javascript:", ""},
		{"<img src=x onerror=alert(1)>", "onerror", ""},
		{"**bold**", "", "<strong>bold</strong>"},
		{"| a |\n|---|\n| b |", "", "<table>"},
	}
	for _, tt := range tests {
		got := string(markdown(tt.in))
		if tt.mustNot != "" && strings.Contains(got, tt.mustNot) {
			t.Errorf("markdown(%q) = %q, must not contain %q", tt.in, got, tt.mustNot)
		}
		if tt.must != "" && !strings.Contains(got, tt.must) {
			t.Errorf("markdown(%q) = %q, want %q", tt.in, got, tt.must)
		}
	}
}
