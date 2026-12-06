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

package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// Limits on what people type.
const (
	maxTitle = 200
	maxBody  = 20000
)

// StatusGroups are the status filters offered to callers.
var StatusGroups = map[string][]string{
	"active":   {"new", "open", "waiting"},
	"resolved": {"resolved"},
	"closed":   {"closed"},
	"all":      nil,
}

// TicketInput is a new ticket as a caller submits it.
type TicketInput struct {
	OrgID       int64 // may be 0 for a caller with exactly one org
	Title       string
	Description string
	Type        string
	Priority    string
	Source      string // ui, api or mcp
	FollowUpOf  string // ref of a closed ticket, or ""
}

// CreateTicket opens a ticket. Customers and human agents may create
// tickets; AI agents may not.
func (s *Service) CreateTicket(ctx context.Context, p store.Principal, in TicketInput) (store.Ticket, error) {
	if p.UserID == 0 {
		return store.Ticket{}, ErrForbidden
	}
	if in.OrgID == 0 && len(p.OrgIDs) == 1 {
		in.OrgID = p.OrgIDs[0]
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Type = strings.ToLower(in.Type)
	in.Priority = strings.ToUpper(in.Priority)
	switch {
	case in.OrgID == 0:
		return store.Ticket{}, invalid("Choose an org.")
	case in.Title == "":
		return store.Ticket{}, invalid("Title is required.")
	case utf8.RuneCountInString(in.Title) > maxTitle:
		return store.Ticket{}, invalid("Title must be at most %d characters.", maxTitle)
	case in.Description == "":
		return store.Ticket{}, invalid("Description is required.")
	case utf8.RuneCountInString(in.Description) > maxBody:
		return store.Ticket{}, invalid("Description must be at most %d characters.", maxBody)
	case !slices.Contains(store.TicketTypes, in.Type):
		return store.Ticket{}, invalid("Type must be question, incident or request.")
	case !slices.Contains(store.Priorities, in.Priority):
		return store.Ticket{}, invalid("Priority must be P1, P2, P3 or P4.")
	case in.Source != "ui" && in.Source != "api" && in.Source != "mcp":
		return store.Ticket{}, fmt.Errorf("service: unknown ticket source %q", in.Source)
	}

	var t store.Ticket
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if _, err := tx.GetOrg(ctx, in.OrgID); err != nil {
			return err
		}
		n := store.NewTicket{
			OrgID: in.OrgID, Title: in.Title, Description: in.Description, Type: in.Type,
			Priority: in.Priority, RequesterID: p.UserID, Source: in.Source,
		}
		if in.FollowUpOf != "" {
			prev, err := tx.GetTicketByRef(ctx, in.FollowUpOf)
			if err != nil {
				return err
			}
			if prev.OrgID != in.OrgID {
				return invalid("A follow-up must be in the same org as the ticket it follows.")
			}
			n.FollowUpOf = &prev.ID
		}
		var err error
		if t, err = tx.CreateTicket(ctx, n); err != nil {
			return err
		}
		if err := tx.Audit(ctx, "ticket.created", &t.OrgID, &t.ID, map[string]any{"ref": t.Ref}); err != nil {
			return err
		}
		return s.emit(ctx, tx, "ticket.created", t, nil)
	})
	return t, err
}

// ListTickets returns the caller's tickets matching f.
func (s *Service) ListTickets(ctx context.Context, p store.Principal, f store.TicketFilter) ([]store.Ticket, error) {
	var out []store.Ticket
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListTickets(ctx, f)
		return err
	})
	return out, err
}

// TicketView is a ticket with what the caller may see of its thread.
type TicketView struct {
	Ticket   store.Ticket
	Comments []store.Comment
}

// GetTicket returns a ticket by ref with its comments.
func (s *Service) GetTicket(ctx context.Context, p store.Principal, ref string) (TicketView, error) {
	var v TicketView
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		if v.Ticket, err = tx.GetTicketByRef(ctx, ref); err != nil {
			return err
		}
		v.Comments, err = tx.ListComments(ctx, v.Ticket.ID)
		return err
	})
	return v, err
}

