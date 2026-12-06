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

package app

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestMCPHandshake(t *testing.T) {
	f := newFixture(t)
	code, res := f.alice.mcp("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}})
	result := res["result"].(map[string]any)
	if code != http.StatusOK || result["protocolVersion"] != "2025-06-18" {
		t.Fatalf("initialize: %d %v", code, res)
	}
	code, _ = f.alice.api("POST", "/mcp", map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	if code != http.StatusAccepted {
		t.Errorf("notification: %d, want 202", code)
	}
	if _, res := f.alice.mcp("nope", nil); res["error"] == nil {
		t.Error("unknown method gave no error")
	}
	if code, _ := f.alice.api("GET", "/mcp", nil); code != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp: %d, want 405", code)
	}
}

func TestMCPNeedsAuthAndPointsToOAuth(t *testing.T) {
	f := newFixture(t)
	res, err := http.Post(f.srv.URL+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusUnauthorized || !strings.Contains(res.Header.Get("WWW-Authenticate"), "resource_metadata=") {
		t.Fatalf("got %d %q", res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}
}

func TestMCPToolsDependOnRole(t *testing.T) {
	f := newFixture(t)
	customer := f.alice.toolNames()
	agent := f.sam.toolNames()
	bot := f.bot.toolNames()

	for _, name := range []string{"create_ticket", "list_tickets", "add_reply", "list_announcements"} {
		if !slices.Contains(customer, name) {
			t.Errorf("customer lacks %s", name)
		}
	}
	for _, name := range []string{"propose_reply", "add_internal_note", "list_drafts", "search_org_history", "search_knowledge", "propose_solution"} {
		if slices.Contains(customer, name) {
			t.Errorf("customer has %s", name)
		}
	}
	if !slices.Contains(agent, "list_drafts") {
		t.Error("human agent lacks list_drafts")
	}
	for _, name := range []string{"propose_reply", "add_internal_note", "suggest_triage", "get_ticket", "search_knowledge", "propose_solution"} {
		if !slices.Contains(bot, name) {
			t.Errorf("AI agent lacks %s", name)
		}
	}
	for _, name := range []string{"add_reply", "create_ticket"} {
		if slices.Contains(bot, name) {
			t.Errorf("AI agent has %s", name)
		}
	}
	for _, list := range [][]string{customer, agent, bot} {
		for _, name := range list {
			if strings.Contains(name, "approve") {
				t.Errorf("MCP offers %s; approval is UI-only", name)
			}
		}
	}
}

func TestMCPTicketFlow(t *testing.T) {
	f := newFixture(t)
	created := f.alice.tool("create_ticket", map[string]any{
		"title": "From Claude", "description": "Made through MCP", "type": "question", "priority": "P3",
	})
	sc := created["structuredContent"].(map[string]any)
	ref := sc["ref"].(string)
	if sc["source"] != "mcp" {
		t.Errorf("source = %v", sc["source"])
	}
	f.alice.tool("add_reply", map[string]any{"ref": ref, "body": "More info"})
	got := f.alice.tool("get_ticket", map[string]any{"ref": ref})["structuredContent"].(map[string]any)
	if len(got["comments"].([]any)) != 1 {
		t.Errorf("comments = %v", got["comments"])
	}

	bad := f.alice.tool("create_ticket", map[string]any{"title": "x"})
	if bad["isError"] != true {
		t.Error("invalid input did not give an error result")
	}

	// The AI agent proposes; nothing reaches the customer.
	f.bot.tool("propose_reply", map[string]any{"ref": ref, "body": "MCP-DRAFT"})
	drafts := f.sam.tool("list_drafts", nil)["structuredContent"].(map[string]any)["drafts"].([]any)
	if len(drafts) != 1 {
		t.Errorf("agent sees %d drafts", len(drafts))
	}
	if js := fmtJSON(f.alice.tool("get_ticket", map[string]any{"ref": ref})); strings.Contains(js, "MCP-DRAFT") {
		t.Error("customer sees the draft through MCP")
	}
}

func TestPersonalTokens(t *testing.T) {
	f := newFixture(t)
	// Sam is an agent, but a personal token works in one org only.
	f.alice.createTicket("Acme ticket")
	f.gary.createTicket("Globex ticket")

	res := f.sam.post("/settings/tokens", url.Values{"name": {"script"}, "org": {itoa(f.acme)}, "days": {"30"}})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create token: %d", res.StatusCode)
	}
	_, page := f.sam.get("/settings/tokens")
	if !strings.Contains(page, "script") {
		t.Fatal("token not listed")
	}
	token := f.newToken(f.sam, f.acme)
	tc := f.withToken(token)
	_, js := tc.api("GET", "/api/v1/tickets?status=all", nil)
	if n := len(js["tickets"].([]any)); n != 1 {
		t.Errorf("Acme-scoped token sees %d tickets, want 1", n)
	}
	if names := tc.toolNames(); !slices.Contains(names, "create_ticket") {
		t.Errorf("token MCP tools = %v", names)
	}

	// A customer can't make a token for another org.
	res = f.alice.post("/settings/tokens", url.Values{"name": {"x"}, "org": {itoa(f.globex)}, "days": {"30"}})
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("token for another org: %d, want 404", res.StatusCode)
	}
}

// The web UI needs a browser session. A staff member's token must not
// reach it, or a script could approve AI drafts or manage the portal.
func TestTokensCannotUseTheWebUI(t *testing.T) {
	f := newFixture(t)
	ref := f.alice.createTicket("Printer on fire")
	code, draft := f.bot.api("POST", "/api/v1/tickets/"+ref+"/drafts", map[string]any{"body": "Turn it off and on."})
	if code != http.StatusCreated {
		t.Fatalf("propose draft: %d", code)
	}
	approve := fmt.Sprintf("/drafts/%v/approve", draft["id"])

	noRedirects := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	for path, token := range map[string]string{
		approve:         f.newToken(f.sam, f.acme),
		"/admin/agents": f.newToken(f.ada, f.acme),
	} {
		form := url.Values{"body": {"Turn it off and on."}, "name": {"sneaky"}, "all_orgs": {"on"}}
		req, _ := http.NewRequest("POST", f.srv.URL+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := noRedirects.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if loc := res.Header.Get("Location"); res.StatusCode != http.StatusFound || !strings.HasPrefix(loc, "/login") {
			t.Errorf("POST %s with a token: %d to %q, want a redirect to sign in", path, res.StatusCode, loc)
		}
	}

	pending, err := f.app.Service().PendingDrafts(t0(), f.sam.p)
	if err != nil || len(pending) != 1 {
		t.Errorf("pending drafts = %d, %v; the token approved a draft", len(pending), err)
	}
	agents, err := f.app.Service().ListServiceAccounts(t0(), f.ada.p)
	if err != nil || len(agents) != 1 {
		t.Errorf("service accounts = %d, %v; the token created one", len(agents), err)
	}
}

// An AI client holding a staff member's token can read and take notes,
// but can't post replies customers see. Those go through a human in the
// web UI. The audit log names the token whatever it does.
func TestStaffTokensCannotReplyToCustomers(t *testing.T) {
	f := newFixture(t)
	ref := f.alice.createTicket("Printer on fire")

	staff := f.withToken(f.newToken(f.sam, f.acme))
	if names := staff.toolNames(); slices.Contains(names, "add_reply") {
		t.Errorf("staff token MCP tools include add_reply: %v", names)
	}
	if code, _ := staff.api("POST", "/api/v1/tickets/"+ref+"/replies", map[string]any{"body": "AI reply"}); code != http.StatusForbidden {
		t.Errorf("staff token reply over REST: %d, want 403", code)
	}
	if code, _ := staff.api("POST", "/api/v1/tickets/"+ref+"/notes", map[string]any{"body": "Looks like toner."}); code != http.StatusCreated {
		t.Errorf("staff token internal note: %d, want 201", code)
	}

	// Customers still reply with their own tokens, and Sam still can in the UI.
	customer := f.withToken(f.newToken(f.alice, f.acme))
	if code, _ := customer.api("POST", "/api/v1/tickets/"+ref+"/replies", map[string]any{"body": "Still burning."}); code != http.StatusCreated {
		t.Errorf("customer token reply: %d, want 201", code)
	}
	if res := f.sam.post("/tickets/"+ref+"/replies", url.Values{"body": {"On our way."}}); res.StatusCode != http.StatusSeeOther {
		t.Errorf("staff reply in the UI: %d", res.StatusCode)
	}

	entries, err := f.app.Service().ListAudit(t0(), f.ada.p, 0)
	if err != nil {
		t.Fatal(err)
	}
	var viaToken, viaUI int
	for _, e := range entries {
		if e.Action != "comment.created" {
			continue
		}
		if via, _ := e.Detail["via"].(string); strings.HasPrefix(via, "personal_token:") {
			viaToken++
		} else {
			viaUI++
		}
	}
	if viaToken != 2 || viaUI != 1 {
		t.Errorf("audit: %d comments via a token, %d via the UI; want 2 and 1", viaToken, viaUI)
	}
}

// newToken creates a personal token through the service and returns it.
func (f *fixture) newToken(c *client, org int64) string {
	f.t.Helper()
	_, token, err := f.app.Service().CreateAPIToken(t0(), c.p, org, "test", 30)
	if err != nil {
		f.t.Fatal(err)
	}
	return token
}

func TestRevokedTokenStopsWorking(t *testing.T) {
	f := newFixture(t)
	token := f.newToken(f.alice, f.acme)
	tc := f.withToken(token)
	if code, _ := tc.api("GET", "/api/v1/tickets", nil); code != http.StatusOK {
		t.Fatalf("fresh token: %d", code)
	}
	tokens, _ := f.app.Service().ListAPITokens(t0(), f.alice.p)
	if err := f.app.Service().RevokeAPIToken(t0(), f.alice.p, tokens[0].ID); err != nil {
		t.Fatal(err)
	}
	if code, _ := tc.api("GET", "/api/v1/tickets", nil); code != http.StatusUnauthorized {
		t.Errorf("revoked token: %d, want 401", code)
	}
}

func TestOAuthFlow(t *testing.T) {
	f := newFixture(t)

	// Discovery.
	_, meta := f.alice.api("GET", "/.well-known/oauth-protected-resource", nil)
	if meta["resource"] != "http://portal.example.com/mcp" {
		t.Errorf("resource metadata = %v", meta)
	}
	_, as := f.alice.api("GET", "/.well-known/oauth-authorization-server", nil)
	if as["token_endpoint"] != "http://portal.example.com/oauth/token" {
		t.Errorf("server metadata = %v", as)
	}

	// Dynamic registration.
	redirect := "http://localhost:9999/callback"
	code, reg := f.alice.api("POST", "/oauth/register", map[string]any{"client_name": "Test client", "redirect_uris": []string{redirect}})
	if code != http.StatusCreated {
		t.Fatalf("register: %d %v", code, reg)
	}
	clientID := reg["client_id"].(string)
	if code, _ := f.alice.api("POST", "/oauth/register", map[string]any{"redirect_uris": []string{"http://evil.example.com/cb"}}); code != http.StatusBadRequest {
		t.Errorf("plain http redirect registered: %d", code)
	}

	// Authorize as Alice, with PKCE.
	verifier := strings.Repeat("v", 50)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirect}, "state": {"xyz"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		"resource": {"http://portal.example.com/mcp"},
	}
	status, page := f.alice.get("/oauth/authorize?" + q.Encode())
	if status != http.StatusOK || !strings.Contains(page, "Allow Test client?") {
		t.Fatalf("consent page: %d", status)
	}
	res := f.alice.post("/oauth/authorize?"+q.Encode(), url.Values{"decision": {"allow"}})
	loc, _ := url.Parse(res.Header.Get("Location"))
	if res.StatusCode != http.StatusFound || loc.Query().Get("state") != "xyz" || loc.Query().Get("code") == "" {
		t.Fatalf("authorize redirect: %d %s", res.StatusCode, loc)
	}
	authCode := loc.Query().Get("code")

	token := func(form url.Values) (int, map[string]any) {
		res, err := http.PostForm(f.srv.URL+"/oauth/token", form)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}

	// A wrong verifier fails, and burns the code.
	exchange := url.Values{"grant_type": {"authorization_code"}, "code": {authCode}, "client_id": {clientID},
		"redirect_uri": {redirect}, "code_verifier": {strings.Repeat("w", 50)}}
	if code, _ := token(exchange); code != http.StatusBadRequest {
		t.Fatalf("wrong verifier: %d", code)
	}

	// Start again, properly this time.
	res = f.alice.post("/oauth/authorize?"+q.Encode(), url.Values{"decision": {"allow"}})
	loc, _ = url.Parse(res.Header.Get("Location"))
	exchange.Set("code", loc.Query().Get("code"))
	exchange.Set("code_verifier", verifier)
	code, tok := token(exchange)
	if code != http.StatusOK || !strings.HasPrefix(tok["access_token"].(string), "dlo_") {
		t.Fatalf("token: %d %v", code, tok)
	}
	if code, _ := token(exchange); code != http.StatusBadRequest {
		t.Error("code worked twice")
	}

	// The access token acts as Alice, in her org only.
	oc := f.withToken(tok["access_token"].(string))
	f.gary.createTicket("Globex only")
	_, list := oc.api("GET", "/api/v1/tickets?status=all", nil)
	if n := len(list["tickets"].([]any)); n != 0 {
		t.Errorf("OAuth token sees %d Globex tickets", n)
	}
	if names := oc.toolNames(); !slices.Contains(names, "create_ticket") {
		t.Errorf("OAuth MCP tools = %v", names)
	}

	// Refresh tokens rotate.
	refresh := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tok["refresh_token"].(string)}, "client_id": {clientID}}
	if code, _ := token(refresh); code != http.StatusOK {
		t.Fatalf("refresh: %d", code)
	}
	if code, _ := token(refresh); code != http.StatusBadRequest {
		t.Error("refresh token worked twice")
	}

	// Alice can see and disconnect the app.
	if _, page := f.alice.get("/settings/tokens"); !strings.Contains(page, "Test client") {
		t.Error("connected app not listed")
	}
	f.alice.post("/settings/apps/revoke", url.Values{"client": {clientID}})
	if code, _ := oc.api("GET", "/api/v1/tickets", nil); code != http.StatusUnauthorized {
		t.Errorf("disconnected app's token: %d, want 401", code)
	}
}

