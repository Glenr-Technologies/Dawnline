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
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/glenr-technologies/dawnline/internal/store"
)

// EventTypes are the events the portal emits.
var EventTypes = []string{
	"ticket.created", "ticket.updated", "ticket.status_changed",
	"comment.created",
	"draft.proposed", "draft.approved", "draft.rejected",
	"announcement.published",
	"solution.proposed", "solution.approved",
}

// emit writes a ticket event to the outbox. The payload carries IDs and
// metadata only. Agents fetch the text through the scoped API.
func (s *Service) emit(ctx context.Context, tx *store.Tx, typ string, t store.Ticket, extra map[string]any) error {
	data := map[string]any{
		"ticket_id":   t.ID,
		"ticket_ref":  t.Ref,
		"org_id":      t.OrgID,
		"ticket_type": t.Type,
		"priority":    t.Priority,
		"status":      t.Status,
	}
	for k, v := range extra {
		data[k] = v
	}
	return tx.AddEvent(ctx, typ, &t.OrgID, data)
}

// EventsAfter returns the events after the cursor that p may see. It
// serves agents that pull instead of receiving webhooks.
func (s *Service) EventsAfter(ctx context.Context, p store.Principal, after int64, limit int) ([]store.Event, error) {
	if !p.IsAIAgent() && !p.IsAdmin() {
		return nil, ErrForbidden
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var out []store.Event
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.EventsAfter(ctx, after, limit)
		return err
	})
	return out, err
}

// ServiceAccountInput describes a new AI agent identity.
type ServiceAccountInput struct {
	Name        string
	AllOrgs     bool
	OrgIDs      []int64
	TicketTypes []string
}

// CreateServiceAccount adds an AI agent identity and returns its token.
// The token is shown once; only its hash is stored. Admins only.
func (s *Service) CreateServiceAccount(ctx context.Context, p store.Principal, in ServiceAccountInput) (store.ServiceAccount, string, error) {
	if !p.IsAdmin() {
		return store.ServiceAccount{}, "", ErrForbidden
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return store.ServiceAccount{}, "", invalid("Name is required.")
	}
	if !in.AllOrgs && len(in.OrgIDs) == 0 {
		return store.ServiceAccount{}, "", invalid("Choose at least one org, or all orgs.")
	}
	for _, typ := range in.TicketTypes {
		if !slices.Contains(store.TicketTypes, typ) {
			return store.ServiceAccount{}, "", invalid("Unknown ticket type %q.", typ)
		}
	}
	if in.AllOrgs {
		in.OrgIDs = nil
	}
	token := NewToken(AgentTokenPrefix)
	var sa store.ServiceAccount
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		for _, id := range in.OrgIDs {
			if _, err := tx.GetOrg(ctx, id); err != nil {
				return invalid("Unknown org.")
			}
		}
		var err error
		sa, err = tx.CreateServiceAccount(ctx, store.NewServiceAccount{
			Name: in.Name, TokenHash: HashToken(token), AllOrgs: in.AllOrgs,
			OrgIDs: in.OrgIDs, TicketTypes: in.TicketTypes,
		})
		if err != nil {
			return err
		}
		return tx.Audit(ctx, "service_account.created", nil, nil, map[string]any{
			"service_account_id": sa.ID, "all_orgs": in.AllOrgs, "orgs": in.OrgIDs, "ticket_types": in.TicketTypes,
		})
	})
	return sa, token, err
}

// ListServiceAccounts returns every AI agent identity. Admins only.
func (s *Service) ListServiceAccounts(ctx context.Context, p store.Principal) ([]store.ServiceAccount, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	var out []store.ServiceAccount
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListServiceAccounts(ctx)
		return err
	})
	return out, err
}

// DisableServiceAccount revokes an AI agent's token. Admins only.
func (s *Service) DisableServiceAccount(ctx context.Context, p store.Principal, id int64) error {
	if !p.IsAdmin() {
		return ErrForbidden
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if err := tx.DisableServiceAccount(ctx, id); err != nil {
			return err
		}
		return tx.Audit(ctx, "service_account.disabled", nil, nil, map[string]any{"service_account_id": id})
	})
}

