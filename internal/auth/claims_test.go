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
	"encoding/json"
	"reflect"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/config"
	"github.com/glenr-technologies/dawnline/internal/store"
)

var oidcCfg = config.OIDC{
	OrgClaim: "orgs", OrgIDField: "id", OrgNameField: "name",
	RoleClaim: "groups", AgentValues: []string{"support-agents"}, AdminValues: []string{"support-admins"},
}

func claims(t *testing.T, js string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(js), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMapRole(t *testing.T) {
	tests := []struct {
		claims string
		want   store.Role
	}{
		{`{}`, store.RoleCustomer},
		{`{"groups": ["staff"]}`, store.RoleCustomer},
		{`{"groups": ["support-agents"]}`, store.RoleAgent},
		{`{"groups": "support-agents"}`, store.RoleAgent},
		{`{"groups": ["support-agents", "support-admins"]}`, store.RoleAdmin},
	}
	for _, tt := range tests {
		if got := MapRole(oidcCfg, claims(t, tt.claims)); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.claims, got, tt.want)
		}
	}
}

func TestMapOrgs(t *testing.T) {
	tests := []struct {
		claims string
		want   []store.OrgRef
	}{
		{`{}`, nil},
		{`{"orgs": ["acme"]}`, []store.OrgRef{{ExternalID: "acme", Name: "acme"}}},
		{`{"orgs": "acme"}`, []store.OrgRef{{ExternalID: "acme", Name: "acme"}}},
		{
			`{"orgs": [{"id": "o1", "name": "Acme Test"}, {"id": 2}, {"name": "no id"}]}`,
			[]store.OrgRef{{ExternalID: "o1", Name: "Acme Test"}, {ExternalID: "2", Name: "2"}},
		},
		{`{"orgs": {"id": "o1", "name": "Acme Test"}}`, []store.OrgRef{{ExternalID: "o1", Name: "Acme Test"}}},
	}
	for _, tt := range tests {
		if got := MapOrgs(oidcCfg, claims(t, tt.claims)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.claims, got, tt.want)
		}
	}
}
