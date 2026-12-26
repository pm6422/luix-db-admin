package api

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/alexedwards/scs/sqlite3store"
	"github.com/pm6422/luix-go/account"
	"github.com/pm6422/luix-go/account/sqlitestore"
	"github.com/pm6422/luix-go/auth"
	"github.com/pm6422/luix-go/session"

	"github.com/pm6422/luix-db-admin/internal/config"
)

// Shorter than in other applications, because a session gives direct access to databases.
const (
	sessionLifetime = 7 * 24 * time.Hour
	sessionIdle     = 24 * time.Hour
)

// NewAuth sets up sessions and the configured sign-in mode. Call stop when the server ends.
func NewAuth(ctx context.Context, cfg config.Config, conn *sql.DB) (deps Deps, stop func(), err error) {
	sessionStore := sqlite3store.New(conn)
	sessions := session.NewManager(sessionStore, session.Config{
		CookieName: "luix_db_admin_session", Lifetime: sessionLifetime, IdleTimeout: sessionIdle, SameSite: http.SameSiteLaxMode,
	})

	// Each mode admits only its own administrators, so sessions do not survive a change of mode.
	admit := account.AdmitSubject(auth.LocalSubject(cfg.AdminUsername), account.DefaultAdminRole)
	if cfg.AuthMode == config.AuthOIDC {
		admit = account.AdmitRoles(map[string]string{config.AdminRole: account.DefaultAdminRole})
		if len(cfg.AdminEmails) > 0 {
			admit = account.AdmitEmails(cfg.AdminEmails, account.DefaultAdminRole)
		}
	}
	accounts := account.NewService(sqlitestore.New(conn), account.Properties{Admit: admit})
	deps = Deps{StaticDir: cfg.StaticDir, Sessions: sessions, Accounts: accounts}

	if cfg.AuthMode == config.AuthOIDC {
		if u, parseErr := url.Parse(cfg.OIDC.IssuerURI); parseErr == nil && u.Scheme != "" && u.Host != "" {
			deps.OIDCOrigin = u.Scheme + "://" + u.Host
		}
		deps.OIDC, err = auth.NewOIDCHandler(ctx, auth.OIDCConfig{
			IssuerURI: cfg.OIDC.IssuerURI, ClientID: cfg.OIDC.ClientID, ClientSecret: cfg.OIDC.ClientSecret,
			Scopes: cfg.OIDC.Scopes, RedirectURI: cfg.AppURL + OIDCCallbackPath, AppURL: cfg.AppURL,
			FailureErrorCode: "sign_in_failed", LazyDiscovery: true,
		}, sessions, accounts)
	} else {
		deps.Local, err = auth.NewLocalHandler(auth.LocalConfig{
			Username: cfg.AdminUsername, Password: cfg.AdminPassword, SecretKey: cfg.SecretKey,
		}, sessions, accounts)
	}
	if err != nil {
		sessionStore.StopCleanup()
		return Deps{}, nil, err
	}
	if deps.OIDC != nil {
		go func() { // whoever is signed in can keep working while the identity provider is down
			if err := deps.OIDC.Discover(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("The identity provider is not reachable yet; it is tried again at the next sign-in.", "error", err)
			}
		}()
	}
	return deps, sessionStore.StopCleanup, nil
}
