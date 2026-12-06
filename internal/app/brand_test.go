// Copyright 2026 The Dawnline Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"strings"
	"testing"
)

func TestWhiteLabel(t *testing.T) {
	f := newFixture(t)
	b := &f.app.cfg.Brand
	b.Name = "Acme Help"
	b.Color = "#0b6e4f"
	b.NavColor = "#102a43"
	b.Theme = "dark"
	b.FaviconURL = "https://cdn.example.com/acme.ico"
	b.Tagline = "We are here to help."
	b.SupportEmail = "help@example.com"

	_, css := f.alice.get("/brand-colour.css")
	if !strings.Contains(css, "--brand: #0b6e4f;") || !strings.Contains(css, "--nav: #102a43;") {
		t.Errorf("brand CSS = %q", css)
	}

	_, login := f.alice.get("/login")
	for _, want := range []string{
		`<html lang="en" data-theme="dark">`,
		`<link rel="icon" href="https://cdn.example.com/acme.ico">`,
		"Sign in · Acme Help",
		"We are here to help.",
		`href="mailto:help@example.com"`,
	} {
		if !strings.Contains(login, want) {
			t.Errorf("sign-in page is missing %q", want)
		}
	}

	_, tickets := f.alice.get("/tickets")
	if !strings.Contains(tickets, "<span>Acme Help</span>") {
		t.Error("the sidebar does not show the brand name")
	}

	// With the default theme the page follows the system setting.
	b.Theme = "auto"
	if _, page := f.alice.get("/tickets"); strings.Contains(page, "data-theme") {
		t.Error("auto theme should not pin a colour scheme")
	}
}
