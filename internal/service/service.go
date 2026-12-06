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

// Package service holds the business rules. The web UI, the REST API and
// MCP all call these functions, so the rules are the same everywhere.
package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// ErrNotFound means the thing does not exist or the caller may not see it.
var ErrNotFound = store.ErrNotFound

// ErrForbidden means the caller can see the thing but may not do this to it.
var ErrForbidden = errors.New("forbidden")

// InvalidError is a problem with the caller's input. Its message is safe
// to show to the caller.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

func invalid(format string, args ...any) error {
	return &InvalidError{Msg: fmt.Sprintf(format, args...)}
}

// Service is the business layer.
type Service struct {
	store *store.Store
}

// New returns a Service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Store returns the underlying store, for read-only helpers in callers.
func (s *Service) Store() *store.Store { return s.store }

// ListOrgs returns the orgs the caller can see.
func (s *Service) ListOrgs(ctx context.Context, p store.Principal) ([]store.Org, error) {
	var orgs []store.Org
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		orgs, err = tx.ListOrgs(ctx)
		return err
	})
	return orgs, err
}

// GetOrg returns an org with its members. Members are listed for staff only.
func (s *Service) GetOrg(ctx context.Context, p store.Principal, id int64) (store.Org, []store.User, error) {
	var org store.Org
	var members []store.User
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		if org, err = tx.GetOrg(ctx, id); err != nil {
			return err
		}
		if p.IsHumanAgent() {
			members, err = tx.OrgMembers(ctx, id)
		}
		return err
	})
	return org, members, err
}

// CreateOrg adds an org by hand. A blank ticket prefix is made from the
// name. Admins only.
func (s *Service) CreateOrg(ctx context.Context, p store.Principal, name, prefix string) (store.Org, error) {
	if !p.IsAdmin() {
		return store.Org{}, ErrForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return store.Org{}, invalid("Org name is required.")
	}
	prefix = strings.ToUpper(strings.TrimSpace(prefix))
	if prefix != "" {
		if err := checkPrefix(prefix); err != nil {
			return store.Org{}, err
		}
	}
	var org store.Org
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		if org, err = tx.CreateOrg(ctx, name, prefix); err != nil {
			return prefixError(err, prefix)
		}
		return tx.Audit(ctx, "org.created", &org.ID, nil, map[string]any{"name": name, "ticket_prefix": org.TicketPrefix})
	})
	return org, err
}

// validPrefix is a ticket prefix: 2 to 10 capital letters and digits,
// starting with a letter.
var validPrefix = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)

func checkPrefix(prefix string) error {
	if !validPrefix.MatchString(prefix) {
		return invalid("The ticket prefix must be 2 to 10 letters or digits and start with a letter.")
	}
	if store.OffensivePrefix(prefix) {
		return invalid("That ticket prefix isn't allowed. Choose another.")
	}
	return nil
}

func prefixError(err error, prefix string) error {
	if errors.Is(err, store.ErrPrefixTaken) {
		return invalid("Another org already uses the prefix %s.", prefix)
	}
	return err
}

// SetTicketPrefix changes an org's ticket prefix. It is fixed once the
// org has a ticket, so references people have seen keep working.
// Admins only.
func (s *Service) SetTicketPrefix(ctx context.Context, p store.Principal, orgID int64, prefix string) error {
	if !p.IsAdmin() {
		return ErrForbidden
	}
	prefix = strings.ToUpper(strings.TrimSpace(prefix))
	if err := checkPrefix(prefix); err != nil {
		return err
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		org, err := tx.GetOrg(ctx, orgID)
		if err != nil {
			return err
		}
		if org.TicketPrefix == prefix {
			return nil
		}
		if org.TicketCount > 0 {
			return invalid("%s already has tickets, so its prefix can't change.", org.Name)
		}
		if _, err := tx.SetTicketPrefix(ctx, orgID, prefix); err != nil {
			return prefixError(err, prefix)
		}
		return tx.Audit(ctx, "org.prefix_changed", &orgID, nil, map[string]any{"from": org.TicketPrefix, "to": prefix})
	})
}

// AddMember adds a person to an org by email. Admins only.
func (s *Service) AddMember(ctx context.Context, p store.Principal, orgID int64, email string) error {
	if !p.IsAdmin() {
		return ErrForbidden
	}
	email = strings.TrimSpace(email)
	if !strings.Contains(email, "@") {
		return invalid("Enter a valid email address.")
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if _, err := tx.GetOrg(ctx, orgID); err != nil {
			return err
		}
		u, err := tx.AddMember(ctx, orgID, email)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, "org.member_added", &orgID, nil, map[string]any{"user_id": u.ID})
	})
}

// RemoveMember takes a person out of an org. Admins only.
func (s *Service) RemoveMember(ctx context.Context, p store.Principal, orgID, userID int64) error {
	if !p.IsAdmin() {
		return ErrForbidden
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if err := tx.RemoveMember(ctx, orgID, userID); err != nil {
			return err
		}
		return tx.Audit(ctx, "org.member_removed", &orgID, nil, map[string]any{"user_id": userID})
	})
}
