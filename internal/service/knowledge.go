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
	"errors"
	"log/slog"
	"net/url"
	"strings"

	"github.com/glenr-technologies/dawnline/internal/knowledge"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// CreateKnowledgeSource adds a documentation source. Admins only.
// Location is a URL, or for "urls" a list of URLs.
func (s *Service) CreateKnowledgeSource(ctx context.Context, p store.Principal, kind, location string) (store.KnowledgeSource, error) {
	if !p.IsAdmin() {
		return store.KnowledgeSource{}, ErrForbidden
	}
	urls := strings.Fields(location)
	switch {
	case len(urls) == 0:
		return store.KnowledgeSource{}, invalid("Enter a URL.")
	case kind != "urls" && len(urls) > 1:
		return store.KnowledgeSource{}, invalid("Enter one URL for a %s.", kind)
	case kind != "sitemap" && kind != "urls" && kind != "archive":
		return store.KnowledgeSource{}, invalid("Unknown source kind.")
	}
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return store.KnowledgeSource{}, invalid("%q is not an http or https URL.", raw)
		}
	}
	var src store.KnowledgeSource
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		if src, err = tx.CreateKnowledgeSource(ctx, kind, strings.Join(urls, "\n")); err != nil {
			return err
		}
		return tx.Audit(ctx, "knowledge_source.created", nil, nil, map[string]any{"source_id": src.ID, "kind": kind})
	})
	return src, err
}

// ListKnowledgeSources returns every source. Admins only.
func (s *Service) ListKnowledgeSources(ctx context.Context, p store.Principal) ([]store.KnowledgeSource, error) {
	if !p.IsAdmin() {
		return nil, ErrForbidden
	}
	var out []store.KnowledgeSource
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListKnowledgeSources(ctx)
		return err
	})
	return out, err
}

// DeleteKnowledgeSource removes a source and its documents. Admins only.
func (s *Service) DeleteKnowledgeSource(ctx context.Context, p store.Principal, id int64) error {
	if !p.IsAdmin() {
		return ErrForbidden
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if err := tx.DeleteKnowledgeSource(ctx, id); err != nil {
			return err
		}
		return tx.Audit(ctx, "knowledge_source.deleted", nil, nil, map[string]any{"source_id": id})
	})
}

// FetchFunc downloads one knowledge source.
type FetchFunc func(ctx context.Context, kind, location string) ([]store.Document, error)

// RefreshKnowledge fetches every source again. A failed fetch keeps the
// old documents and records the error.
func (s *Service) RefreshKnowledge(ctx context.Context, fetch FetchFunc) error {
	var sources []store.KnowledgeSource
	err := s.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		var err error
		sources, err = tx.ListKnowledgeSources(ctx)
		return err
	})
	if err != nil {
		return err
	}
	for _, src := range sources {
		docs, err := fetch(ctx, src.Kind, src.Location)
		msg := ""
		if err != nil {
			msg = err.Error()
			slog.Warn("knowledge fetch failed", "source", src.ID, "err", err)
		}
		err = s.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
			return tx.ReplaceDocuments(ctx, src.ID, docs, msg)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// KnowledgeResult is what search_knowledge returns: documentation and
// approved solutions library entries. Neither holds another org's tickets.
type KnowledgeResult struct {
	Documents []store.KnowledgeHit
	Solutions []store.Solution
}

// SearchKnowledge searches the installation's documentation and the
// approved solutions library. Staff only. AI agents do not get the source
// ticket of a library entry, since it may belong to another org.
func (s *Service) SearchKnowledge(ctx context.Context, p store.Principal, q string) (KnowledgeResult, error) {
	if !p.IsStaff() {
		return KnowledgeResult{}, ErrForbidden
	}
	if strings.TrimSpace(q) == "" {
		return KnowledgeResult{}, invalid("Enter search words.")
	}
	var out KnowledgeResult
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		if out.Documents, err = tx.SearchKnowledge(ctx, q, 5); err != nil {
			return err
		}
		out.Solutions, err = tx.SearchSolutions(ctx, q, 5)
		return err
	})
	if !p.IsHumanAgent() {
		for i := range out.Solutions {
			out.Solutions[i].SourceTicket = ""
		}
	}
	return out, err
}

