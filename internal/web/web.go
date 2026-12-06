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

// Package web serves the browser UI: server-rendered pages with a little plain JS.
package web

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/glenr-technologies/dawnline/internal/auth"
	"github.com/glenr-technologies/dawnline/internal/config"
	"github.com/glenr-technologies/dawnline/internal/service"
	"github.com/glenr-technologies/dawnline/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

// Server serves the UI.
type Server struct {
	cfg   *config.Config
	svc   *service.Service
	auth  *auth.Auth
	oidc  *auth.OIDC // nil in dev mode without an IdP
	log   *slog.Logger
	pages map[string]*template.Template

	// RefreshKnowledge starts a fetch of the knowledge sources. Optional.
	RefreshKnowledge func()
}

// New parses the templates and returns a Server.
func New(cfg *config.Config, svc *service.Service, a *auth.Auth, o *auth.OIDC, log *slog.Logger) *Server {
	s := &Server{cfg: cfg, svc: svc, auth: a, oidc: o, log: log}
	s.pages = parsePages(template.FuncMap{
		"markdown": markdown,
		"date":     func(t time.Time) string { return t.Format("2 Jan 2006 15:04") },
		"status":   statusLabel,
		"lower":    strings.ToLower,
		"deref":    func(p *int64) int64 { return *p },
		"join":     strings.Join,
		"dict":     dict,
		"initials": initials,
		"prefix":   strings.HasPrefix,
	})
	return s
}

// Register adds the UI routes to mux.
func (s *Server) Register(mux *http.ServeMux) {
	static, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /logout", s.logout)
	if s.oidc != nil {
		mux.HandleFunc("GET /auth/login", s.oidc.Login)
		mux.HandleFunc("GET /auth/callback", s.oidc.Callback)
	}
	if s.cfg.DevMode {
		mux.HandleFunc("POST /dev/login", s.devLogin)
	}

	mux.HandleFunc("GET /tickets", s.signedIn(s.ticketsPage))
	mux.HandleFunc("GET /tickets/new", s.signedIn(s.newTicketPage))
	mux.HandleFunc("POST /tickets", s.signedIn(s.createTicket))
	mux.HandleFunc("GET /tickets/{ref}", s.signedIn(s.ticketPage))
	mux.HandleFunc("POST /tickets/{ref}/replies", s.signedIn(s.reply))
	mux.HandleFunc("POST /tickets/{ref}/reopen", s.signedIn(s.reopen))
	mux.HandleFunc("POST /tickets/{ref}/update", s.signedIn(s.updateTicket))
	mux.HandleFunc("POST /tickets/{ref}/notes", s.signedIn(s.addNote))
	mux.HandleFunc("GET /drafts", s.signedIn(s.draftsPage))
	mux.HandleFunc("POST /drafts/{id}/approve", s.signedIn(s.approveDraft))
	mux.HandleFunc("POST /drafts/{id}/reject", s.signedIn(s.rejectDraft))
	mux.HandleFunc("POST /triage/{id}/apply", s.signedIn(s.applyTriage))
	mux.HandleFunc("POST /triage/{id}/dismiss", s.signedIn(s.dismissTriage))
	mux.HandleFunc("GET /announcements", s.signedIn(s.announcementsPage))
	mux.HandleFunc("POST /announcements", s.signedIn(s.publishAnnouncement))
	mux.HandleFunc("GET /admin/agents", s.signedIn(s.agentsPage))
	mux.HandleFunc("POST /admin/agents", s.signedIn(s.createAgent))
	mux.HandleFunc("POST /admin/agents/{id}/disable", s.signedIn(s.disableAgent))
	mux.HandleFunc("GET /admin/webhooks", s.signedIn(s.webhooksPage))
	mux.HandleFunc("POST /admin/webhooks", s.signedIn(s.createWebhook))
	mux.HandleFunc("POST /admin/webhooks/{id}/delete", s.signedIn(s.deleteWebhook))
	mux.HandleFunc("POST /admin/deliveries/{id}/retry", s.signedIn(s.retryDelivery))
	mux.HandleFunc("GET /admin/audit", s.signedIn(s.auditPage))
	mux.HandleFunc("GET /admin/knowledge", s.signedIn(s.knowledgePage))
	mux.HandleFunc("POST /admin/knowledge", s.signedIn(s.createSource))
	mux.HandleFunc("POST /admin/knowledge/refresh", s.signedIn(s.refreshSources))
	mux.HandleFunc("POST /admin/knowledge/{id}/delete", s.signedIn(s.deleteSource))
	mux.HandleFunc("GET /solutions", s.signedIn(s.solutionsPage))
	mux.HandleFunc("POST /solutions/{id}/approve", s.signedIn(s.approveSolution))
	mux.HandleFunc("POST /solutions/{id}/reject", s.signedIn(s.rejectSolution))

	mux.HandleFunc("GET /settings/tokens", s.signedIn(s.tokensPage))
	mux.HandleFunc("POST /settings/tokens", s.signedIn(s.createToken))
	mux.HandleFunc("POST /settings/tokens/{id}/revoke", s.signedIn(s.revokeToken))
	mux.HandleFunc("POST /settings/apps/revoke", s.signedIn(s.revokeGrant))
	mux.HandleFunc("GET /oauth/authorize", s.signedIn(s.authorizePage))
	mux.HandleFunc("POST /oauth/authorize", s.signedIn(s.authorize))

	mux.HandleFunc("GET /admin/orgs", s.signedIn(s.orgsPage))
	mux.HandleFunc("POST /admin/orgs", s.signedIn(s.createOrg))
	mux.HandleFunc("GET /admin/orgs/{id}", s.signedIn(s.orgPage))
	mux.HandleFunc("POST /admin/orgs/{id}/prefix", s.signedIn(s.setTicketPrefix))
	mux.HandleFunc("POST /admin/orgs/{id}/members", s.signedIn(s.addMember))
	mux.HandleFunc("POST /admin/orgs/{id}/members/{user}/remove", s.signedIn(s.removeMember))
}

