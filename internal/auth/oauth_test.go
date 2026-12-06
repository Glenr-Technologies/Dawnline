// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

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
