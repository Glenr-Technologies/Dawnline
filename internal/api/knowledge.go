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

package api

import (
	"net/http"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

// KnowledgeDoc is a documentation search hit.
type KnowledgeDoc struct {
	URL     string `json:"url"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

// Solution is an approved solutions library entry.
type Solution struct {
	ID           int64  `json:"id"`
	Problem      string `json:"problem"`
	Solution     string `json:"solution"`
	SourceTicket string `json:"source_ticket,omitempty"` // human agents only
}

// KnowledgeView is how search_knowledge results look to API and MCP callers.
func KnowledgeView(k service.KnowledgeResult) map[string]any {
	docs := make([]KnowledgeDoc, len(k.Documents))
	for i, d := range k.Documents {
		docs[i] = KnowledgeDoc{URL: d.URL, Title: d.Title, Snippet: d.Snippet}
	}
	sols := make([]Solution, len(k.Solutions))
	for i, s := range k.Solutions {
		sols[i] = Solution{ID: s.ID, Problem: s.Problem, Solution: s.Solution, SourceTicket: s.SourceTicket}
	}
	return map[string]any{"documents": docs, "solutions": sols}
}

func (a *API) searchKnowledge(w http.ResponseWriter, r *http.Request, p store.Principal) {
	k, err := a.svc.SearchKnowledge(r.Context(), p, r.URL.Query().Get("q"))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, KnowledgeView(k))
}

func (a *API) proposeSolution(w http.ResponseWriter, r *http.Request, p store.Principal) {
	var in struct {
		Problem  string `json:"problem"`
		Solution string `json:"solution"`
	}
	ref := r.PathValue("ref")
	err := decode(w, r, &in)
	var id int64
	if err == nil {
		id, err = a.svc.ProposeSolution(r.Context(), p, ref, in.Problem, in.Solution)
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "proposed"})
}
