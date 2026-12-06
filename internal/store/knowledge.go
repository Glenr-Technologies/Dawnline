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

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// KnowledgeSource is where the installation's documentation comes from.
type KnowledgeSource struct {
	ID            int64
	Kind          string // sitemap, urls or archive
	Location      string
	CreatedAt     time.Time
	LastFetchedAt *time.Time
	LastError     string
	Documents     int
}

// Document is one fetched page or file.
type Document struct {
	URL     string
	Title   string
	Content string
}

// KnowledgeHit is a search result from the knowledge sources.
type KnowledgeHit struct {
	URL     string
	Title   string
	Snippet string
}

// CreateKnowledgeSource adds a source. Admins only.
func (t *Tx) CreateKnowledgeSource(ctx context.Context, kind, location string) (KnowledgeSource, error) {
	if !t.p.IsAdmin() {
		return KnowledgeSource{}, ErrNotFound
	}
	var s KnowledgeSource
	err := t.tx.QueryRow(ctx, `INSERT INTO knowledge_sources (kind, location) VALUES ($1, $2)
		RETURNING id, kind, location, created_at`, kind, location).Scan(&s.ID, &s.Kind, &s.Location, &s.CreatedAt)
	return s, err
}

// ListKnowledgeSources returns every source. Admins and the portal only.
func (t *Tx) ListKnowledgeSources(ctx context.Context) ([]KnowledgeSource, error) {
	if !t.adminOrSystem() {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, `
		SELECT s.id, s.kind, s.location, s.created_at, s.last_fetched_at, coalesce(s.last_error, ''),
			(SELECT count(*) FROM knowledge_documents d WHERE d.source_id = s.id)
		FROM knowledge_sources s ORDER BY s.id`)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (KnowledgeSource, error) {
		var s KnowledgeSource
		err := r.Scan(&s.ID, &s.Kind, &s.Location, &s.CreatedAt, &s.LastFetchedAt, &s.LastError, &s.Documents)
		return s, err
	})
}

