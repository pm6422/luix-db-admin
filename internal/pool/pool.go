// Package pool keeps databases open between requests.
package pool

import (
	"sync"

	"github.com/pm6422/luix-db-admin/internal/engine"
	"github.com/pm6422/luix-db-admin/internal/engine/mysql"
	"github.com/pm6422/luix-db-admin/internal/engine/postgres"
	"github.com/pm6422/luix-db-admin/internal/engine/sqlite"
)

// Open prepares a database without keeping it. The caller closes it.
func Open(t engine.Target) (engine.Engine, error) {
	switch t.Engine {
	case engine.Postgres:
		return postgres.Open(t)
	case engine.MySQL:
		return mysql.Open(t)
	case engine.SQLite:
		return sqlite.Open(t)
	}
	return nil, engine.Invalid("Unknown database type %q", t.Engine)
}

type entry struct {
	target engine.Target
	engine engine.Engine
}

// Pool holds one engine per connection and database. Unused network connections close by
// themselves; an engine without them costs next to nothing.
type Pool struct {
	mu      sync.Mutex
	entries map[string]map[string]entry // connection key, database
}

// New returns an empty pool.
func New() *Pool { return &Pool{entries: map[string]map[string]entry{}} }

// Get returns the engine for a connection, opening it when needed. An engine whose settings have
// changed is replaced.
func (p *Pool) Get(key string, t engine.Target) (engine.Engine, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if found, ok := p.entries[key][t.Database]; ok {
		if found.target == t {
			return found.engine, nil
		}
		p.close(key)
	}
	opened, err := Open(t)
	if err != nil {
		return nil, err
	}
	if p.entries[key] == nil {
		p.entries[key] = map[string]entry{}
	}
	p.entries[key][t.Database] = entry{target: t, engine: opened}
	return opened, nil
}

// Connected tells whether a connection is open to any of its databases.
func (p *Pool) Connected(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.entries[key] {
		if e.engine.Connected() {
			return true
		}
	}
	return false
}

// Release closes the databases of a connection that match, because PostgreSQL does not delete a
// database while a connection to it is open.
func (p *Pool) Release(key string, match func(database string) bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for database, e := range p.entries[key] {
		if match(database) {
			go e.engine.Close() // may wait for running queries
			delete(p.entries[key], database)
		}
	}
}

// Close closes everything that belongs to a connection. Running queries fail or finish.
func (p *Pool) Close(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.close(key)
}

func (p *Pool) close(key string) {
	for _, e := range p.entries[key] {
		go e.engine.Close() // may wait for running queries
	}
	delete(p.entries, key)
}

// CloseAll closes the pool at shutdown.
func (p *Pool) CloseAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key := range p.entries {
		p.close(key)
	}
}
