// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

// Package service holds the business rules. The web UI, the REST API and
// MCP all call these functions, so the rules are the same everywhere.
package service

import (
	"context"
	"errors"
	"fmt"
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
	store        *store.Store
	ticketPrefix string
}

// New returns a Service.
func New(st *store.Store, ticketPrefix string) *Service {
	return &Service{store: st, ticketPrefix: ticketPrefix}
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

// CreateOrg adds an org by hand. Admins only.
func (s *Service) CreateOrg(ctx context.Context, p store.Principal, name string) (store.Org, error) {
	if !p.IsAdmin() {
		return store.Org{}, ErrForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return store.Org{}, invalid("Org name is required.")
	}
	var org store.Org
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		if org, err = tx.CreateOrg(ctx, name); err != nil {
			return err
		}
		return tx.Audit(ctx, "org.created", &org.ID, nil, map[string]any{"name": name})
	})
	return org, err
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
