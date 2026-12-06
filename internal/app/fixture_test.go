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
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/config"
	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
	"github.com/glenr-technologies/dawnline/internal/testdb"
)

// fixture is the isolation test set-up: two orgs with two customers each,
// plus a human agent and an admin.
type fixture struct {
	t     *testing.T
	app   *App
	srv   *httptest.Server
	store *store.Store

	acme, globex int64

	alice, anna *client // Acme Test customers
	gary, grace *client // Globex Test customers
	sam         *client // human agent
	ada         *client // admin
	bot         *client // AI agent scoped to Acme Test
}

// client is a browser session for one user.
type client struct {
	t     *testing.T
	base  string
	http  *http.Client
	user  store.User
	p     store.Principal
	token string // bearer token, for AI agents
}

func newConfig(t *testing.T) *config.Config {
	cfg, err := config.Load(func(k string) string {
		return map[string]string{
			"DATABASE_URL": "unused",
			"BASE_URL":     "http://portal.example.com",
			"DEV_MODE":     "true",
		}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st := testdb.New(t)
	a, err := New(context.Background(), newConfig(t), st, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, app: a, store: st, srv: httptest.NewServer(a.Handler())}
	t.Cleanup(f.srv.Close)

	f.alice = f.signIn("alice@example.com", "Alice Acme", "customer", "Acme Test")
	f.anna = f.signIn("anna@example.com", "Anna Acme", "customer", "Acme Test")
	f.gary = f.signIn("gary@example.com", "Gary Globex", "customer", "Globex Test")
	f.grace = f.signIn("grace@example.com", "Grace Globex", "customer", "Globex Test")
	f.sam = f.signIn("sam@example.com", "Sam Support", "agent", "")
	f.ada = f.signIn("ada@example.com", "Ada Admin", "admin", "")
	f.acme, f.globex = f.alice.p.OrgIDs[0], f.gary.p.OrgIDs[0]

	sa, token, err := a.Service().CreateServiceAccount(context.Background(), f.ada.p,
		service.ServiceAccountInput{Name: "Acme bot", OrgIDs: []int64{f.acme}})
	if err != nil {
		t.Fatal(err)
	}
	f.bot = &client{t: t, base: f.srv.URL, http: &http.Client{}, token: token, p: sa.Principal()}
	return f
}

// signIn logs a user in through the dev login, like a browser would.
func (f *fixture) signIn(email, name, role, orgs string) *client {
	f.t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &client{t: f.t, base: f.srv.URL, http: &http.Client{
		Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
	res := c.post("/dev/login", url.Values{"email": {email}, "name": {name}, "role": {role}, "orgs": {orgs}})
	if res.StatusCode != http.StatusSeeOther {
		f.t.Fatalf("dev login for %s: status %d", email, res.StatusCode)
	}

	ctx := context.Background()
	err := f.store.Tx(ctx, store.System(), func(tx *store.Tx) error {
		var err error
		c.user, err = tx.UserByEmail(ctx, email)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	c.p, err = f.app.auth.PrincipalFor(ctx, c.user)
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (c *client) get(path string) (int, string) {
	c.t.Helper()
	res, err := c.http.Get(c.base + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

func (c *client) post(path string, form url.Values) *http.Response {
	c.t.Helper()
	req, _ := http.NewRequest("POST", c.base+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", c.base)
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return res
}

// api calls the REST API with the client's session and returns the status
// and the decoded JSON body.
func (c *client) api(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

// createTicket files a ticket through the API and returns its reference.
func (c *client) createTicket(title string) string {
	c.t.Helper()
	code, body := c.api("POST", "/api/v1/tickets", map[string]any{
		"title": title, "description": "Details of " + title, "type": "incident", "priority": "P2",
	})
	if code != http.StatusCreated {
		c.t.Fatalf("create ticket: %d %v", code, body)
	}
	return body["ref"].(string)
}

func fmtJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// mcp sends one JSON-RPC request to /mcp and returns the HTTP status and
// the decoded response.
func (c *client) mcp(method string, params any) (int, map[string]any) {
	c.t.Helper()
	return c.api("POST", "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
}

// tool calls an MCP tool and returns its result object.
func (c *client) tool(name string, args map[string]any) map[string]any {
	c.t.Helper()
	code, res := c.mcp("tools/call", map[string]any{"name": name, "arguments": args})
	if code != http.StatusOK || res["result"] == nil {
		c.t.Fatalf("tools/call %s: %d %v", name, code, res)
	}
	return res["result"].(map[string]any)
}

// toolNames lists the MCP tools offered to the client.
func (c *client) toolNames() []string {
	c.t.Helper()
	_, res := c.mcp("tools/list", nil)
	var names []string
	for _, t := range res["result"].(map[string]any)["tools"].([]any) {
		names = append(names, t.(map[string]any)["name"].(string))
	}
	return names
}

// withToken returns a client that calls the API with a bearer token only.
func (f *fixture) withToken(token string) *client {
	return &client{t: f.t, base: f.srv.URL, http: &http.Client{}, token: token}
}

func t0() context.Context { return context.Background() }
