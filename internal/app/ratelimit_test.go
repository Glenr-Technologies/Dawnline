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
