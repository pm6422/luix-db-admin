package config

import (
	"slices"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	const secret = "0123456789abcdef"
	oidc := map[string]string{
		"APP_SECRET_KEY": secret, "AUTH_MODE": "OIDC", "ADMIN_EMAILS": " a@x.dev, ,b@x.dev ",
		"OIDC_ISSUER_URI": "https://id.example.com/", "OIDC_CLIENT_ID": "id", "OIDC_CLIENT_SECRET": "s",
	}
	with := func(base map[string]string, key, value string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		m[key] = value
		return m
	}
	local := map[string]string{"APP_SECRET_KEY": secret, "AUTH_MODE": "local", "ADMIN_PASSWORD": "pw"}

	for name, tc := range map[string]struct {
		env     map[string]string
		wantErr string // empty when the configuration is valid
	}{
		"local":            {local, ""},
		"oidc":             {oidc, ""},
		"oidc by default":  {with(oidc, "AUTH_MODE", ""), ""},
		"nothing set":      {nil, "APP_SECRET_KEY"},
		"no password":      {with(local, "ADMIN_PASSWORD", "  "), "ADMIN_PASSWORD"},
		"short secret":     {with(local, "APP_SECRET_KEY", "short"), "APP_SECRET_KEY"},
		"oidc roles":       {with(oidc, "ADMIN_EMAILS", " , "), ""},
		"oidc own scopes":  {with(with(oidc, "ADMIN_EMAILS", ""), "OIDC_SCOPES", "openid roles"), ""},
		"no client":        {with(oidc, "OIDC_CLIENT_ID", ""), "OIDC_CLIENT_ID"},
		"unknown mode":     {with(local, "AUTH_MODE", "none"), "AUTH_MODE"},
		"no time":          {with(local, "QUERY_TIMEOUT_SEC", "0"), "QUERY_TIMEOUT_SEC"},
		"too many rows":    {with(local, "QUERY_MAX_ROWS", "1000000"), "QUERY_MAX_ROWS"},
		"history":          {with(local, "HISTORY_RETENTION_DAYS", "-1"), "HISTORY_RETENTION_DAYS"},
		"bad port":         {with(local, "SERVER_PORT", "x"), "SERVER_PORT"},
		"address path":     {with(local, "APP_URL", "https://x.dev/db"), "APP_URL"},
		"address relative": {with(local, "APP_URL", "x.dev"), "APP_URL"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir()) // away from any .env
			for _, key := range []string{"APP_SECRET_KEY", "AUTH_MODE", "ADMIN_USERNAME", "ADMIN_PASSWORD", "ADMIN_EMAILS", "APP_URL",
				"SERVER_PORT", "QUERY_TIMEOUT_SEC", "QUERY_MAX_ROWS", "HISTORY_RETENTION_DAYS", "OIDC_ISSUER_URI", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_SCOPES"} {
				t.Setenv(key, tc.env[key])
			}
			c, err := Load()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got error %v, want one about %s", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(name, "oidc") && c.AuthMode != AuthOIDC {
				t.Errorf("got mode %q", c.AuthMode)
			}
			if name == "oidc" && (c.AuthMode != AuthOIDC || !slices.Equal(c.AdminEmails, []string{"a@x.dev", "b@x.dev"})) {
				t.Errorf("unexpected configuration: %+v", c)
			}
			wantScopes := map[string][]string{
				"oidc": {"openid", "profile", "email"}, "oidc roles": {"openid", "profile", "email", "roles"}, "oidc own scopes": {"openid", "roles"},
			}[name]
			if wantScopes != nil && !slices.Equal(c.OIDC.Scopes, wantScopes) {
				t.Errorf("got scopes %v, want %v", c.OIDC.Scopes, wantScopes)
			}
			if name == "local" && (c.AuthMode != AuthLocal || c.AdminUsername != "admin" || c.Port != 8030 || c.QueryMaxRows != 1000 || c.HistoryKept.Hours() != 720) {
				t.Errorf("unexpected defaults: %+v", c)
			}
		})
	}
}