func TestOAuthDenyAndBadRequests(t *testing.T) {
	f := newFixture(t)
	redirect := "https://app.example.com/cb"
	_, reg := f.alice.api("POST", "/oauth/register", map[string]any{"redirect_uris": []string{redirect}})
	q := url.Values{"response_type": {"code"}, "client_id": {reg["client_id"].(string)}, "redirect_uri": {redirect},
		"code_challenge": {"abc"}, "code_challenge_method": {"S256"}, "state": {"s"}}

	res := f.alice.post("/oauth/authorize?"+q.Encode(), url.Values{"decision": {"deny"}})
	if loc := res.Header.Get("Location"); !strings.Contains(loc, "error=access_denied") {
		t.Errorf("deny redirect = %q", loc)
	}
	// The consent page allows posting to the app's origin, for the redirect.
	resp, _ := f.alice.http.Get(f.srv.URL + "/oauth/authorize?" + q.Encode())
	if csp := resp.Header.Get("Content-Security-Policy"); !regexp.MustCompile(`form-action 'self' https://app\.example\.com`).MatchString(csp) {
		t.Errorf("consent CSP = %q", csp)
	}

	bad := url.Values{"response_type": {"code"}, "client_id": {"nope"}, "redirect_uri": {redirect}}
	if code, _ := f.alice.get("/oauth/authorize?" + bad.Encode()); code != http.StatusBadRequest {
		t.Errorf("unknown client: %d, want 400", code)
	}
	q.Set("redirect_uri", "https://evil.example.com/cb")
	if code, _ := f.alice.get("/oauth/authorize?" + q.Encode()); code != http.StatusBadRequest {
		t.Errorf("unregistered redirect: %d, want 400", code)
	}
}
