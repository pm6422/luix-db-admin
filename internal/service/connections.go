// Package service contains the rules of the application.
package service

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pm6422/luix-go/crypto"
	"github.com/pm6422/luix-go/id"

	"github.com/pm6422/luix-db-admin/internal/config"
	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/pool"
	"github.com/pm6422/luix-db-admin/internal/store"
)

// envPrefix starts the key of connections from the environment. Stored ones use their id.
const envPrefix = "env:"

var colors = []string{"", "red", "amber", "green", "blue"}

// ErrLocked means that a connection from the environment was to be changed.
var ErrLocked = errors.New("this connection is configured in the environment")

// Connection is what the interface shows. It never contains the password.
type Connection struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Engine      string `json:"engine"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	HasPassword bool   `json:"hasPassword"`
	// PasswordLost means that APP_SECRET_KEY has changed, so the password must be entered again.
	PasswordLost bool   `json:"passwordLost"`
	Database     string `json:"database"`
	FilePath     string `json:"filePath"`
	TLSMode      string `json:"tlsMode"`
	TLSCA        string `json:"tlsCa"`
	ReadOnly     bool   `json:"readOnly"`
	Color        string `json:"color"`
	Preset       bool   `json:"preset"` // from the environment
}

// ConnectionForm is the input for a stored connection.
type ConnectionForm struct {
	Name     string `json:"name"`
	Engine   string `json:"engine"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	// Password is nil to keep the stored one.
	Password *string `json:"password"`
	Database string  `json:"database"`
	FilePath string  `json:"filePath"`
	TLSMode  string  `json:"tlsMode"`
	TLSCA    string  `json:"tlsCa"`
	ReadOnly bool    `json:"readOnly"`
	Color    string  `json:"color"`
	// CreateFile creates the SQLite file if it does not exist.
	CreateFile bool `json:"createFile"`
}

// Service manages connections and works with databases.
type Service struct {
	queries *store.Queries
	crypto  *crypto.AesGcmCrypto
	pool    *pool.Pool
	files   files
	presets []config.Connection
	timeout time.Duration

	maxRows   int
	retention time.Duration // of the history
	mu        sync.Mutex
	running   map[string]execution // by id
	exports   map[string]*Export   // by id, until they are downloaded
}

// New sets up the service.
func New(cfg config.Config, db *sql.DB) (*Service, error) {
	secrets, err := crypto.NewStandard(cfg.SecretKey)
	if err != nil {
		return nil, err
	}
	return &Service{
		queries: store.New(db), crypto: secrets, pool: pool.New(), presets: cfg.Connections, timeout: cfg.QueryTimeout,
		maxRows: cfg.QueryMaxRows, retention: cfg.HistoryKept, running: map[string]execution{}, exports: map[string]*Export{},
		files: files{roots: cfg.SQLiteRoots, own: cfg.DBPath},
	}, nil
}

// Close closes all databases.
func (s *Service) Close() {
	s.closeExports()
	s.pool.CloseAll()
}

// List returns all connections, those from the environment first.
func (s *Service) List(ctx context.Context) ([]Connection, error) {
	out := []Connection{}
	for _, p := range s.presets {
		out = append(out, Connection{
			Key: envPrefix + p.Key, Name: p.Name, Engine: p.Engine, Host: p.Host, Port: p.Port, Username: p.Username,
			HasPassword: p.Password != "", Database: p.Database, FilePath: p.FilePath, TLSMode: p.TLSMode, ReadOnly: p.ReadOnly, Preset: true,
		})
	}
	rows, err := s.queries.ListConnections(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out = append(out, s.view(row))
	}
	return out, nil
}

func (s *Service) view(row store.DbConnection) Connection {
	_, err := s.password(row)
	return Connection{
		Key: row.ID, Name: row.Name, Engine: row.Engine, Host: row.Host, Port: int(row.Port), Username: row.Username,
		HasPassword: row.PasswordEncrypted != "", PasswordLost: err != nil, Database: row.DatabaseName, FilePath: row.FilePath,
		TLSMode: row.TlsMode, TLSCA: row.TlsCa, ReadOnly: row.ReadOnly, Color: row.Color,
	}
}

