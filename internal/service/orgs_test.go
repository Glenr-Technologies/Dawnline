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

package service_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

func TestOrgsGetAPrefixFromTheirName(t *testing.T) {
	svc, seed := newService(t)
	acme, _, _ := svc.GetOrg(ctx, seed.Ada, seed.Acme)
	if acme.TicketPrefix != "ACME" {
		t.Errorf("seeded Acme prefix = %s", acme.TicketPrefix)
	}
	// A second Acme gets a free variant instead of failing.
	org, err := svc.CreateOrg(ctx, seed.Ada, "Acme Holdings", "")
	if err != nil || org.TicketPrefix != "ACME2" {
		t.Errorf("second Acme = %+v, %v", org, err)
	}
	org, err = svc.CreateOrg(ctx, seed.Ada, "Initech Test", " init ")
	if err != nil || org.TicketPrefix != "INIT" {
		t.Errorf("given prefix = %+v, %v", org, err)
	}
}

func TestPrefixFromName(t *testing.T) {
	for name, want := range map[string]string{
		"Acme Test":        "ACME",
		"globex":           "GLOBEX",
		"Umbrella Corp":    "UMBREL",
		"3M Test":          "ORG",
		"Ó'Brien & Sons":   "BRIEN",
		"":                 "ORG",
		"X":                "ORG",
		"  Wayne  Test   ": "WAYNE",
		"Suck Less Ltd":    "ORG",
	} {
		if got := store.PrefixFromName(name); got != want {
			t.Errorf("PrefixFromName(%q) = %s, want %s", name, got, want)
		}
	}
}

func TestPrefixRules(t *testing.T) {
	svc, seed := newService(t)
	invalid := func(err error, want string) {
		t.Helper()
		var ie *service.InvalidError
		if !errors.As(err, &ie) || !strings.Contains(ie.Msg, want) {
			t.Errorf("err = %v, want a message containing %q", err, want)
		}
	}
	for _, bad := range []string{"A", "1ACME", "AC-ME", "TOOLONGPREFIX"} {
		_, err := svc.CreateOrg(ctx, seed.Ada, "Bad", bad)
		invalid(err, "2 to 10 letters")
	}
	for _, bad := range []string{"FUK", "n1ga"} {
		_, err := svc.CreateOrg(ctx, seed.Ada, "Bad", bad)
		invalid(err, "isn't allowed")
	}
	invalid(svc.SetTicketPrefix(ctx, seed.Ada, seed.Acme, "SUCK"), "isn't allowed")
	_, err := svc.CreateOrg(ctx, seed.Ada, "Another", "globex")
	invalid(err, "already uses the prefix GLOBEX")

	// Only admins choose prefixes.
	if err := svc.SetTicketPrefix(ctx, seed.Sam, seed.Acme, "ACM"); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("agent set prefix: %v", err)
	}
	// Before the first ticket the prefix can change; after it, never.
	if err := svc.SetTicketPrefix(ctx, seed.Ada, seed.Acme, "acm"); err != nil {
		t.Fatal(err)
	}
	invalid(svc.SetTicketPrefix(ctx, seed.Ada, seed.Acme, "GLOBEX"), "already uses")
	tk := mustCreate(t, svc, seed.Alice, question("x"))
	if tk.Ref != "ACM-1" {
		t.Errorf("ref = %s, want ACM-1", tk.Ref)
	}
	invalid(svc.SetTicketPrefix(ctx, seed.Ada, seed.Acme, "ACME"), "already has tickets")
}