// handler is a UI handler for a signed-in caller.
type handler func(w http.ResponseWriter, r *http.Request, p store.Principal)

// signedIn sends visitors without a browser session to the login page.
// API tokens don't count: humans approve AI drafts here, so a script
// holding a token must not reach these pages.
func (s *Server) signedIn(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := auth.PrincipalFrom(r.Context())
		_, session := auth.UserFrom(r.Context())
		if !ok || p.UserID == 0 || !session {
			http.Redirect(w, r, "/login?next="+r.URL.RequestURI(), http.StatusFound)
			return
		}
		h(w, r, p)
	}
}

// page is what every template receives.
type page struct {
	Title   string
	Path    string // the request path, to mark the current nav item
	Brand   config.Brand
	User    store.User
	P       store.Principal
	Flash   string
	Banners []store.Announcement
	Data    any
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name, title string, data any) {
	t, ok := s.pages[name]
	if !ok {
		panic("web: no template " + name)
	}
	pg := page{Title: title, Path: r.URL.Path, Brand: s.cfg.Brand, Data: data, Flash: r.URL.Query().Get("flash")}
	pg.User, _ = auth.UserFrom(r.Context())
	pg.P, _ = auth.PrincipalFrom(r.Context())
	if pg.P.UserID != 0 {
		// A failed banner lookup should not break the page.
		pg.Banners, _ = s.svc.Banners(r.Context(), pg.P)
	}

	tmpl := "layout"
	if r.Header.Get("X-Partial") == "true" && t.Lookup("partial") != nil {
		tmpl = "partial"
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, tmpl, pg); err != nil {
		s.log.Error("render", "template", name, "err", err)
		http.Error(w, "Something went wrong.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	buf.WriteTo(w)
}

// fail turns a service error into a response. Not found and forbidden
// look the same as a missing page for anything outside the caller's orgs.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var inv *service.InvalidError
	switch {
	case errors.Is(err, service.ErrNotFound):
		s.render(w, r, http.StatusNotFound, "error", "Not found", "This page doesn't exist, or you don't have access to it.")
	case errors.Is(err, service.ErrForbidden):
		s.render(w, r, http.StatusForbidden, "error", "Not allowed", "You don't have permission to do that.")
	case errors.As(err, &inv):
		s.render(w, r, http.StatusBadRequest, "error", "Check your input", inv.Msg)
	default:
		s.log.Error("request failed", "path", r.URL.Path, "err", err)
		s.render(w, r, http.StatusInternalServerError, "error", "Error", "Something went wrong. Please try again.")
	}
}

// back redirects to path with a short message for the user.
func back(w http.ResponseWriter, r *http.Request, path, flash string) {
	if flash != "" {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		path += sep + "flash=" + template.URLQueryEscaper(flash)
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}

func pathID(r *http.Request, name string) int64 {
	id, _ := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.PrincipalFrom(r.Context()); !ok {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	http.Redirect(w, r, "/tickets", http.StatusFound)
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	next := auth.LocalPath(r.URL.Query().Get("next"))
	s.render(w, r, http.StatusOK, "login", "Sign in", map[string]any{
		"Next":    next,
		"OIDC":    s.oidc != nil,
		"DevMode": s.cfg.DevMode,
	})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.SignOut(w, r); err != nil {
		s.log.Error("sign out", "err", err)
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// devLogin signs in as anyone. It exists only when DEV_MODE=true, which
// the config refuses in production.
func (s *Server) devLogin(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	if email == "" {
		s.fail(w, r, &service.InvalidError{Msg: "Email is required."})
		return
	}
	role := store.Role(r.FormValue("role"))
	if role != store.RoleAgent && role != store.RoleAdmin {
		role = store.RoleCustomer
	}
	var orgs []store.OrgRef
	for _, name := range strings.Split(r.FormValue("orgs"), ",") {
		if name = strings.TrimSpace(name); name != "" {
			orgs = append(orgs, store.OrgRef{ExternalID: "dev:" + name, Name: name})
		}
	}
	login := store.Login{
		Subject: "dev:" + strings.ToLower(email), Email: email, EmailVerified: true,
		Name: strings.TrimSpace(r.FormValue("name")), Role: role,
	}
	if err := s.auth.SignIn(w, r, login, orgs); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, auth.LocalPath(r.FormValue("next")), http.StatusSeeOther)
}

func (s *Server) orgsPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if !p.IsHumanAgent() {
		s.fail(w, r, service.ErrNotFound)
		return
	}
	orgs, err := s.svc.ListOrgs(r.Context(), p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "orgs", "Orgs", map[string]any{
		"Orgs": orgs, "Manual": s.cfg.OrgSource == "manual",
	})
}

func (s *Server) createOrg(w http.ResponseWriter, r *http.Request, p store.Principal) {
	org, err := s.svc.CreateOrg(r.Context(), p, r.FormValue("name"), r.FormValue("prefix"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/admin/orgs/"+strconv.FormatInt(org.ID, 10), "Org created.")
}

func (s *Server) orgPage(w http.ResponseWriter, r *http.Request, p store.Principal) {
	if !p.IsHumanAgent() {
		s.fail(w, r, service.ErrNotFound)
		return
	}
	org, members, err := s.svc.GetOrg(r.Context(), p, pathID(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, "org", org.Name, map[string]any{
		"Org": org, "Members": members, "Manual": s.cfg.OrgSource == "manual",
	})
}

func (s *Server) setTicketPrefix(w http.ResponseWriter, r *http.Request, p store.Principal) {
	id := pathID(r, "id")
	if err := s.svc.SetTicketPrefix(r.Context(), p, id, r.FormValue("prefix")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/admin/orgs/"+strconv.FormatInt(id, 10), "Ticket prefix saved.")
}

func (s *Server) addMember(w http.ResponseWriter, r *http.Request, p store.Principal) {
	id := pathID(r, "id")
	if err := s.svc.AddMember(r.Context(), p, id, r.FormValue("email")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/admin/orgs/"+strconv.FormatInt(id, 10), "Member added.")
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, p store.Principal) {
	id := pathID(r, "id")
	if err := s.svc.RemoveMember(r.Context(), p, id, pathID(r, "user")); err != nil {
		s.fail(w, r, err)
		return
	}
	back(w, r, "/admin/orgs/"+strconv.FormatInt(id, 10), "Member removed.")
}

// dict builds a map for passing several values to a sub-template.
func dict(kv ...any) map[string]any {
	m := make(map[string]any, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i].(string)] = kv[i+1]
	}
	return m
}

// initials turns "Alice Acme" into "AA" for an avatar.
func initials(name string) string {
	var out []rune
	for _, word := range strings.Fields(name) {
		out = append(out, unicode.ToUpper([]rune(word)[0]))
		if len(out) == 2 {
			break
		}
	}
	if len(out) == 0 {
		return "?"
	}
	return string(out)
}

func parsePages(funcs template.FuncMap) map[string]*template.Template {
	layout := template.Must(template.New("layout").Funcs(funcs).ParseFS(templateFS, "templates/layout.html", "templates/draft.html", "templates/icons.html"))
	names, _ := fs.Glob(templateFS, "templates/*.html")
	pages := map[string]*template.Template{}
	for _, file := range names {
		name := strings.TrimSuffix(strings.TrimPrefix(file, "templates/"), ".html")
		if name == "layout" || name == "draft" || name == "icons" {
			continue
		}
		pages[name] = template.Must(template.Must(layout.Clone()).ParseFS(templateFS, file))
	}
	return pages
}
