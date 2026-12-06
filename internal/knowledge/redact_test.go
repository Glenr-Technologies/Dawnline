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
