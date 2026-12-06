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
	"fmt"
	"slices"

	"github.com/glenr-technologies/dawnline/internal/config"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// MapRole picks the user's role from the configured role claim.
// Admin wins over agent. Everyone else is a customer.
func MapRole(c config.OIDC, claims map[string]any) store.Role {
	values := stringList(claims[c.RoleClaim])
	switch {
	case anyIn(values, c.AdminValues):
		return store.RoleAdmin
	case anyIn(values, c.AgentValues):
		return store.RoleAgent
	default:
		return store.RoleCustomer
	}
}

// MapOrgs reads org memberships from the configured org claim.
// The claim may hold a list of org IDs, or a list of objects with an ID
// field and a name field. A single value is treated as a list of one.
func MapOrgs(c config.OIDC, claims map[string]any) []store.OrgRef {
	raw := claims[c.OrgClaim]
	items, ok := raw.([]any)
	if !ok && raw != nil {
		items = []any{raw}
	}
	var orgs []store.OrgRef
	for _, item := range items {
		var ref store.OrgRef
		switch v := item.(type) {
		case string:
			ref = store.OrgRef{ExternalID: v, Name: v}
		case map[string]any:
			ref.ExternalID = scalar(v[c.OrgIDField])
			ref.Name = scalar(v[c.OrgNameField])
			if ref.Name == "" {
				ref.Name = ref.ExternalID
			}
		}
		if ref.ExternalID != "" {
			orgs = append(orgs, ref)
		}
	}
	return orgs
}

func stringList(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// scalar turns a string or number claim into a string.
func scalar(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return fmt.Sprint(v)
	}
	return ""
}

func anyIn(values, wanted []string) bool {
	for _, v := range values {
		if slices.Contains(wanted, v) {
			return true
		}
	}
	return false
}
