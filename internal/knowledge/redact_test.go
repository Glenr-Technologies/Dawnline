// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package knowledge

import "testing"

func TestRedact(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Mail alice@example.com please", "Mail [email] please"},
		{"Server 10.0.0.12 is down", "Server [ip] is down"},
		{"Open https://acme.example.com/login now", "Open [url] now"},
		{"db.acme-test.internal refused", "[host] refused"},
		{"Order 12345678 failed", "Order [id] failed"},
		{"id 3f2a9c1e-1111-2222-3333-444455556666", "id [id]"},
		{"password: hunter22", "password: [secret]"},
		{"token sk-abcdefghijklmnop", "token [secret]"},
		{"Acme Test cannot log in, says Alice", "[redacted] cannot log in, says [redacted]"},
		{"Restart the service, then clear the cache.", "Restart the service, then clear the cache."},
	}
	for _, c := range cases {
		if got := Redact(c.in, "Acme Test", "Alice"); got != c.want {
			t.Errorf("Redact(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
