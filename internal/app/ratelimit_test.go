// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package app

import "testing"

func TestLimiterIsPerCaller(t *testing.T) {
	l := newLimiter(1, 3)
	for i := range 3 {
		if !l.allow("user:1") {
			t.Fatalf("request %d refused inside the burst", i)
		}
	}
	if l.allow("user:1") {
		t.Error("request past the burst allowed")
	}
	if !l.allow("user:2") {
		t.Error("another user was limited too")
	}
}
