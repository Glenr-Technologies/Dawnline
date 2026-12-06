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
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// ProposeDraft stores an AI agent's reply proposal. Nothing reaches the
// customer until a human approves it in the web UI.
func (s *Service) ProposeDraft(ctx context.Context, p store.Principal, ref string, body string) (store.Draft, error) {
	if !p.IsAIAgent() {
		return store.Draft{}, ErrForbidden
	}
	body, err := checkBody(body)
	if err != nil {
		return store.Draft{}, err
	}
	var d store.Draft
	err = s.store.Tx(ctx, p, func(tx *store.Tx) error {
		t, err := tx.GetTicketByRef(ctx, ref)
		if err != nil {
			return err
		}
		if t.Status == "closed" {
			return invalid("This ticket is closed.")
		}
		if d, err = tx.ProposeDraft(ctx, t, body); err != nil {
			return err
		}
		if err := tx.Audit(ctx, "draft.proposed", &t.OrgID, &t.ID, map[string]any{"draft_id": d.ID}); err != nil {
			return err
		}
		return s.emit(ctx, tx, "draft.proposed", t, map[string]any{"draft_id": d.ID})
	})
	return d, err
}

// TicketDrafts lists a ticket's drafts. Staff only.
func (s *Service) TicketDrafts(ctx context.Context, p store.Principal, ref string) ([]store.Draft, error) {
	if !p.IsStaff() {
		return nil, ErrForbidden
	}
	var out []store.Draft
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		t, err := tx.GetTicketByRef(ctx, ref)
		if err != nil {
			return err
		}
		out, err = tx.TicketDrafts(ctx, t.ID)
		return err
	})
	return out, err
}

// PendingDrafts lists drafts waiting for a human. Staff only.
func (s *Service) PendingDrafts(ctx context.Context, p store.Principal) ([]store.Draft, error) {
	if !p.IsStaff() {
		return nil, ErrForbidden
	}
	var out []store.Draft
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.PendingDrafts(ctx)
		return err
	})
	return out, err
}

// ApproveDraft publishes a draft as a public reply, with any edits the
// human made. Only a human agent may approve, and only the web UI calls
// this: the API and MCP have no route to it.
func (s *Service) ApproveDraft(ctx context.Context, p store.Principal, draftID int64, body string) (store.Comment, error) {
	if !p.IsHumanAgent() {
		return store.Comment{}, ErrForbidden
	}
	body, err := checkBody(body)
	if err != nil {
		return store.Comment{}, err
	}
	var c store.Comment
	err = s.store.Tx(ctx, p, func(tx *store.Tx) error {
		d, err := tx.GetDraft(ctx, draftID)
		if err != nil {
			return err
		}
		if d.Status != "proposed" {
			return invalid("This draft was already %s.", d.Status)
		}
		t, err := tx.GetTicket(ctx, d.TicketID)
		if err != nil {
			return err
		}
		if t.Status == "closed" {
			return invalid("This ticket is closed.")
		}
		c, err = tx.AddComment(ctx, store.NewComment{
			TicketID: t.ID, OrgID: t.OrgID, Kind: "public", Body: body, DraftID: &d.ID,
		})
		if err != nil {
			return err
		}
		if err := tx.DecideDraft(ctx, d.ID, "approved", "", body, &c.ID); err != nil {
			return err
		}
		detail := map[string]any{"draft_id": d.ID, "comment_id": c.ID, "edited": body != d.Body}
		if err := tx.Audit(ctx, "draft.approved", &t.OrgID, &t.ID, detail); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, "draft.approved", t, detail); err != nil {
			return err
		}
		if err := s.recordComment(ctx, tx, t, c); err != nil {
			return err
		}
		if next := nextStatusAfterReply(t.Status, false); next != t.Status {
			return s.setStatus(ctx, tx, t, next)
		}
		return nil
	})
	return c, err
}

