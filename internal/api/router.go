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

const (
	// Public endpoints are not under /api/: a request with a revoked session is refused there,
	// which would also block signing in again.
	oidcLoginPath = "/open-api/auth/oidc"
	// OIDCCallbackPath is registered with the identity provider.
	OIDCCallbackPath = "/open-api/auth/callback"

	contentSecurityPolicy = "default-src 'self'; " +
		"img-src 'self' data: https:; " + // https: for account pictures
		"style-src 'self' 'unsafe-inline'; " +
		"object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
)

// Deps are the collaborators of the HTTP layer. Exactly one of Local and OIDC is set.
type Deps struct {
	StaticDir  string
	Sessions   *scs.SessionManager
	Accounts   *account.Service
	Local      *auth.LocalHandler
	OIDC       *auth.OIDCHandler
	OIDCOrigin string
	Service    *service.Service
}

// NewRouter builds the HTTP handler of the application.
func NewRouter(deps Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, securityHeaders)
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

		accounts := account.NewHandler(deps.Accounts, auth.UserFromRequest)
		accounts.RegisterPublicRoutes(r)
		authRoutes(r, deps)

		r.Group(func(r chi.Router) {
			r.Use(auth.RequireRole(account.DefaultAdminRole, "/api/", "/"))
			accounts.RegisterAuthenticatedRoutes(r)
			databases{deps.Service}.routes(r)
			databases{deps.Service}.queryRoutes(r)
			databases{deps.Service}.exportRoutes(r)
		})
	})

	r.NotFound(web.SPAHandler(deps.StaticDir, []string{"/api/", "/open-api/"}).ServeHTTP)
	return r
}

func authRoutes(r chi.Router, deps Deps) {
	if deps.OIDC != nil {
		r.Get("/open-api/auth/config", func(w http.ResponseWriter, _ *http.Request) {
			resp := struct {
				Mode         string `json:"mode"`
				OIDCLoginURL string `json:"oidcLoginUrl"`
				OIDCOrigin   string `json:"oidcOrigin,omitempty"`
			}{
				Mode:         "oidc",
				OIDCLoginURL: oidcLoginPath,
				OIDCOrigin:   deps.OIDCOrigin,
			}
			web.WriteJSON(w, http.StatusOK, resp)
		})
		r.Get(oidcLoginPath, deps.OIDC.HandleLogin)
		r.Get(OIDCCallbackPath, deps.OIDC.HandleCallback)
		r.Post("/open-api/auth/logout", deps.OIDC.HandleLogout)
		// Passport reports here that the user signed out of, or switched accounts in, another application.
		r.Post("/open-api/auth/backchannel-logout", deps.OIDC.HandleBackchannelLogout)
		return
	}
	r.Get("/open-api/auth/config", auth.ConfigHandler(""))
	r.Post("/open-api/auth/login", deps.Local.HandleLogin)
	r.Post("/open-api/auth/logout", auth.LocalLogoutHandler(deps.Sessions))
}

// securityHeaders limits what a page can load, because it shows content from arbitrary databases.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		// File names under /assets/ change with their content; everything else must be checked.
		if !strings.HasPrefix(r.URL.Path, "/assets/") {
			h.Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}
