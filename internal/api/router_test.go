package api

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/pm6422/luix-go/auth"

	dbadmin "github.com/pm6422/luix-db-admin"
	"github.com/pm6422/luix-db-admin/internal/config"
	"github.com/pm6422/luix-db-admin/internal/service"
	"github.com/pm6422/luix-go/sqlite"
)

const protectedPath = "/api/time-zones"

func openStore(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "data", "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := sqlite.Migrate(t.Context(), conn, dbadmin.Migrations); err != nil {
		t.Fatal(err)
	}
	return conn
}

func localConfig() config.Config {
	return config.Config{AuthMode: config.AuthLocal, AdminUsername: "admin", AdminPassword: "correct horse", SecretKey: "0123456789abcdef"}
}

// startApp runs the application. A non-nil jar carries the browser's cookies.
func startApp(t *testing.T, cfg config.Config, conn *sql.DB, jar http.CookieJar) (*httptest.Server, *http.Client) {
	t.Helper()
	srv := httptest.NewUnstartedServer(nil)
	cfg.AppURL = "http://" + srv.Listener.Addr().String()
	cfg.OIDC.AppURL, cfg.OIDC.LazyDiscovery = cfg.AppURL, true
	cfg.StaticDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(cfg.StaticDir, "index.html"), []byte("page"), 0o600); err != nil {
		t.Fatal(err)
	}
	deps, stop, err := NewAuth(context.Background(), cfg, conn)
	if err != nil {
		t.Fatal(err)
	}
	if deps.Service, err = service.New(cfg, conn); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(deps.Service.Close)
	srv.Config.Handler = NewRouter(deps)
	srv.Start()
	t.Cleanup(func() { srv.Close(); stop() })
	return srv, &http.Client{Jar: jar}
}

func newJar(t *testing.T) http.CookieJar {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return jar
}

func status(t *testing.T, client *http.Client, method, url, body string, headers ...string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func expect(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got status %d, want %d", what, got, want)
	}
}

func TestLocalSignIn(t *testing.T) {
	conn, jar := openStore(t), newJar(t)
	srv, client := startApp(t, localConfig(), conn, jar)
	login := srv.URL + "/api/auth/login"

	expect(t, "health", status(t, client, "GET", srv.URL+"/health", ""), 200)
	expect(t, "page", status(t, client, "GET", srv.URL+"/account", ""), 200)
	expect(t, "before sign-in", status(t, client, "GET", srv.URL+protectedPath, ""), 401)
	expect(t, "wrong password", status(t, client, "POST", login, `{"username":"admin","password":"wrong"}`), 401)
	expect(t, "wrong password gives no access", status(t, client, "GET", srv.URL+protectedPath, ""), 401)

	good := `{"username":"admin","password":"correct horse"}`
	expect(t, "other site", status(t, client, "POST", login, good, "Origin", "https://evil.example", "Sec-Fetch-Site", "cross-site"), 403)
	expect(t, "sign-in", status(t, client, "POST", login, good), 200)
	expect(t, "after sign-in", status(t, client, "GET", srv.URL+protectedPath, ""), 200)

	expect(t, "sign-out", status(t, client, "POST", srv.URL+"/api/auth/logout", ""), 200)
	expect(t, "after sign-out", status(t, client, "GET", srv.URL+protectedPath, ""), 401)
}

func TestPasswordChangeEndsSessions(t *testing.T) {
	conn, jar := openStore(t), newJar(t)
	srv, client := startApp(t, localConfig(), conn, jar)
	expect(t, "sign-in", status(t, client, "POST", srv.URL+"/api/auth/login", `{"username":"admin","password":"correct horse"}`), 200)

	// Cookies ignore the port, so the second server receives the same session.
	same, client := startApp(t, localConfig(), conn, jar)
	expect(t, "after a restart", status(t, client, "GET", same.URL+protectedPath, ""), 200)

	cfg := localConfig()
	cfg.AdminPassword = "new password"
	changed, client := startApp(t, cfg, conn, jar)
	expect(t, "after a password change", status(t, client, "GET", changed.URL+protectedPath, ""), 401)
	expect(t, "new sign-in", status(t, client, "POST", changed.URL+"/api/auth/login", `{"username":"admin","password":"new password"}`), 200)
}

