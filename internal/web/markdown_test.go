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
