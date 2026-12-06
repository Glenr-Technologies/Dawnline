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

package config

import (
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func base() map[string]string {
	return map[string]string{
		"DATABASE_URL":   "postgres://localhost/portal",
		"BASE_URL":       "https://support.example.com/",
		"OIDC_ISSUER":    "https://id.example.com",
		"OIDC_CLIENT_ID": "portal",
	}
}

func TestLoadDefaults(t *testing.T) {
	c, err := Load(env(base()))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != "8080" || c.AutoCloseDays != 7 {
		t.Errorf("unexpected defaults: %+v", c)
	}
	if c.SessionMaxAge != 8*time.Hour {
		t.Errorf("session max age = %v", c.SessionMaxAge)
	}
	if got := c.BaseURL.String(); got != "https://support.example.com" {
		t.Errorf("base URL = %q, want trailing slash trimmed", got)
	}
	if c.SMTP.Enabled() || c.Assistant.Enabled {
		t.Error("mail and assistant must be off by default")
	}
	if b := c.Brand; b.Theme != "auto" || b.NavColor != "#1b1830" || b.FaviconURL != "/static/favicon.svg" || b.SupportEmail != "" {
		t.Errorf("unexpected brand defaults: %+v", b)
	}
}

func TestBrandFromEnv(t *testing.T) {
	m := base()
	m["BRAND_NAME"] = "Acme Help"
	m["BRAND_COLOR"] = "#0b6e4f"
	m["BRAND_NAV_COLOR"] = "#102a43"
	m["BRAND_THEME"] = "dark"
	m["BRAND_FAVICON_URL"] = "https://cdn.example.com/acme.ico"
	m["BRAND_TAGLINE"] = "We are here to help."
	m["BRAND_SUPPORT_EMAIL"] = "help@example.com"
	c, err := Load(env(m))
	if err != nil {
		t.Fatal(err)
	}
	want := Brand{Name: "Acme Help", Color: "#0b6e4f", NavColor: "#102a43", Theme: "dark",
		FaviconURL: "https://cdn.example.com/acme.ico", Tagline: "We are here to help.", SupportEmail: "help@example.com"}
	if c.Brand != want {
		t.Errorf("brand = %+v, want %+v", c.Brand, want)
	}
}

func TestLoadRejectsBadConfig(t *testing.T) {
	tests := []struct {
		name string
		set  map[string]string
		want string
	}{
		{"dev mode in production", map[string]string{"APP_ENV": "production", "DEV_MODE": "true"}, "DEV_MODE"},
		{"missing database", map[string]string{"DATABASE_URL": ""}, "DATABASE_URL"},
		{"relative base URL", map[string]string{"BASE_URL": "support"}, "BASE_URL"},
		{"bad proxy", map[string]string{"TRUSTED_PROXIES": "10.0.0.1"}, "TRUSTED_PROXIES"},
		{"no OIDC", map[string]string{"OIDC_ISSUER": ""}, "OIDC_ISSUER"},
		{"bad org source", map[string]string{"ORG_SOURCE": "scim"}, "ORG_SOURCE"},
		{"smtp without from", map[string]string{"SMTP_HOST": "mail.example.com"}, "SMTP_FROM"},
		{"assistant without provider", map[string]string{"ASSISTANT_ENABLED": "true"}, "LLM_PROVIDER"},
		{"bad colour", map[string]string{"BRAND_COLOR": "red;}"}, "BRAND_COLOR"},
		{"bad nav colour", map[string]string{"BRAND_NAV_COLOR": "#12345g"}, "BRAND_NAV_COLOR"},
		{"bad theme", map[string]string{"BRAND_THEME": "sepia"}, "BRAND_THEME"},
		{"bad support email", map[string]string{"BRAND_SUPPORT_EMAIL": "Help <help@example.com>"}, "BRAND_SUPPORT_EMAIL"},
		{"bad duration", map[string]string{"SESSION_MAX_AGE": "soon"}, "SESSION_MAX_AGE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := base()
			for k, v := range tt.set {
				m[k] = v
			}
			_, err := Load(env(m))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want mention of %s", err, tt.want)
			}
		})
	}
}

func TestDevModeNeedsNoOIDC(t *testing.T) {
	m := base()
	m["OIDC_ISSUER"], m["OIDC_CLIENT_ID"], m["DEV_MODE"] = "", "", "true"
	if _, err := Load(env(m)); err != nil {
		t.Fatal(err)
	}
}

func TestTrustedProxies(t *testing.T) {
	m := base()
	m["TRUSTED_PROXIES"] = "10.0.0.0/8, 192.168.1.0/24"
	c, err := Load(env(m))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.TrustedProxies) != 2 {
		t.Fatalf("got %v", c.TrustedProxies)
	}
}

func TestDatabaseURLExpandsVariables(t *testing.T) {
	m := base()
	m["DATABASE_URL"] = "${DB_URL}"
	m["DB_URL"] = "postgres://app:pa$$word@db:5432/portal"
	c, err := Load(env(m))
	if err != nil {
		t.Fatal(err)
	}
	if c.DatabaseURL != m["DB_URL"] {
		t.Errorf("DatabaseURL = %q", c.DatabaseURL)
	}

	// A bare $ stays as it is.
	m["DATABASE_URL"] = "postgres://app:pa$word@db/portal"
	if c, _ := Load(env(m)); c.DatabaseURL != m["DATABASE_URL"] {
		t.Errorf("DatabaseURL = %q", c.DatabaseURL)
	}

	m["DATABASE_URL"] = "${MISSING}"
	if _, err := Load(env(m)); err == nil || !strings.Contains(err.Error(), "MISSING") {
		t.Errorf("want an error naming MISSING, got %v", err)
	}
}