func (s *Service) password(row store.DbConnection) (string, error) {
	if row.PasswordEncrypted == "" {
		return "", nil
	}
	password, err := s.crypto.Decrypt(row.PasswordEncrypted)
	if err != nil {
		return "", engine.Invalid("The stored password of %s cannot be read, because APP_SECRET_KEY has changed. Please enter it again.", row.Name)
	}
	return password, nil
}

// Create stores a new connection.
func (s *Service) Create(ctx context.Context, form ConnectionForm) (Connection, error) {
	row, err := s.row(ctx, "", form)
	if err != nil {
		return Connection{}, err
	}
	row.ID = id.NextIDString()
	err = s.queries.InsertConnection(ctx, store.InsertConnectionParams(row))
	return s.view(row), err
}

// Update changes a stored connection.
func (s *Service) Update(ctx context.Context, key string, form ConnectionForm) (Connection, error) {
	row, err := s.row(ctx, key, form)
	if err != nil {
		return Connection{}, err
	}
	err = s.queries.UpdateConnection(ctx, store.UpdateConnectionParams{
		Name: row.Name, Engine: row.Engine, Host: row.Host, Port: row.Port, Username: row.Username, PasswordEncrypted: row.PasswordEncrypted,
		DatabaseName: row.DatabaseName, FilePath: row.FilePath, TlsMode: row.TlsMode, TlsCa: row.TlsCa, ReadOnly: row.ReadOnly, Color: row.Color,
		UpdatedAt: row.UpdatedAt, ID: key,
	})
	s.pool.Close(key)
	return s.view(row), err
}

// Delete removes a stored connection.
func (s *Service) Delete(ctx context.Context, key string) error {
	if strings.HasPrefix(key, envPrefix) {
		return ErrLocked
	}
	n, err := s.queries.DeleteConnection(ctx, key)
	if err == nil && n == 0 {
		err = engine.ErrNotFound
	}
	s.pool.Close(key)
	return err
}

// Test connects with the settings of a form and returns the server version. The key is empty for a
// connection that is not stored yet.
func (s *Service) Test(ctx context.Context, key string, form ConnectionForm) (string, error) {
	if form.Name == "" {
		form.Name = "New connection"
	}
	form.CreateFile = false // only when it is saved
	row, err := s.row(ctx, key, form)
	if err != nil {
		return "", err
	}
	target, err := s.target(row)
	if err != nil {
		return "", err
	}
	opened, err := pool.Open(target)
	if err != nil {
		return "", err
	}
	defer opened.Close()
	ctx, cancel := context.WithTimeout(ctx, engine.ConnectTimeout)
	defer cancel()
	return opened.Version(ctx)
}

