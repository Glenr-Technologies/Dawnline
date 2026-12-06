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
