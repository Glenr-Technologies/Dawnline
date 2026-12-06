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
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/store"
)

func TestHealthEndpoints(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/healthz", "/readyz"} {
		if code, _ := f.alice.get(path); code != http.StatusOK {
			t.Errorf("%s = %d", path, code)
		}
	}
}

func TestSignInMapsRolesAndOrgs(t *testing.T) {
	f := newFixture(t)
	if !f.alice.p.IsCustomer() || len(f.alice.p.OrgIDs) != 1 || f.alice.p.AllOrgs {
		t.Errorf("alice principal = %+v", f.alice.p)
	}
	if f.alice.p.OrgIDs[0] == f.gary.p.OrgIDs[0] {
		t.Error("Acme and Globex must be different orgs")
	}
	if !f.sam.p.IsHumanAgent() || !f.sam.p.AllOrgs || f.sam.p.IsAdmin() {
		t.Errorf("sam principal = %+v", f.sam.p)
	}
	if !f.ada.p.IsAdmin() {
		t.Errorf("ada principal = %+v", f.ada.p)
	}
}

func TestClaimModeReplacesMembershipsAtLogin(t *testing.T) {
	f := newFixture(t)
	// Alice moves from Acme to Globex in the IdP.
	again := f.signIn("alice@example.com", "Alice Acme", "customer", "Globex Test")
	if len(again.p.OrgIDs) != 1 || again.p.OrgIDs[0] != f.globex {
		t.Fatalf("alice orgs after re-login = %v, want only Globex", again.p.OrgIDs)
	}
}

func TestSignedOutVisitorsGoToLogin(t *testing.T) {
	f := newFixture(t)
	anon := &client{t: t, base: f.srv.URL, http: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	res, err := anon.http.Get(f.srv.URL + "/admin/orgs")
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusFound || !strings.HasPrefix(res.Header.Get("Location"), "/login") {
		t.Fatalf("got %d to %q", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestSignOutEndsSession(t *testing.T) {
	f := newFixture(t)
	f.sam.post("/logout", nil)
	res, _ := f.sam.http.Get(f.srv.URL + "/admin/orgs")
	if res.StatusCode != http.StatusFound {
		t.Fatalf("after sign-out got %d, want redirect to login", res.StatusCode)
	}
}

func TestCrossOriginPostIsRejected(t *testing.T) {
	f := newFixture(t)
	req, _ := http.NewRequest("POST", f.srv.URL+"/admin/orgs", strings.NewReader("name=Evil"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := f.ada.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site POST got %d, want 403", res.StatusCode)
	}
}

func TestSecurityHeaders(t *testing.T) {
	f := newFixture(t)
	res, _ := f.alice.http.Get(f.srv.URL + "/login")
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("CSP = %q", csp)
	}
}

func TestAdminManagesOrgs(t *testing.T) {
	f := newFixture(t)
	res := f.ada.post("/admin/orgs", url.Values{"name": {"Initech Test"}, "prefix": {"ini"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("create org = %d", res.StatusCode)
	}
	loc := strings.Split(res.Header.Get("Location"), "?")[0]
	if _, body := f.ada.get("/admin/orgs"); !strings.Contains(body, "<code>INI</code>") {
		t.Error("prefix not listed")
	}
	if res := f.ada.post(loc+"/prefix", url.Values{"prefix": {"ACME"}}); res.StatusCode != http.StatusBadRequest {
		t.Errorf("taken prefix = %d, want 400", res.StatusCode)
	}
	if res := f.ada.post(loc+"/prefix", url.Values{"prefix": {"INTC"}}); res.StatusCode != http.StatusSeeOther {
		t.Errorf("change prefix = %d", res.StatusCode)
	}
	if res := f.sam.post(loc+"/prefix", url.Values{"prefix": {"SAM"}}); res.StatusCode != http.StatusForbidden {
		t.Errorf("agent change prefix = %d, want 403", res.StatusCode)
	}
	res = f.ada.post(loc+"/members", url.Values{"email": {"ivy@example.com"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("add member = %d", res.StatusCode)
	}
	if _, body := f.ada.get(loc); !strings.Contains(body, "ivy@example.com") {
		t.Error("new member not listed")
	}

	// Agents may look but not change. Customers may not even look.
	if res := f.sam.post("/admin/orgs", url.Values{"name": {"Nope"}}); res.StatusCode != http.StatusForbidden {
		t.Errorf("agent create org = %d, want 403", res.StatusCode)
	}
	if code, _ := f.alice.get("/admin/orgs"); code != http.StatusNotFound {
		t.Errorf("customer org list = %d, want 404", code)
	}

	var n int
	f.store.Tx(context.Background(), f.ada.p, func(tx *store.Tx) error {
		entries, err := tx.ListAudit(context.Background(), 0, 50)
		for _, e := range entries {
			if strings.HasPrefix(e.Action, "org.") {
				n++
			}
		}
		return err
	})
	if n != 3 {
		t.Errorf("audit has %d org entries, want 3", n)
	}
}
