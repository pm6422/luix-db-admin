// Package config reads the application configuration from environment variables.
package config

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pm6422/luix-go/env"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

const (
	AppName = "Luix DB Admin"

	AuthLocal = "local"
	AuthOIDC  = "oidc"

	// AdminRole is the role at the identity provider that allows signing in when ADMIN_EMAILS is empty.
	AdminRole  = "luix-db-admin:admin"
	rolesScope = "roles"

	minSecretLength = 16
)

// Config is the complete application configuration.
type Config struct {
	Profile   string // "prod" in the container image, "dev" otherwise; only shown at startup
	Port      int
	LogLevel  string
	DBPath    string
	StaticDir string
	AppURL    string // public address, without a trailing slash
	SecretKey string

	AuthMode      string // AuthLocal or AuthOIDC
	AdminUsername string
	AdminPassword string
	AdminEmails   []string // empty: the identity provider decides with AdminRole
	OIDC          OIDC

	Connections  []Connection
	SQLiteRoots  []string // folders whose SQLite files may be opened
	QueryTimeout time.Duration
	QueryMaxRows int           // shown for each statement of a script
	HistoryKept  time.Duration // 0 stores no history
}

// Connection is a database that is configured in the environment.
type Connection struct {
	Key  string // lower case
	Name string
	engine.Target
}

// OIDC holds the identity provider settings.
type OIDC struct {
	IssuerURI    string
	ClientID     string
	ClientSecret string
	Scopes       []string
}

// Load reads .env (which never overrides real variables) and the environment. It reports every
// problem at once. Nothing that protects the server has a default value.
func Load() (Config, error) {
	e := env.Load()
	c := Config{
		Profile:       e.String("APP_ENV", "dev"),
		LogLevel:      e.String("LOG_LEVEL", "info"),
		DBPath:        filepath.Join(e.String("DATA_DIR", "/data"), "luix-db-admin.db"),
		StaticDir:     e.String("STATIC_DIR", "static"),
		AppURL:        e.Origin("APP_URL", "http://localhost:3040"),
		SecretKey:     e.String("APP_SECRET_KEY", ""),
		AuthMode:      e.OneOf("AUTH_MODE", AuthOIDC, AuthOIDC, AuthLocal),
		AdminUsername: e.String("ADMIN_USERNAME", "admin"),
		AdminPassword: e.Secret("ADMIN_PASSWORD", ""),
		AdminEmails:   e.List("ADMIN_EMAILS", ""),
		OIDC: OIDC{
			// Kept as given: the issuer must match the provider's own spelling exactly.
			IssuerURI:    e.String("OIDC_ISSUER_URI", ""),
			ClientID:     e.String("OIDC_CLIENT_ID", ""),
			ClientSecret: e.String("OIDC_CLIENT_SECRET", ""),
			Scopes:       strings.Fields(e.String("OIDC_SCOPES", "openid profile email")),
		},
	}

	for _, root := range e.List("SQLITE_ROOTS", "/databases") {
		if !filepath.IsAbs(root) {
			e.Problem("SQLITE_ROOTS must contain absolute paths")
		}
		c.SQLiteRoots = append(c.SQLiteRoots, filepath.Clean(root))
	}
	c.QueryTimeout = time.Duration(e.Int("QUERY_TIMEOUT_SEC", 60, 1, 24*60*60)) * time.Second
	c.QueryMaxRows = e.Int("QUERY_MAX_ROWS", 1000, 1, 10_000)
	c.HistoryKept = time.Duration(e.Int("HISTORY_RETENTION_DAYS", 30, 0, 3650)) * 24 * time.Hour
	c.Connections = connections(e)
	c.Port = e.Int("SERVER_PORT", 3040, 1, 65535)
	if len(c.SecretKey) < minSecretLength {
		e.Problem("APP_SECRET_KEY is required and needs at least %d characters", minSecretLength)
	}
	switch c.AuthMode {
	case AuthLocal:
		if c.AdminPassword == "" {
			e.Problem("ADMIN_PASSWORD is required when AUTH_MODE=local")
		}
	case AuthOIDC:
		if c.OIDC.IssuerURI == "" || c.OIDC.ClientID == "" || c.OIDC.ClientSecret == "" {
			e.Problem("OIDC_ISSUER_URI, OIDC_CLIENT_ID and OIDC_CLIENT_SECRET are required when AUTH_MODE=oidc")
		}
		if len(c.AdminEmails) == 0 {
			if !slices.Contains(c.OIDC.Scopes, rolesScope) {
				c.OIDC.Scopes = append(c.OIDC.Scopes, rolesScope)
			}
		}
	}
	return c, e.Err()
}