func TestOIDCSignIn(t *testing.T) {
	for name, tc := range map[string]struct {
		email    string
		verified bool
		want     int
	}{
		"listed":     {"Admin@example.com", true, 200},
		"not listed": {"other@example.com", true, 401},
		"unverified": {"admin@example.com", false, 401},
	} {
		t.Run(name, func(t *testing.T) {
			provider := newProvider(t, tc.email, tc.verified)
			conn, jar := openStore(t), newJar(t)
			cfg := config.Config{
				AuthMode: config.AuthOIDC, SecretKey: "0123456789abcdef", AdminEmails: []string{"admin@example.com"},
				OIDC: auth.OIDCConfig{IssuerURI: provider.URL, ClientID: "client", ClientSecret: "secret", Scopes: []string{"openid", "email"}},
			}
			srv, client := startApp(t, cfg, conn, jar)
			// The client follows the redirects to the provider and back.
			expect(t, "sign-in ends on a page", status(t, client, "GET", srv.URL+auth.LoginPath, ""), 200)
			expect(t, "access", status(t, client, "GET", srv.URL+protectedPath, ""), tc.want)
			expect(t, "password sign-in is absent", status(t, client, "POST", srv.URL+"/api/auth/login", "{}"), 405)

			if tc.want == 200 {
				cfg.AdminEmails = []string{"someone@example.com"}
				removed, client := startApp(t, cfg, conn, jar)
				expect(t, "after leaving the list", status(t, client, "GET", removed.URL+protectedPath, ""), 401)
			}
		})
	}
}

func TestOIDCRoleSignIn(t *testing.T) {
	for name, tc := range map[string]struct {
		roles []string
		want  int
	}{
		"role":       {[]string{"video:admin", config.AdminRole}, 200},
		"other role": {[]string{"video:admin"}, 401},
		"no roles":   {nil, 401},
	} {
		t.Run(name, func(t *testing.T) {
			provider := newProvider(t, "admin@example.com", true, tc.roles...)
			conn, jar := openStore(t), newJar(t)
			cfg := localConfig()
			cfg.AuthMode = config.AuthOIDC
			cfg.OIDC = auth.OIDCConfig{IssuerURI: provider.URL, ClientID: "client", ClientSecret: "secret", Scopes: []string{"openid", "email", "roles"}}
			srv, client := startApp(t, cfg, conn, jar)
			status(t, client, "GET", srv.URL+auth.LoginPath, "")
			expect(t, "access", status(t, client, "GET", srv.URL+protectedPath, ""), tc.want)
		})
	}
}

// Without ADMIN_EMAILS the role decides, also for those who are already signed in.
func TestRemovingEmailsEndsSessionsWithoutRole(t *testing.T) {
	provider := newProvider(t, "admin@example.com", true)
	conn, jar := openStore(t), newJar(t)
	cfg := localConfig()
	cfg.AuthMode, cfg.AdminEmails = config.AuthOIDC, []string{"admin@example.com"}
	cfg.OIDC = auth.OIDCConfig{IssuerURI: provider.URL, ClientID: "client", ClientSecret: "secret", Scopes: []string{"openid", "email"}}
	srv, client := startApp(t, cfg, conn, jar)
	status(t, client, "GET", srv.URL+auth.LoginPath, "")
	expect(t, "listed email", status(t, client, "GET", srv.URL+protectedPath, ""), 200)

	cfg.AdminEmails = nil
	byRole, client := startApp(t, cfg, conn, jar)
	expect(t, "email session without role", status(t, client, "GET", byRole.URL+protectedPath, ""), 401)
}

func TestModeChangeEndsSessions(t *testing.T) {
	provider := newProvider(t, "admin@example.com", true)
	conn, jar := openStore(t), newJar(t)
	oidc := localConfig()
	oidc.AuthMode, oidc.AdminEmails = config.AuthOIDC, []string{"admin@example.com"}
	oidc.OIDC = auth.OIDCConfig{IssuerURI: provider.URL, ClientID: "client", ClientSecret: "secret", Scopes: []string{"openid", "email"}}
	srv, client := startApp(t, oidc, conn, jar)
	status(t, client, "GET", srv.URL+auth.LoginPath, "")
	expect(t, "OIDC session", status(t, client, "GET", srv.URL+protectedPath, ""), 200)

	local, client := startApp(t, localConfig(), conn, jar)
	expect(t, "OIDC session in local mode", status(t, client, "GET", local.URL+protectedPath, ""), 401)
}

// newProvider is an identity provider that signs everybody in as one account.
func newProvider(t *testing.T, email string, verified bool, roles ...string) *httptest.Server {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: jose.JSONWebKey{Key: key, KeyID: "k"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var nonce string
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{
			"issuer": srv.URL, "authorization_endpoint": srv.URL + "/auth", "token_endpoint": srv.URL + "/token",
			"jwks_uri": srv.URL + "/jwks", "id_token_signing_alg_values_supported": []string{"ES256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "k", Algorithm: "ES256", Use: "sig"}}})
	})
	mux.HandleFunc("/auth", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		nonce = q.Get("nonce")
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=c&state="+q.Get("state"), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		payload, _ := json.Marshal(map[string]any{
			"iss": srv.URL, "aud": "client", "sub": "user-1", "email": email, "email_verified": verified, "roles": roles, "nonce": nonce,
			"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		})
		signed, err := signer.Sign(payload)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		token, _ := signed.CompactSerialize()
		reply(w, map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": token})
	})
	return srv
}