// DeleteKnowledgeSource removes a source and its documents. Admins only.
func (t *Tx) DeleteKnowledgeSource(ctx context.Context, id int64) error {
	if !t.p.IsAdmin() {
		return ErrNotFound
	}
	tag, err := t.tx.Exec(ctx, `DELETE FROM knowledge_sources WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ReplaceDocuments swaps a source's documents for a fresh fetch and
// records the result. Only the portal itself may call it.
func (t *Tx) ReplaceDocuments(ctx context.Context, sourceID int64, docs []Document, fetchErr string) error {
	if !t.p.System {
		return ErrNotFound
	}
	if fetchErr == "" {
		if _, err := t.tx.Exec(ctx, `DELETE FROM knowledge_documents WHERE source_id = $1`, sourceID); err != nil {
			return err
		}
		for _, d := range docs {
			_, err := t.tx.Exec(ctx, `INSERT INTO knowledge_documents (source_id, url, title, content)
				VALUES ($1, $2, $3, $4) ON CONFLICT (source_id, url) DO NOTHING`, sourceID, d.URL, d.Title, d.Content)
			if err != nil {
				return err
			}
		}
	}
	_, err := t.tx.Exec(ctx, `UPDATE knowledge_sources SET last_fetched_at = now(), last_error = nullif($2, '')
		WHERE id = $1`, sourceID, fetchErr)
	return err
}

// SearchKnowledge searches the installation's documentation. Staff only.
func (t *Tx) SearchKnowledge(ctx context.Context, q string, limit int) ([]KnowledgeHit, error) {
	if !t.p.IsStaff() {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, `
		SELECT url, title, ts_headline('english', content, query, 'MaxWords=60, MinWords=20')
		FROM knowledge_documents, websearch_to_tsquery('english', $1) query
		WHERE search @@ query ORDER BY ts_rank(search, query) DESC LIMIT $2`, q, limit)
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (KnowledgeHit, error) {
		var h KnowledgeHit
		err := r.Scan(&h.URL, &h.Title, &h.Snippet)
		return h, err
	})
}

// Solution is a solutions library entry.
type Solution struct {
	ID            int64
	Problem       string
	Solution      string
	Status        string
	SourceTicket  string // ref, shown to human agents only
	AgentName     string
	DecidedByName string
	CreatedAt     time.Time
}

const solutionSelect = `
	SELECT s.id, s.problem, s.solution, s.status, coalesce(o.ticket_prefix || '-' || t.number, ''), coalesce(sa.name, ''),
		coalesce(nullif(u.name, ''), u.email, ''), s.created_at
	FROM solutions s
	LEFT JOIN tickets t ON t.id = s.source_ticket_id
	LEFT JOIN orgs o ON o.id = t.org_id
	LEFT JOIN service_accounts sa ON sa.id = s.proposed_by
	LEFT JOIN users u ON u.id = s.decided_by`

func scanSolutions(rows pgx.Rows) ([]Solution, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Solution, error) {
		var s Solution
		err := r.Scan(&s.ID, &s.Problem, &s.Solution, &s.Status, &s.SourceTicket, &s.AgentName,
			&s.DecidedByName, &s.CreatedAt)
		return s, err
	})
}

// ProposeSolution stores a de-identified entry drafted by the calling AI
// agent from one of its tickets.
func (t *Tx) ProposeSolution(ctx context.Context, ticket Ticket, problem, solution string) (int64, error) {
	if !t.p.IsAIAgent() || !t.p.SeesOrg(ticket.OrgID) {
		return 0, ErrNotFound
	}
	var id int64
	err := t.tx.QueryRow(ctx, `INSERT INTO solutions (problem, solution, source_ticket_id, proposed_by)
		VALUES ($1, $2, $3, $4) RETURNING id`, problem, solution, ticket.ID, t.p.ServiceAccountID).Scan(&id)
	return id, err
}

// ListSolutions returns library entries with the given status. Human agents only.
func (t *Tx) ListSolutions(ctx context.Context, status string) ([]Solution, error) {
	if !t.p.IsHumanAgent() {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, solutionSelect+` WHERE s.status = $1 ORDER BY s.created_at DESC LIMIT 200`, status)
	return scanSolutions(rows)
}

// DecideSolution approves (with the human's final text) or rejects a
// proposed entry. Human agents only.
func (t *Tx) DecideSolution(ctx context.Context, id int64, status, problem, solution string) error {
	if !t.p.IsHumanAgent() {
		return ErrNotFound
	}
	tag, err := t.tx.Exec(ctx, `UPDATE solutions SET status = $2, decided_by = $3, decided_at = now(),
		problem = coalesce(nullif($4, ''), problem), solution = coalesce(nullif($5, ''), solution)
		WHERE id = $1 AND status = 'proposed'`, id, status, t.p.UserID, problem, solution)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SearchSolutions searches approved entries. Staff only.
func (t *Tx) SearchSolutions(ctx context.Context, q string, limit int) ([]Solution, error) {
	if !t.p.IsStaff() {
		return nil, ErrNotFound
	}
	rows, _ := t.tx.Query(ctx, solutionSelect+`, websearch_to_tsquery('english', $1) query
		WHERE s.status = 'approved' AND s.search @@ query ORDER BY ts_rank(s.search, query) DESC LIMIT $2`, q, limit)
	return scanSolutions(rows)
}

// Cursor returns where an event consumer has read up to. A new consumer
// starts at the newest event, so it does not replay history.
func (t *Tx) Cursor(ctx context.Context, name string) (int64, error) {
	if !t.p.System {
		return 0, ErrNotFound
	}
	var id int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO consumers (name, last_event_id) VALUES ($1, (SELECT coalesce(max(id), 0) FROM events))
		ON CONFLICT (name) DO UPDATE SET name = excluded.name
		RETURNING last_event_id`, name).Scan(&id)
	return id, err
}

// SetCursor records progress for an event consumer.
func (t *Tx) SetCursor(ctx context.Context, name string, id int64) error {
	if !t.p.System {
		return ErrNotFound
	}
	_, err := t.tx.Exec(ctx, `UPDATE consumers SET last_event_id = $2 WHERE name = $1`, name, id)
	return err
}