// row checks a form and combines it with what is stored under key.
func (s *Service) row(ctx context.Context, key string, form ConnectionForm) (store.DbConnection, error) {
	fail := func(format string, args ...any) (store.DbConnection, error) {
		return store.DbConnection{}, engine.Invalid(format, args...)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	row := store.DbConnection{ID: key, CreatedAt: now, UpdatedAt: now}
	var stored store.DbConnection
	if key != "" {
		if strings.HasPrefix(key, envPrefix) {
			return row, ErrLocked
		}
		var err error
		if stored, err = s.queries.GetConnection(ctx, key); err != nil {
			return row, notFound(err)
		}
		row.CreatedAt = stored.CreatedAt
	}

	for _, value := range []*string{&form.Name, &form.Host, &form.Username, &form.Database, &form.FilePath, &form.TLSCA} {
		*value = strings.TrimSpace(*value)
	}
	if form.Name == "" || utf8.RuneCountInString(form.Name) > 100 {
		return fail("Please enter a name of at most 100 characters")
	}
	if !slices.Contains(colors, form.Color) {
		return fail("Unknown color")
	}
	existing, err := s.List(ctx)
	if err != nil {
		return row, err
	}
	for _, c := range existing {
		if c.Key != key && strings.EqualFold(c.Name, form.Name) {
			return fail("A connection with this name already exists")
		}
	}
	row.Name, row.Engine, row.ReadOnly, row.Color, row.TlsMode = form.Name, form.Engine, form.ReadOnly, form.Color, engine.TLSDisable

	switch form.Engine {
	case engine.SQLite:
		if form.CreateFile {
			if err := s.files.create(form.FilePath); err != nil {
				return row, err
			}
		}
		if _, err := s.files.resolve(form.FilePath); err != nil {
			return row, err
		}
		row.FilePath = form.FilePath
		return row, nil
	case engine.Postgres, engine.MySQL:
	default:
		return fail("Please choose a database type")
	}
	if form.Host == "" || strings.ContainsAny(form.Host, "/ ") {
		return fail("Please enter a host name or IP address")
	}
	if form.Port < 1 || form.Port > 65535 {
		return fail("Please enter a port between 1 and 65535")
	}
	if form.TLSMode != "" {
		row.TlsMode = form.TLSMode
	}
	row.Host, row.Port, row.Username, row.DatabaseName, row.TlsCa = form.Host, int64(form.Port), form.Username, form.Database, form.TLSCA
	if _, err := (engine.Target{Host: row.Host, TLSMode: row.TlsMode, TLSCA: row.TlsCa}).TLSConfig(); err != nil {
		return row, err
	}

	switch {
	case form.Password == nil:
		// Otherwise a stored password could be sent to another server, or without encryption.
		if stored.PasswordEncrypted != "" && (stored.Engine != row.Engine || stored.Host != row.Host || stored.Port != row.Port ||
			stored.Username != row.Username || stored.TlsMode != row.TlsMode) {
			return fail("Please enter the password again, because the server, user or encryption has changed")
		}
		row.PasswordEncrypted = stored.PasswordEncrypted
	case *form.Password != "":
		if row.PasswordEncrypted, err = s.crypto.Encrypt(*form.Password); err != nil {
			return row, err
		}
	}
	return row, nil
}

func (s *Service) target(row store.DbConnection) (engine.Target, error) {
	password, err := s.password(row)
	if err != nil {
		return engine.Target{}, err
	}
	return s.checked(engine.Target{
		Engine: row.Engine, Host: row.Host, Port: int(row.Port), Username: row.Username, Password: password, Database: row.DatabaseName,
		FilePath: row.FilePath, TLSMode: row.TlsMode, TLSCA: row.TlsCa, ReadOnly: row.ReadOnly,
	})
}

// checked replaces a file path by its real location, after making sure that it may be opened.
func (s *Service) checked(t engine.Target) (engine.Target, error) {
	if t.Engine != engine.SQLite {
		return t, nil
	}
	path, err := s.files.resolve(t.FilePath)
	t.FilePath = path
	return t, err
}

// open returns the engine for a connection. For PostgreSQL, database selects one other than the
// configured one. Every access to a database passes through here.
func (s *Service) open(ctx context.Context, key, database string) (engine.Engine, engine.Target, error) {
	target, err := s.find(ctx, key)
	if err != nil {
		return nil, target, err
	}
	if target.Engine == engine.Postgres && database != "" {
		target.Database = database
	}
	opened, err := s.pool.Get(key, target)
	return opened, target, err
}

func (s *Service) find(ctx context.Context, key string) (engine.Target, error) {
	if preset, ok := strings.CutPrefix(key, envPrefix); ok {
		for _, p := range s.presets {
			if p.Key == preset {
				return s.checked(p.Target)
			}
		}
		return engine.Target{}, engine.ErrNotFound
	}
	row, err := s.queries.GetConnection(ctx, key)
	if err != nil {
		return engine.Target{}, notFound(err)
	}
	return s.target(row)
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return engine.ErrNotFound
	}
	return err
}
