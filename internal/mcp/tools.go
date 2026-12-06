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

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/glenr-technologies/dawnline/internal/api"
	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// Tool is one MCP tool. Call returns an object that becomes the result.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
	Allowed     func(store.Principal) bool
	Call        func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error)
}

var errBadArgs = errors.New("invalid arguments")

// Bind decodes tool arguments into v.
func Bind(args json.RawMessage, v any) error {
	if err := json.Unmarshal(args, v); err != nil {
		return fmt.Errorf("%w: %v", errBadArgs, err)
	}
	return nil
}

// Who may use which tools.
func human(p store.Principal) bool   { return p.UserID != 0 }
func staff(p store.Principal) bool   { return p.IsHumanAgent() }
func aiAgent(p store.Principal) bool { return p.IsAIAgent() }
func anyone(p store.Principal) bool  { return human(p) || aiAgent(p) }

// Schema builds a JSON schema for an object with the given properties.
func Schema(required []string, props map[string]any) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": props, "required": required}
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

func enum(desc string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": values}
}

var refProp = str("Ticket reference, such as ACME-42")

func (s *Server) tools() []Tool {
	return []Tool{
		{
			Name:        "list_orgs",
			Description: "List the organisations you can open tickets for.",
			Schema:      Schema(nil, map[string]any{}),
			Allowed:     human,
			Call: func(ctx context.Context, p store.Principal, _ json.RawMessage) (any, error) {
				orgs, err := s.svc.ListOrgs(ctx, p)
				out := make([]api.Org, len(orgs))
				for i, o := range orgs {
					out[i] = api.Org{ID: o.ID, Name: o.Name}
				}
				return map[string]any{"orgs": out}, err
			},
		},
		{
			Name:        "list_tickets",
			Description: "List support tickets, newest activity first. Filter by status and search words.",
			Schema: Schema(nil, map[string]any{
				"status": enum("Which tickets. Default: active.", "active", "resolved", "closed", "all"),
				"query":  str("Words to search for in titles and descriptions"),
				"org_id": map[string]any{"type": "integer", "description": "Only this org"},
			}),
			Allowed: human,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				var in struct {
					Status string `json:"status"`
					Query  string `json:"query"`
					OrgID  int64  `json:"org_id"`
				}
				if err := Bind(args, &in); err != nil {
					return nil, err
				}
				if in.Status == "" {
					in.Status = "active"
				}
				statuses, ok := service.StatusGroups[in.Status]
				if !ok {
					return nil, fmt.Errorf("%w: unknown status %q", errBadArgs, in.Status)
				}
				tickets, err := s.svc.ListTickets(ctx, p, store.TicketFilter{
					Statuses: statuses, Query: in.Query, OrgID: in.OrgID, Limit: 50,
				})
				return s.ticketList(tickets), err
			},
		},
		{
			Name:        "get_ticket",
			Description: "Get a ticket and its conversation.",
			Schema:      Schema([]string{"ref"}, map[string]any{"ref": refProp}),
			Allowed:     anyone,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				ref, err := s.ref(args)
				if err != nil {
					return nil, err
				}
				v, err := s.svc.GetTicket(ctx, p, ref)
				if err != nil {
					return nil, err
				}
				t := api.TicketView(v.Ticket)
				for _, c := range v.Comments {
					t.Comments = append(t.Comments, api.CommentView(c))
				}
				return t, nil
			},
		},
		{
			Name:        "create_ticket",
			Description: "Open a new support ticket.",
			Schema: Schema([]string{"title", "description", "type", "priority"}, map[string]any{
				"title":       str("Short summary"),
				"description": str("What happened, what you expected, steps to reproduce. Markdown."),
				"type":        enum("Kind of ticket", "question", "incident", "request"),
				"priority": enum("P1: production down, no workaround. P2: major impact. P3: minor impact. "+
					"P4: question or nice to have.", "P1", "P2", "P3", "P4"),
				"org_id": map[string]any{"type": "integer", "description": "Needed if you belong to more than one org"},
			}),
			Allowed: human,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				var in struct {
					Title       string `json:"title"`
					Description string `json:"description"`
					Type        string `json:"type"`
					Priority    string `json:"priority"`
					OrgID       int64  `json:"org_id"`
				}
				if err := Bind(args, &in); err != nil {
					return nil, err
				}
				t, err := s.svc.CreateTicket(ctx, p, service.TicketInput{
					OrgID: in.OrgID, Title: in.Title, Description: in.Description,
					Type: in.Type, Priority: in.Priority, Source: "mcp",
				})
				if err != nil {
					return nil, err
				}
				return api.TicketView(t), nil
			},
		},
		{
			Name:        "add_reply",
			Description: "Reply on a ticket. The reply is public to everyone in the ticket's org and to support staff.",
			Schema:      Schema([]string{"ref", "body"}, map[string]any{"ref": refProp, "body": str("Markdown")}),
			Allowed:     func(p store.Principal) bool { return human(p) && !p.IsStaffToken() },
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				var in struct {
					Body string `json:"body"`
				}
				ref, err := s.ref(args)
				if err == nil {
					err = Bind(args, &in)
				}
				if err != nil {
					return nil, err
				}
				c, err := s.svc.Reply(ctx, p, ref, in.Body)
				if err != nil {
					return nil, err
				}
				return api.CommentView(c), nil
			},
		},
		{
			Name:        "reopen_ticket",
			Description: "Reopen a resolved ticket.",
			Schema:      Schema([]string{"ref"}, map[string]any{"ref": refProp}),
			Allowed:     human,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				ref, err := s.ref(args)
				if err == nil {
					err = s.svc.Reopen(ctx, p, ref)
				}
				return map[string]any{"reopened": err == nil}, err
			},
		},
		{
			Name:        "list_announcements",
			Description: "List announcements, such as maintenance windows and incidents.",
			Schema:      Schema(nil, map[string]any{}),
			Allowed:     human,
			Call: func(ctx context.Context, p store.Principal, _ json.RawMessage) (any, error) {
				list, err := s.svc.ListAnnouncements(ctx, p)
				out := make([]api.Announcement, len(list))
				for i, a := range list {
					out[i] = api.Announcement{ID: a.ID, Title: a.Title, Body: a.Body, Kind: a.Kind,
						BannerUntil: a.BannerUntil, CreatedAt: a.CreatedAt}
				}
				return map[string]any{"announcements": out}, err
			},
		},
		{
			Name:        "list_drafts",
			Description: "List AI reply drafts waiting for review. Read-only: approve drafts in the web portal.",
			Schema:      Schema(nil, map[string]any{}),
			Allowed:     staff,
			Call: func(ctx context.Context, p store.Principal, _ json.RawMessage) (any, error) {
				drafts, err := s.svc.PendingDrafts(ctx, p)
				out := make([]api.Draft, len(drafts))
				for i, d := range drafts {
					out[i] = api.DraftView(d)
				}
				return map[string]any{"drafts": out}, err
			},
		},

		// AI agent tools.
		{
			Name:        "search_org_history",
			Description: "Search past tickets of one org. Use the ticket's own org: context must never cross orgs.",
			Schema: Schema([]string{"org_id"}, map[string]any{
				"org_id": map[string]any{"type": "integer"},
				"query":  str("Search words"),
			}),
			Allowed: aiAgent,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				var in struct {
					OrgID int64  `json:"org_id"`
					Query string `json:"query"`
				}
				if err := Bind(args, &in); err != nil {
					return nil, err
				}
				tickets, err := s.svc.SearchOrgHistory(ctx, p, in.OrgID, in.Query)
				return s.ticketList(tickets), err
			},
		},
		{
			Name:        "add_internal_note",
			Description: "Add an internal note with your findings. Only support staff see notes.",
			Schema:      Schema([]string{"ref", "body"}, map[string]any{"ref": refProp, "body": str("Markdown")}),
			Allowed:     aiAgent,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				var in struct {
					Body string `json:"body"`
				}
				ref, err := s.ref(args)
				if err == nil {
					err = Bind(args, &in)
				}
				if err != nil {
					return nil, err
				}
				c, err := s.svc.AddNote(ctx, p, ref, in.Body)
				if err != nil {
					return nil, err
				}
				return api.CommentView(c), nil
			},
		},
		{
			Name: "propose_reply",
			Description: "Propose a reply to the customer. A human reviews it before anything is sent. " +
				"Cite your sources.",
			Schema:  Schema([]string{"ref", "body"}, map[string]any{"ref": refProp, "body": str("Markdown")}),
			Allowed: aiAgent,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				var in struct {
					Body string `json:"body"`
				}
				ref, err := s.ref(args)
				if err == nil {
					err = Bind(args, &in)
				}
				if err != nil {
					return nil, err
				}
				d, err := s.svc.ProposeDraft(ctx, p, ref, in.Body)
				if err != nil {
					return nil, err
				}
				return api.DraftView(d), nil
			},
		},
		{
			Name: "search_knowledge",
			Description: "Search the installation's documentation and the approved solutions library. " +
				"Neither holds other orgs' tickets.",
			Schema:  Schema([]string{"query"}, map[string]any{"query": str("Search words")}),
			Allowed: aiAgent,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				var in struct {
					Query string `json:"query"`
				}
				if err := Bind(args, &in); err != nil {
					return nil, err
				}
				k, err := s.svc.SearchKnowledge(ctx, p, in.Query)
				if err != nil {
					return nil, err
				}
				return api.KnowledgeView(k), nil
			},
		},
		{
			Name: "propose_solution",
			Description: "Propose a solutions library entry from a resolved ticket. Write a generic problem and " +
				"solution with no names, companies, emails, hosts, IPs, IDs or secrets. A human approves it.",
			Schema: Schema([]string{"ref", "problem", "solution"}, map[string]any{
				"ref": refProp, "problem": str("The problem, in general terms"), "solution": str("Markdown"),
			}),
			Allowed: aiAgent,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				var in struct {
					Problem  string `json:"problem"`
					Solution string `json:"solution"`
				}
				ref, err := s.ref(args)
				if err == nil {
					err = Bind(args, &in)
				}
				if err != nil {
					return nil, err
				}
				id, err := s.svc.ProposeSolution(ctx, p, ref, in.Problem, in.Solution)
				if err != nil {
					return nil, err
				}
				return map[string]any{"id": id, "status": "proposed"}, nil
			},
		},
		{
			Name:        "suggest_triage",
			Description: "Suggest a priority, a type and a short summary. A human applies it.",
			Schema: Schema([]string{"ref"}, map[string]any{
				"ref":      refProp,
				"priority": enum("Suggested priority", "P1", "P2", "P3", "P4"),
				"type":     enum("Suggested type", "question", "incident", "request"),
				"summary":  str("A few sentences for the human agent"),
			}),
			Allowed: aiAgent,
			Call: func(ctx context.Context, p store.Principal, args json.RawMessage) (any, error) {
				var in service.TriageInput
				ref, err := s.ref(args)
				if err == nil {
					err = Bind(args, &in)
				}
				if err != nil {
					return nil, err
				}
				tr, err := s.svc.SuggestTriage(ctx, p, ref, in)
				return map[string]any{"id": tr.ID, "status": tr.Status}, err
			},
		},
	}
}

func (s *Server) ref(args json.RawMessage) (string, error) {
	var in struct {
		Ref string `json:"ref"`
	}
	err := Bind(args, &in)
	return in.Ref, err
}

func (s *Server) ticketList(tickets []store.Ticket) map[string]any {
	out := make([]api.Ticket, len(tickets))
	for i, t := range tickets {
		out[i] = api.TicketView(t)
	}
	return map[string]any{"tickets": out}
}
