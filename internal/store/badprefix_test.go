// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package store

import "testing"

func TestOffensivePrefix(t *testing.T) {
	for _, p := range []string{"FUK", "FUCKUP", "suck", "SUCKIT", "NIGA", "N1GA", "NIGGA2", "SH1T", "ASS", "ASS2", "SEX", "KKK"} {
		if !OffensivePrefix(p) {
			t.Errorf("%s should be blocked", p)
		}
	}
	for _, p := range []string{"ACME", "GLOBEX", "CLASS", "ASSET", "SUSSEX", "SHELL", "SHOE", "SPICE", "ORG2", "INITEC"} {
		if OffensivePrefix(p) {
			t.Errorf("%s should be allowed", p)
		}
	}
}
