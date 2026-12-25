package config

import (
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

var connectionURL = regexp.MustCompile(`^CONNECTION_([A-Z0-9_]+)_URL$`)

// connections reads CONNECTION_<KEY>_URL and the variables that belong to it. The problems never
// quote a URL, because it may contain a password.
func connections() (out []Connection, problems []string) {
	for _, entry := range os.Environ() {
		variable, raw, _ := strings.Cut(entry, "=")
		match := connectionURL.FindStringSubmatch(variable)
		if match == nil || strings.TrimSpace(raw) == "" {
			continue
		}
		prefix := "CONNECTION_" + match[1] + "_"
		c := Connection{Key: strings.ToLower(match[1]), Name: env(prefix+"NAME", match[1])}
		target, problem := parseConnectionURL(strings.TrimSpace(raw))
		if problem != "" {
			problems = append(problems, variable+" "+problem)
			continue
		}
		c.Target = target
		if password := os.Getenv(prefix + "PASSWORD"); password != "" {
			c.Password = password
		}
		readOnly, err := strconv.ParseBool(env(prefix+"READ_ONLY", "false"))
		if err != nil {
			problems = append(problems, prefix+"READ_ONLY must be true or false")
		}
		c.ReadOnly = readOnly
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b Connection) int { return strings.Compare(a.Key, b.Key) })
	return out, problems
}

func parseConnectionURL(raw string) (t engine.Target, problem string) {
	u, err := url.Parse(raw)
	if err != nil {
		return t, "is not a valid URL"
	}
	switch u.Scheme {
	case "postgres", "postgresql":
		t.Engine, t.Port = engine.Postgres, 5432
	case "mysql":
		t.Engine, t.Port = engine.MySQL, 3306
	case "sqlite":
		if u.Host != "" || u.Path == "" {
			return t, "must look like sqlite:///databases/app/app.db, with three slashes"
		}
		return engine.Target{Engine: engine.SQLite, FilePath: u.Path}, ""
	default:
		return t, "must start with postgres://, mysql:// or sqlite://"
	}
	if u.Hostname() == "" {
		return t, "contains no host"
	}
	t.Host = u.Hostname()
	if u.Port() != "" {
		if t.Port, err = strconv.Atoi(u.Port()); err != nil || t.Port < 1 || t.Port > 65535 {
			return t, "contains an invalid port"
		}
	}
	t.Username = u.User.Username()
	t.Password, _ = u.User.Password()
	t.Database = strings.TrimPrefix(u.Path, "/")
	t.TLSMode = u.Query().Get("sslmode")
	switch t.TLSMode {
	case "":
		t.TLSMode = engine.TLSDisable
	case engine.TLSDisable, engine.TLSRequire, engine.TLSVerifyFull:
	default:
		return t, "supports only sslmode=disable, require and verify-full"
	}
	return t, ""
}
