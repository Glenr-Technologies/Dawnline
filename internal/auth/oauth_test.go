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

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

func TestPKCE(t *testing.T) {
	verifier := strings.Repeat("a", 43)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if !pkceMatches(verifier, challenge) {
		t.Error("matching verifier rejected")
	}
	if pkceMatches(strings.Repeat("b", 43), challenge) {
		t.Error("wrong verifier accepted")
	}
	if pkceMatches("short", challenge) {
		t.Error("too-short verifier accepted")
	}
}

func TestValidRedirect(t *testing.T) {
	for uri, want := range map[string]bool{
		"https://app.example.com/cb": true,
		"http://localhost:33418/cb":  true,
		"http://127.0.0.1/cb":        true,
		"http://app.example.com/cb":  false,
		"https://app.example.com/#x": false,
		"javascript:alert(1)":        false,
		"/relative":                  false,
	} {
		if got := validRedirect(uri); got != want {
			t.Errorf("validRedirect(%q) = %v, want %v", uri, got, want)
		}
	}
}
