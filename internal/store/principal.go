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

import "slices"

// Role is a human user's role in the installation.
type Role string

// The roles a human user can have.
const (
	RoleCustomer Role = "customer"
	RoleAgent    Role = "agent"
	RoleAdmin    Role = "admin"
)

// Principal is the caller of a store or service function: a human user,
// an AI agent's service account, or the portal itself for background jobs.
type Principal struct {
	UserID           int64
	ServiceAccountID int64
	Name             string
	Role             Role

	// OrgIDs are the orgs the caller may touch, unless AllOrgs is set.
	OrgIDs  []int64
	AllOrgs bool

	// TicketTypes limits an AI agent to some ticket types. Empty means all.
	TicketTypes []string

	// System marks the portal's own background jobs.
	System bool

	// Via names the token a person called with, such as "oauth:<client>",
	// so the audit log shows when a script or AI client acted for them.
	// It is empty for a browser session.
	Via string
}

// System is the principal for background jobs such as the dispatcher.
func System() Principal {
	return Principal{Name: "system", System: true, AllOrgs: true}
}

// IsCustomer reports whether p is a customer user.
func (p Principal) IsCustomer() bool { return p.UserID != 0 && p.Role == RoleCustomer }

// IsHumanAgent reports whether p is support staff (agent or admin).
func (p Principal) IsHumanAgent() bool {
	return p.UserID != 0 && (p.Role == RoleAgent || p.Role == RoleAdmin)
}

// IsStaffToken reports whether p is support staff calling with a personal
// or OAuth token rather than from the web UI. That is how AI clients act
// for a person, so such callers may not post replies customers see.
func (p Principal) IsStaffToken() bool { return p.IsHumanAgent() && p.Via != "" }

// IsAdmin reports whether p is an installation admin.
func (p Principal) IsAdmin() bool { return p.UserID != 0 && p.Role == RoleAdmin }

// IsAIAgent reports whether p is an AI agent's service account.
func (p Principal) IsAIAgent() bool { return p.ServiceAccountID != 0 }

// IsStaff reports whether p may see internal notes and drafts.
func (p Principal) IsStaff() bool { return p.IsHumanAgent() || p.IsAIAgent() || p.System }

// SeesOrg reports whether p may touch org.
func (p Principal) SeesOrg(org int64) bool {
	return p.AllOrgs || slices.Contains(p.OrgIDs, org)
}

// SeesTicketType reports whether p may touch tickets of type t.
func (p Principal) SeesTicketType(t string) bool {
	return len(p.TicketTypes) == 0 || slices.Contains(p.TicketTypes, t)
}