// RejectDraft turns a draft down with a reason. The agent gets a
// draft.rejected event and can read the reason through the API.
func (s *Service) RejectDraft(ctx context.Context, p store.Principal, draftID int64, reason string) error {
	if !p.IsHumanAgent() {
		return ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return invalid("Say why, so the agent can do better next time.")
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		d, err := tx.GetDraft(ctx, draftID)
		if err != nil {
			return err
		}
		t, err := tx.GetTicket(ctx, d.TicketID)
		if err != nil {
			return err
		}
		if err := tx.DecideDraft(ctx, d.ID, "rejected", reason, "", nil); err != nil {
			return invalid("This draft was already %s.", d.Status)
		}
		detail := map[string]any{"draft_id": d.ID}
		if err := tx.Audit(ctx, "draft.rejected", &t.OrgID, &t.ID, detail); err != nil {
			return err
		}
		return s.emit(ctx, tx, "draft.rejected", t, detail)
	})
}

// TriageInput is an AI agent's suggestion. Empty fields suggest nothing.
type TriageInput struct {
	Priority string
	Type     string
	Summary  string
}

// SuggestTriage stores an AI agent's triage suggestion for a human to apply.
func (s *Service) SuggestTriage(ctx context.Context, p store.Principal, ref string, in TriageInput) (store.Triage, error) {
	if !p.IsAIAgent() {
		return store.Triage{}, ErrForbidden
	}
	in.Priority = strings.ToUpper(strings.TrimSpace(in.Priority))
	in.Type = strings.ToLower(strings.TrimSpace(in.Type))
	in.Summary = strings.TrimSpace(in.Summary)
	switch {
	case in.Priority != "" && !slices.Contains(store.Priorities, in.Priority):
		return store.Triage{}, invalid("Priority must be P1, P2, P3 or P4.")
	case in.Type != "" && !slices.Contains(store.TicketTypes, in.Type):
		return store.Triage{}, invalid("Type must be question, incident or request.")
	case in.Priority == "" && in.Type == "" && in.Summary == "":
		return store.Triage{}, invalid("Suggest a priority, a type or a summary.")
	case utf8.RuneCountInString(in.Summary) > 2000:
		return store.Triage{}, invalid("The summary must be at most 2000 characters.")
	}
	var tr store.Triage
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		t, err := tx.GetTicketByRef(ctx, ref)
		if err != nil {
			return err
		}
		tr, err = tx.SuggestTriage(ctx, t, store.NewTriage{Priority: in.Priority, Type: in.Type, Summary: in.Summary})
		if err != nil {
			return err
		}
		return tx.Audit(ctx, "triage.suggested", &t.OrgID, &t.ID, map[string]any{"triage_id": tr.ID})
	})
	return tr, err
}

// PendingTriage returns the suggestion waiting on a ticket. Staff only.
func (s *Service) PendingTriage(ctx context.Context, p store.Principal, ref string) ([]store.Triage, error) {
	if !p.IsStaff() {
		return nil, ErrForbidden
	}
	var out []store.Triage
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		t, err := tx.GetTicketByRef(ctx, ref)
		if err != nil {
			return err
		}
		out, err = tx.PendingTriage(ctx, t.ID)
		return err
	})
	return out, err
}

// ApplyTriage applies a suggestion's priority and type in one click.
// Human agents only. It returns the ticket's ref.
func (s *Service) ApplyTriage(ctx context.Context, p store.Principal, id int64) (string, error) {
	return s.decideTriage(ctx, p, id, "applied")
}

// DismissTriage drops a suggestion. Human agents only.
func (s *Service) DismissTriage(ctx context.Context, p store.Principal, id int64) (string, error) {
	return s.decideTriage(ctx, p, id, "dismissed")
}

func (s *Service) decideTriage(ctx context.Context, p store.Principal, id int64, status string) (string, error) {
	if !p.IsHumanAgent() {
		return "", ErrForbidden
	}
	var ref string
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		tr, err := tx.GetTriage(ctx, id)
		if err != nil {
			return err
		}
		t, err := tx.GetTicket(ctx, tr.TicketID)
		if err != nil {
			return err
		}
		ref = t.Ref
		if err := tx.DecideTriage(ctx, id, status); err != nil {
			return invalid("This suggestion was already handled.")
		}
		if err := tx.Audit(ctx, "triage."+status, &t.OrgID, &t.ID, map[string]any{"triage_id": id}); err != nil {
			return err
		}
		if status != "applied" {
			return nil
		}
		return s.updateTicket(ctx, tx, ref, TicketUpdate{Priority: tr.Priority, Type: tr.Type})
	})
	return ref, err
}
