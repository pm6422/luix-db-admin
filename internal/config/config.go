// Package config reads the application configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"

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
	if err := godotenv.Load(".env"); err != nil && !os.IsNotExist(err) {
		return Config{}, fmt.Errorf("read .env: %w", err)
	}
	c := Config{
		LogLevel:      env("LOG_LEVEL", "info"),
		DBPath:        filepath.Join(env("DATA_DIR", "/data"), "luix-db-admin.db"),
		StaticDir:     env("STATIC_DIR", "static"),
		AppURL:        strings.TrimRight(env("APP_URL", "http://localhost:8030"), "/"),
		SecretKey:     env("APP_SECRET_KEY", ""),
		AuthMode:      strings.ToLower(env("AUTH_MODE", AuthLocal)),
		AdminUsername: env("ADMIN_USERNAME", "admin"),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"), // spaces may be intended
		AdminEmails:   list(env("ADMIN_EMAILS", "")),
		OIDC: OIDC{
			// Kept as given: the issuer must match the provider's own spelling exactly.
			IssuerURI:    env("OIDC_ISSUER_URI", ""),
			ClientID:     env("OIDC_CLIENT_ID", ""),
			ClientSecret: env("OIDC_CLIENT_SECRET", ""),
			Scopes:       strings.Fields(env("OIDC_SCOPES", "openid profile email")),
		},
	}

	var problems []string
	for _, root := range list(env("SQLITE_ROOTS", "/databases")) {
		if !filepath.IsAbs(root) {
			problems = append(problems, "SQLITE_ROOTS must contain absolute paths")
		}
		c.SQLiteRoots = append(c.SQLiteRoots, filepath.Clean(root))
	}
	number := func(key string, def, least, most int) int {
		n, err := strconv.Atoi(env(key, strconv.Itoa(def)))
		if err != nil || n < least || n > most {
			problems = append(problems, fmt.Sprintf("%s must be a number between %d and %d", key, least, most))
		}
		return n
	}
	c.QueryTimeout = time.Duration(number("QUERY_TIMEOUT_SEC", 60, 1, 24*60*60)) * time.Second
	c.QueryMaxRows = number("QUERY_MAX_ROWS", 1000, 1, 10_000)
	c.HistoryKept = time.Duration(number("HISTORY_RETENTION_DAYS", 30, 0, 3650)) * 24 * time.Hour
	var connectionProblems []string
	c.Connections, connectionProblems = connections()
	problems = append(problems, connectionProblems...)
	c.Port = number("SERVER_PORT", 8030, 1, 65535)
	if u, err := url.Parse(c.AppURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
		problems = append(problems, "APP_URL must look like https://db.example.com")
	}
	if len(c.SecretKey) < minSecretLength {
		problems = append(problems, fmt.Sprintf("APP_SECRET_KEY is required and needs at least %d characters", minSecretLength))
	}
	switch c.AuthMode {
	case AuthLocal:
		if strings.TrimSpace(c.AdminPassword) == "" {
			problems = append(problems, "ADMIN_PASSWORD is required when AUTH_MODE=local")
		}
	case AuthOIDC:
		if c.OIDC.IssuerURI == "" || c.OIDC.ClientID == "" || c.OIDC.ClientSecret == "" {
			problems = append(problems, "OIDC_ISSUER_URI, OIDC_CLIENT_ID and OIDC_CLIENT_SECRET are required when AUTH_MODE=oidc")
		}
		if len(c.AdminEmails) == 0 {
			if !slices.Contains(c.OIDC.Scopes, rolesScope) {
				c.OIDC.Scopes = append(c.OIDC.Scopes, rolesScope)
			}
		}
	default:
		problems = append(problems, "AUTH_MODE must be local or oidc")
	}
	if len(problems) > 0 {
		return Config{}, errors.New(strings.Join(problems, "; "))
	}
	return c, nil
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func list(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
