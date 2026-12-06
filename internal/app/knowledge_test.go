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
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestKnowledgeAdminPage(t *testing.T) {
	f := newFixture(t)

	if code, _ := f.sam.get("/admin/knowledge"); code != http.StatusNotFound {
		t.Errorf("agent opens the knowledge page: %d", code)
	}
	res := f.ada.post("/admin/knowledge", url.Values{"kind": {"sitemap"}, "location": {"https://docs.example.com/sitemap.xml"}})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("add source: %d", res.StatusCode)
	}
	// Adding a source asks the knowledge job to fetch now.
	select {
	case <-f.app.refresh:
	default:
		t.Error("no refresh was queued")
	}

	code, body := f.ada.get("/admin/knowledge")
	if code != http.StatusOK || !strings.Contains(body, "docs.example.com/sitemap.xml") {
		t.Errorf("knowledge page: %d", code)
	}
	if !strings.Contains(body, "Auto-send is off") {
		t.Error("the page should say auto-send is off")
	}
}
