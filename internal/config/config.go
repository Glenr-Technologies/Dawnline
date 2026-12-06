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

// Package config reads the portal's settings from the environment.
// It fails fast: a bad or missing value stops the app at start-up.
package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Config holds every setting the portal reads at start-up.
type Config struct {
	Env            string // "development" or "production"
	DevMode        bool   // enables the dev login; never in production
	Port           string
	BaseURL        *url.URL
	DatabaseURL    string
	TrustedProxies []netip.Prefix

	AutoCloseDays int
	SessionMaxAge time.Duration

	Brand     Brand
	OIDC      OIDC
	OrgSource string // "claim" or "manual"
	SMTP      SMTP
	Assistant Assistant

	KnowledgeRefresh time.Duration
}

// Brand is the installation's look, so each install can carry its own name.
type Brand struct {
	Name         string
	Color        string // accent for buttons and links
	NavColor     string // background of the sidebar
	Theme        string // "auto" follows the system, or "light" or "dark"
	LogoURL      string
	FaviconURL   string
	Tagline      string // shown on the sign-in page
	SupportEmail string // shown on the sign-in page and in emails; optional
}

// OIDC describes the installation's identity provider and how to read its claims.
type OIDC struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	Scopes       []string

	OrgClaim     string // claim holding org memberships
	OrgIDField   string // field of each org entry holding its ID
	OrgNameField string // field of each org entry holding its display name

	RoleClaim   string   // claim holding groups or roles
	AgentValues []string // values in RoleClaim that make a user an agent
	AdminValues []string // values in RoleClaim that make a user an admin
}

// SMTP is the outgoing mail server. Mail is off when Host is empty.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
}

// Enabled reports whether email notifications are configured.
func (s SMTP) Enabled() bool { return s.Host != "" }

// Assistant configures the optional built-in AI assistant.
type Assistant struct {
	Enabled  bool
	Provider string // "openai" (any OpenAI-compatible API) or "anthropic"
	BaseURL  string
	APIKey   string
	Model    string
}

// Production reports whether the app runs in production.
func (c *Config) Production() bool { return c.Env == "production" }

// Load reads the config through getenv, usually os.Getenv.
func Load(getenv func(string) string) (*Config, error) {
	r := reader{getenv: getenv}
	c := &Config{
		Env:           r.str("APP_ENV", "development"),
		DevMode:       r.bool("DEV_MODE"),
		Port:          r.str("PORT", "8080"),
		DatabaseURL:   r.expand(r.required("DATABASE_URL")),
		AutoCloseDays: r.int("AUTO_CLOSE_DAYS", 7),
		SessionMaxAge: r.duration("SESSION_MAX_AGE", 8*time.Hour),
		Brand: Brand{
			Name:         r.str("BRAND_NAME", "Support"),
			Color:        r.str("BRAND_COLOR", "#c2410c"),
			NavColor:     r.str("BRAND_NAV_COLOR", "#1b1830"),
			Theme:        r.str("BRAND_THEME", "auto"),
			LogoURL:      r.str("BRAND_LOGO_URL", ""),
			FaviconURL:   r.str("BRAND_FAVICON_URL", "/static/favicon.svg"),
			Tagline:      r.str("BRAND_TAGLINE", "Raise a ticket, follow every reply and see service news in one place."),
			SupportEmail: r.str("BRAND_SUPPORT_EMAIL", ""),
		},
		OIDC: OIDC{
			Issuer:       r.str("OIDC_ISSUER", ""),
			ClientID:     r.str("OIDC_CLIENT_ID", ""),
			ClientSecret: r.str("OIDC_CLIENT_SECRET", ""),
			Scopes:       r.list("OIDC_SCOPES", "openid,email,profile"),
			OrgClaim:     r.str("OIDC_ORG_CLAIM", "orgs"),
			OrgIDField:   r.str("OIDC_ORG_ID_FIELD", "id"),
			OrgNameField: r.str("OIDC_ORG_NAME_FIELD", "name"),
			RoleClaim:    r.str("OIDC_ROLE_CLAIM", "groups"),
			AgentValues:  r.list("OIDC_AGENT_VALUES", "support-agents"),
			AdminValues:  r.list("OIDC_ADMIN_VALUES", "support-admins"),
		},
		OrgSource: r.str("ORG_SOURCE", "claim"),
		SMTP: SMTP{
			Host:     r.str("SMTP_HOST", ""),
			Port:     r.int("SMTP_PORT", 587),
			Username: r.str("SMTP_USERNAME", ""),
			Password: r.str("SMTP_PASSWORD", ""),
			From:     r.str("SMTP_FROM", ""),
		},
		Assistant: Assistant{
			Enabled:  r.bool("ASSISTANT_ENABLED"),
			Provider: r.str("LLM_PROVIDER", ""),
			BaseURL:  r.str("LLM_BASE_URL", ""),
			APIKey:   r.str("LLM_API_KEY", ""),
			Model:    r.str("LLM_MODEL", ""),
		},
		KnowledgeRefresh: r.duration("KNOWLEDGE_REFRESH_INTERVAL", 24*time.Hour),
	}

	if raw := r.required("BASE_URL"); raw != "" {
		u, err := url.Parse(strings.TrimRight(raw, "/"))
		if err != nil || u.Scheme == "" || u.Host == "" {
			r.fail("BASE_URL must be an absolute URL such as https://support.example.com")
		}
		c.BaseURL = u
	}
	for _, s := range r.list("TRUSTED_PROXIES", "") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			r.fail("TRUSTED_PROXIES: %q is not a CIDR such as 10.0.0.0/8", s)
			continue
		}
		c.TrustedProxies = append(c.TrustedProxies, p)
	}

	c.validate(&r)
	return c, errors.Join(r.errs...)
}

