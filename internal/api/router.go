// Package api serves the web interface and its REST API.
package api

import (
	"net/http"
	"strings"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/pm6422/luix-go/account"
	"github.com/pm6422/luix-go/auth"
	"github.com/pm6422/luix-go/web"

	"github.com/pm6422/luix-db-admin/internal/service"
)

const contentSecurityPolicy = "default-src 'self'; " +
	"img-src 'self' data: https:; " + // https: for account pictures
	"style-src 'self' 'unsafe-inline'; " +
	"object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

// Deps are the collaborators of the HTTP layer. Exactly one of Local and OIDC is set.
type Deps struct {
	StaticDir string
	Sessions  *scs.SessionManager
	Accounts  *account.Service
	Local     *auth.LocalHandler
	OIDC      *auth.OIDCHandler
	Service   *service.Service
}

// NewRouter builds the HTTP handler of the application.
func NewRouter(deps Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, web.SecurityHeaders, strictHeaders)
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		web.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Group(func(r chi.Router) {
		r.Use(
			middleware.RealIP, // for the sign-in limiter
			http.NewCrossOriginProtection().Handler,
			web.NoStoreMiddleware,
			web.AdaptiveSecureCookieMiddleware(deps.Sessions.Cookie.Name),
			deps.Sessions.LoadAndSave,
		)
		if deps.Local != nil {
			r.Use(deps.Local.RevokeStaleSessions)
		}
		r.Use(auth.SessionSyncMiddleware(deps.Sessions, deps.Accounts, "/api/", "/?error=account_disabled"))

		if deps.OIDC != nil {
			deps.OIDC.RegisterRoutes(r)
		} else {
			deps.Local.RegisterRoutes(r)
		}

		r.Group(func(r chi.Router) {
			r.Use(auth.RequireRole(account.DefaultAdminRole, "/api/", "/"))
			account.NewHandler(deps.Accounts, auth.UserFromRequest).RegisterAuthenticatedRoutes(r)
			databases{deps.Service}.routes(r)
			databases{deps.Service}.queryRoutes(r)
			databases{deps.Service}.exportRoutes(r)
		})
	})

	r.NotFound(web.SPAHandler(deps.StaticDir, []string{"/api/"}).ServeHTTP)
	return r
}

// strictHeaders also limits what a page can load, because it shows content from arbitrary databases.
func strictHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("Referrer-Policy", "same-origin")
		// File names under /assets/ change with their content; everything else must be checked.
		if !strings.HasPrefix(r.URL.Path, "/assets/") {
			h.Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}