// Reply adds a public reply. Customers and human agents may reply; AI
// agents must propose a draft instead.
//
// A customer reply moves a waiting ticket back to open and reopens a
// resolved one. Closed tickets take no replies: open a follow-up instead.
func (s *Service) Reply(ctx context.Context, p store.Principal, ref string, body string) (store.Comment, error) {
	// A staff reply reaches the customer, so a person writes it in the web
	// UI. A script or AI client holding their token proposes nothing here.
	if p.UserID == 0 || p.IsStaffToken() {
		return store.Comment{}, ErrForbidden
	}
	body, err := checkBody(body)
	if err != nil {
		return store.Comment{}, err
	}
	var c store.Comment
	err = s.store.Tx(ctx, p, func(tx *store.Tx) error {
		t, err := tx.GetTicketByRef(ctx, ref)
		if err != nil {
			return err
		}
		if t.Status == "closed" {
			return invalid("This ticket is closed. Open a follow-up ticket instead.")
		}
		c, err = tx.AddComment(ctx, store.NewComment{TicketID: t.ID, OrgID: t.OrgID, Kind: "public", Body: body})
		if err != nil {
			return err
		}
		if err := s.recordComment(ctx, tx, t, c); err != nil {
			return err
		}
		next := nextStatusAfterReply(t.Status, p.IsCustomer())
		if next == t.Status {
			return nil
		}
		return s.setStatus(ctx, tx, t, next)
	})
	return c, err
}

// nextStatusAfterReply is the status a ticket moves to when someone replies.
func nextStatusAfterReply(status string, fromCustomer bool) string {
	switch {
	case fromCustomer && (status == "waiting" || status == "resolved"):
		return "open"
	case !fromCustomer && status == "new":
		return "open"
	}
	return status
}

// Reopen moves a resolved ticket back to open.
func (s *Service) Reopen(ctx context.Context, p store.Principal, ref string) error {
	if p.UserID == 0 {
		return ErrForbidden
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		t, err := tx.GetTicketByRef(ctx, ref)
		if err != nil {
			return err
		}
		if t.Status != "resolved" {
			return invalid("Only resolved tickets can be reopened.")
		}
		return s.setStatus(ctx, tx, t, "open")
	})
}

// setStatus changes a ticket's status and records it.
func (s *Service) setStatus(ctx context.Context, tx *store.Tx, t store.Ticket, status string) error {
	if err := tx.SetTicketStatus(ctx, t.ID, status); err != nil {
		return err
	}
	if err := tx.Audit(ctx, "ticket.status_changed", &t.OrgID, &t.ID, map[string]any{"from": t.Status, "to": status}); err != nil {
		return err
	}
	from := t.Status
	t.Status = status
	return s.emit(ctx, tx, "ticket.status_changed", t, map[string]any{"previous_status": from})
}

// AutoClose closes tickets that have been resolved for longer than after.
// It runs as the portal itself.
func (s *Service) AutoClose(ctx context.Context, after time.Duration) (int, error) {
	var closed []store.Ticket
	err := s.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		var err error
		if closed, err = tx.CloseResolvedBefore(ctx, time.Now().Add(-after)); err != nil {
			return err
		}
		for _, t := range closed {
			err := tx.Audit(ctx, "ticket.status_changed", &t.OrgID, &t.ID,
				map[string]any{"from": "resolved", "to": "closed", "reason": "auto-close"})
			if err != nil {
				return err
			}
			if err := s.emit(ctx, tx, "ticket.status_changed", t, map[string]any{"previous_status": "resolved"}); err != nil {
				return err
			}
		}
		return nil
	})
	return len(closed), err
}

func checkBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return "", invalid("Write a message first.")
	}
	if utf8.RuneCountInString(body) > maxBody {
		return "", invalid("Messages must be at most %d characters.", maxBody)
	}
	return body, nil
}

// TicketUpdate is an agent's change to a ticket. Empty fields stay as they are.
type TicketUpdate struct {
	Status     string
	Priority   string
	Type       string
	AssigneeID *int64 // 0 clears the assignee
}