func (c *Config) validate(r *reader) {
	if c.Env != "development" && c.Env != "production" {
		r.fail("APP_ENV must be development or production")
	}
	if c.Production() && c.DevMode {
		r.fail("DEV_MODE=true is not allowed when APP_ENV=production")
	}
	if !c.DevMode && (c.OIDC.Issuer == "" || c.OIDC.ClientID == "") {
		r.fail("OIDC_ISSUER and OIDC_CLIENT_ID are required unless DEV_MODE=true")
	}
	if c.OrgSource != "claim" && c.OrgSource != "manual" {
		r.fail("ORG_SOURCE must be claim or manual")
	}
	if !hexColor.MatchString(c.Brand.Color) {
		r.fail("BRAND_COLOR must be a hex colour such as #c2410c")
	}
	if !hexColor.MatchString(c.Brand.NavColor) {
		r.fail("BRAND_NAV_COLOR must be a hex colour such as #1b1830")
	}
	if c.Brand.Theme != "auto" && c.Brand.Theme != "light" && c.Brand.Theme != "dark" {
		r.fail("BRAND_THEME must be auto, light or dark")
	}
	if e := c.Brand.SupportEmail; e != "" {
		if _, err := mail.ParseAddress(e); err != nil || strings.ContainsAny(e, "<> ") {
			r.fail("BRAND_SUPPORT_EMAIL must be a plain email address")
		}
	}
	if c.KnowledgeRefresh < time.Minute {
		r.fail("KNOWLEDGE_REFRESH_INTERVAL must be at least 1m")
	}
	if c.AutoCloseDays < 1 {
		r.fail("AUTO_CLOSE_DAYS must be at least 1")
	}
	if c.SMTP.Enabled() && c.SMTP.From == "" {
		r.fail("SMTP_FROM is required when SMTP_HOST is set")
	}
	if a := c.Assistant; a.Enabled {
		if a.Provider != "openai" && a.Provider != "anthropic" {
			r.fail("LLM_PROVIDER must be openai or anthropic when ASSISTANT_ENABLED=true")
		}
		if a.Model == "" {
			r.fail("LLM_MODEL is required when ASSISTANT_ENABLED=true")
		}
		if a.Provider == "openai" && a.BaseURL == "" {
			r.fail("LLM_BASE_URL is required for the openai provider")
		}
		if a.Provider == "anthropic" && a.APIKey == "" {
			r.fail("LLM_API_KEY is required for the anthropic provider")
		}
	}
}

// varRef matches ${NAME}. A bare $ is left alone, so passwords may hold one.
var varRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expand fills in ${NAME} from other variables. Platforms that hand out
// the database address in their own variables, such as DB_URL, can set
// DATABASE_URL=${DB_URL}. The image has no shell to do this for them.
func (r *reader) expand(v string) string {
	return varRef.ReplaceAllStringFunc(v, func(m string) string {
		name := varRef.FindStringSubmatch(m)[1]
		val := r.getenv(name)
		if val == "" {
			r.fail("%s is empty, but DATABASE_URL refers to it", name)
		}
		return val
	})
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?$`)

// reader collects every config error so the user sees them all at once.
type reader struct {
	getenv func(string) string
	errs   []error
}

func (r *reader) fail(format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf(format, args...))
}

func (r *reader) str(key, def string) string {
	if v := strings.TrimSpace(r.getenv(key)); v != "" {
		return v
	}
	return def
}

func (r *reader) required(key string) string {
	v := r.str(key, "")
	if v == "" {
		r.fail("%s is required", key)
	}
	return v
}

func (r *reader) bool(key string) bool {
	v := r.str(key, "false")
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.fail("%s must be true or false", key)
	}
	return b
}

func (r *reader) int(key string, def int) int {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		r.fail("%s must be a whole number", key)
	}
	return n
}

func (r *reader) duration(key string, def time.Duration) time.Duration {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		r.fail("%s must be a positive duration such as 8h", key)
	}
	return d
}

func (r *reader) list(key, def string) []string {
	var out []string
	for _, s := range strings.Split(r.str(key, def), ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
