// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package events

import (
	"testing"
	"time"
)

func TestBackoff(t *testing.T) {
	want := map[int]time.Duration{1: 30 * time.Second, 2: time.Minute, 3: 2 * time.Minute, 20: time.Hour}
	for n, d := range want {
		if got := backoff(n); got != d {
			t.Errorf("backoff(%d) = %v, want %v", n, got, d)
		}
	}
}