// UpdateTicket lets a human agent change status, priority, type and
// assignee. Closed tickets are final.
func (s *Service) UpdateTicket(ctx context.Context, p store.Principal, ref string, u TicketUpdate) error {
	if !p.IsHumanAgent() {
		return ErrForbidden
	}
	if u.Status != "" && !slices.Contains(store.Statuses, u.Status) {
		return invalid("Unknown status.")
	}
	if u.Priority != "" && !slices.Contains(store.Priorities, u.Priority) {
		return invalid("Priority must be P1, P2, P3 or P4.")
	}
	if u.Type != "" && !slices.Contains(store.TicketTypes, u.Type) {
		return invalid("Type must be question, incident or request.")
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		return s.updateTicket(ctx, tx, ref, u)
	})
}

// updateTicket applies u inside an existing transaction.
func (s *Service) updateTicket(ctx context.Context, tx *store.Tx, ref string, u TicketUpdate) error {
	t, err := tx.GetTicketByRef(ctx, ref)
	if err != nil {
		return err
	}
	if t.Status == "closed" {
		return invalid("This ticket is closed and can't be changed.")
	}

	var c store.TicketChanges
	changed := map[string]any{}
	if u.Priority != "" && u.Priority != t.Priority {
		c.Priority, changed["priority"] = &u.Priority, u.Priority
	}
	if u.Type != "" && u.Type != t.Type {
		c.Type, changed["type"] = &u.Type, u.Type
	}
	if u.AssigneeID != nil && *u.AssigneeID != deref(t.AssigneeID) {
		if *u.AssigneeID != 0 {
			a, err := tx.GetUser(ctx, *u.AssigneeID)
			if err != nil || (a.Role != store.RoleAgent && a.Role != store.RoleAdmin) {
				return invalid("Tickets can only be assigned to support agents.")
			}
		}
		c.AssigneeID, changed["assignee_id"] = u.AssigneeID, *u.AssigneeID
	}
	if len(changed) > 0 {
		if err := tx.UpdateTicket(ctx, t.ID, c); err != nil {
			return err
		}
		if err := tx.Audit(ctx, "ticket.updated", &t.OrgID, &t.ID, changed); err != nil {
			return err
		}
		if t, err = tx.GetTicket(ctx, t.ID); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, "ticket.updated", t, map[string]any{"changed": keys(changed)}); err != nil {
			return err
		}
	}
	if u.Status != "" && u.Status != t.Status {
		return s.setStatus(ctx, tx, t, u.Status)
	}
	return nil
}

// AddNote adds an internal note. Only staff may: human agents and AI agents.
// Customers never see notes.
func (s *Service) AddNote(ctx context.Context, p store.Principal, ref string, body string) (store.Comment, error) {
	if !p.IsHumanAgent() && !p.IsAIAgent() {
		return store.Comment{}, ErrForbidden
	}
	body, err := checkBody(body)
	if err != nil {
		return store.Comment{}, err
	}
	var c store.Comment
	err = s.store.Tx(ctx, p, func(tx *store.Tx) error {
		t, err := tx.GetTicketByRef(ctx, ref)
		if err != nil {
			return err
		}
		c, err = tx.AddComment(ctx, store.NewComment{TicketID: t.ID, OrgID: t.OrgID, Kind: "internal", Body: body})
		if err != nil {
			return err
		}
		return s.recordComment(ctx, tx, t, c)
	})
	return c, err
}

// ListAgents returns the people tickets can be assigned to.
func (s *Service) ListAgents(ctx context.Context, p store.Principal) ([]store.User, error) {
	if !p.IsHumanAgent() {
		return nil, ErrForbidden
	}
	var out []store.User
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListAgents(ctx)
		return err
	})
	return out, err
}

// ListAudit returns a page of the audit log. Admins only.
func (s *Service) ListAudit(ctx context.Context, p store.Principal, before int64) ([]store.AuditEntry, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	var out []store.AuditEntry
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListAudit(ctx, before, 100)
		return err
	})
	return out, err
}

// recordComment writes the audit entry and event for a new comment.
func (s *Service) recordComment(ctx context.Context, tx *store.Tx, t store.Ticket, c store.Comment) error {
	detail := map[string]any{"comment_id": c.ID, "kind": c.Kind}
	if err := tx.Audit(ctx, "comment.created", &t.OrgID, &t.ID, detail); err != nil {
		return err
	}
	return s.emit(ctx, tx, "comment.created", t, detail)
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
