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