// WebhookInput describes a new webhook subscription. Empty filters match all.
type WebhookInput struct {
	URL         string
	EventTypes  []string
	TicketTypes []string
	Priorities  []string
	OrgIDs      []int64
}

// CreateWebhook adds a subscription and returns it with its signing
// secret. Admins only. Plain http is only allowed when allowHTTP is set.
func (s *Service) CreateWebhook(ctx context.Context, p store.Principal, in WebhookInput, allowHTTP bool) (store.Webhook, error) {
	if !p.IsAdmin() {
		return store.Webhook{}, ErrForbidden
	}
	u, err := url.Parse(strings.TrimSpace(in.URL))
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(allowHTTP && u.Scheme == "http")) {
		return store.Webhook{}, invalid("The URL must be an absolute https:// URL.")
	}
	for _, t := range in.EventTypes {
		if !slices.Contains(EventTypes, t) {
			return store.Webhook{}, invalid("Unknown event type %q.", t)
		}
	}
	w := store.Webhook{
		URL: u.String(), Secret: NewToken("whsec_"), EventTypes: in.EventTypes,
		TicketTypes: in.TicketTypes, Priorities: in.Priorities, OrgIDs: in.OrgIDs,
	}
	err = s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		if w, err = tx.CreateWebhook(ctx, w); err != nil {
			return err
		}
		return tx.Audit(ctx, "webhook.created", nil, nil, map[string]any{"webhook_id": w.ID, "url": w.URL})
	})
	return w, err
}

// ListWebhooks returns every subscription. Admins only.
func (s *Service) ListWebhooks(ctx context.Context, p store.Principal) ([]store.Webhook, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	var out []store.Webhook
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListWebhooks(ctx)
		return err
	})
	return out, err
}

// DeleteWebhook removes a subscription. Admins only.
func (s *Service) DeleteWebhook(ctx context.Context, p store.Principal, id int64) error {
	if !p.IsAdmin() {
		return ErrForbidden
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if err := tx.DeleteWebhook(ctx, id); err != nil {
			return err
		}
		return tx.Audit(ctx, "webhook.deleted", nil, nil, map[string]any{"webhook_id": id})
	})
}

// ListDeliveries returns recent webhook deliveries. status may be
// "pending", "delivered", "dead" or empty for all. Admins only.
func (s *Service) ListDeliveries(ctx context.Context, p store.Principal, status string) ([]store.Delivery, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	var out []store.Delivery
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListDeliveries(ctx, status, 200)
		return err
	})
	return out, err
}

// RetryDelivery queues a dead delivery again. Admins only.
func (s *Service) RetryDelivery(ctx context.Context, p store.Principal, id int64) error {
	if !p.IsAdmin() {
		return ErrForbidden
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if err := tx.RetryDelivery(ctx, id); err != nil {
			return err
		}
		return tx.Audit(ctx, "delivery.retried", nil, nil, map[string]any{"delivery_id": id})
	})
}

// SearchOrgHistory searches one org's past tickets, for AI context. It
// never looks outside that org, and only staff may call it.
func (s *Service) SearchOrgHistory(ctx context.Context, p store.Principal, orgID int64, q string) ([]store.Ticket, error) {
	if !p.IsStaff() {
		return nil, ErrForbidden
	}
	if orgID == 0 || !p.SeesOrg(orgID) {
		return nil, ErrNotFound
	}
	return s.ListTickets(ctx, p, store.TicketFilter{OrgID: orgID, Query: q, Limit: 20})
}

// Token prefixes tell token kinds apart at a glance and in secret scanners.
const (
	AgentTokenPrefix    = "dla_"
	PersonalTokenPrefix = "dlp_"
	OAuthTokenPrefix    = "dlo_"
)

// NewToken returns a random token with the given prefix.
func NewToken(prefix string) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

// HashToken is how tokens are stored: only the hash, never the token.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