// ProposeSolution drafts a solutions library entry from a resolved
// ticket. A redaction pass strips names, emails, hosts, IPs, IDs and
// secrets before it is stored. A human then approves it in the UI.
func (s *Service) ProposeSolution(ctx context.Context, p store.Principal, ref string, problem, solution string) (int64, error) {
	if !p.IsAIAgent() {
		return 0, ErrForbidden
	}
	problem, solution = strings.TrimSpace(problem), strings.TrimSpace(solution)
	if problem == "" || solution == "" {
		return 0, invalid("Both a problem and a solution are required.")
	}
	if len(problem)+len(solution) > maxBody {
		return 0, invalid("The entry is too long.")
	}
	var id int64
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		t, err := tx.GetTicketByRef(ctx, ref)
		if err != nil {
			return err
		}
		if t.Status != "resolved" && t.Status != "closed" {
			return invalid("Only resolved tickets feed the solutions library.")
		}
		// Names are matched in full and by first name, as people write
		// "Hi Alice".
		terms := []string{t.OrgName}
		for _, name := range []string{t.RequesterName, t.AssigneeName} {
			if first, _, ok := strings.Cut(name, " "); ok {
				terms = append(terms, first)
			}
			terms = append(terms, name)
		}
		if id, err = tx.ProposeSolution(ctx, t, knowledge.Redact(problem, terms...), knowledge.Redact(solution, terms...)); err != nil {
			return err
		}
		if err := tx.Audit(ctx, "solution.proposed", &t.OrgID, &t.ID, map[string]any{"solution_id": id}); err != nil {
			return err
		}
		return s.emit(ctx, tx, "solution.proposed", t, map[string]any{"solution_id": id})
	})
	return id, err
}

// ListSolutions returns library entries with a status. Human agents only.
func (s *Service) ListSolutions(ctx context.Context, p store.Principal, status string) ([]store.Solution, error) {
	if !p.IsHumanAgent() {
		return nil, ErrForbidden
	}
	var out []store.Solution
	err := s.store.Tx(ctx, p, func(tx *store.Tx) error {
		var err error
		out, err = tx.ListSolutions(ctx, status)
		return err
	})
	return out, err
}

// ApproveSolution puts an entry, with the human's edits, into the
// library. From then on answers for any org may use it. Human agents only.
func (s *Service) ApproveSolution(ctx context.Context, p store.Principal, id int64, problem, solution string) error {
	if !p.IsHumanAgent() {
		return ErrForbidden
	}
	problem, solution = strings.TrimSpace(problem), strings.TrimSpace(solution)
	if problem == "" || solution == "" {
		return invalid("Both a problem and a solution are required.")
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if err := tx.DecideSolution(ctx, id, "approved", problem, solution); err != nil {
			return err
		}
		if err := tx.Audit(ctx, "solution.approved", nil, nil, map[string]any{"solution_id": id}); err != nil {
			return err
		}
		return tx.AddEvent(ctx, "solution.approved", nil, map[string]any{"solution_id": id})
	})
}

// RejectSolution discards a proposed entry. Human agents only.
func (s *Service) RejectSolution(ctx context.Context, p store.Principal, id int64) error {
	if !p.IsHumanAgent() {
		return ErrForbidden
	}
	return s.store.Tx(ctx, p, func(tx *store.Tx) error {
		if err := tx.DecideSolution(ctx, id, "rejected", "", ""); err != nil {
			return err
		}
		return tx.Audit(ctx, "solution.rejected", nil, nil, map[string]any{"solution_id": id})
	})
}

// AssistantAccount returns the built-in assistant's service account,
// creating it on first use. It sees all orgs, like a human agent, but
// works through the same scoped calls as any external AI agent.
func (s *Service) AssistantAccount(ctx context.Context) (store.ServiceAccount, error) {
	var sa store.ServiceAccount
	err := s.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		var err error
		sa, err = tx.BuiltinServiceAccount(ctx)
		if !errors.Is(err, store.ErrNotFound) {
			return err
		}
		// The assistant never signs in over HTTP, so its token is random
		// and thrown away.
		sa, err = tx.CreateServiceAccount(ctx, store.NewServiceAccount{
			Name: "Built-in assistant", TokenHash: HashToken(NewToken(AgentTokenPrefix)), AllOrgs: true, Builtin: true,
		})
		if err != nil {
			return err
		}
		return tx.Audit(ctx, "service_account.created", nil, nil, map[string]any{"service_account_id": sa.ID, "builtin": true})
	})
	return sa, err
}

// Cursor returns where an in-process event consumer has read up to.
func (s *Service) Cursor(ctx context.Context, name string) (int64, error) {
	var id int64
	err := s.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		var err error
		id, err = tx.Cursor(ctx, name)
		return err
	})
	return id, err
}

// SetCursor records an in-process event consumer's progress.
func (s *Service) SetCursor(ctx context.Context, name string, id int64) error {
	return s.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		return tx.SetCursor(ctx, name, id)
	})
}
