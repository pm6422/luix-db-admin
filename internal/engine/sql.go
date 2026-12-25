package engine

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"time"
)

const (
	// ConnectTimeout limits opening one connection.
	ConnectTimeout = 10 * time.Second

	maxConnections = 4
	maxIdle        = 5 * time.Minute
)

// LimitPool keeps the application from occupying the connections of a database.
func LimitPool(db *sql.DB) {
	db.SetMaxOpenConns(maxConnections)
	db.SetMaxIdleConns(maxConnections)
	db.SetConnMaxIdleTime(maxIdle)
}

// Querier runs queries.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Each calls scan for every row.
func Each(ctx context.Context, db Querier, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// QueryFunc runs a query and calls scan for every row.
type QueryFunc func(ctx context.Context, query string, args []any, scan func(*sql.Rows) error) error

// Strings reads the first column of every row.
func (q QueryFunc) Strings(ctx context.Context, query string, args ...any) ([]string, error) {
	out := []string{}
	err := q(ctx, query, args, func(rows *sql.Rows) error {
		var s string
		if err := rows.Scan(&s); err != nil {
			return err
		}
		out = append(out, s)
		return nil
	})
	return out, err
}

// Names reads pairs of a table and a column.
func (q QueryFunc) Names(ctx context.Context, query string, args ...any) (map[string][]string, error) {
	out := map[string][]string{}
	err := q(ctx, query, args, func(rows *sql.Rows) error {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			return err
		}
		out[table] = append(out[table], column)
		return nil
	})
	return out, err
}

// TLSConfig returns nil when the connection is not encrypted.
func (t Target) TLSConfig() (*tls.Config, error) {
	config := &tls.Config{ServerName: t.Host, MinVersion: tls.VersionTLS12}
	switch t.TLSMode {
	case "", TLSDisable:
		return nil, nil
	case TLSRequire:
		config.InsecureSkipVerify = true // what the mode stands for
	case TLSVerifyFull:
		if t.TLSCA != "" {
			config.RootCAs = x509.NewCertPool()
			if !config.RootCAs.AppendCertsFromPEM([]byte(t.TLSCA)) {
				return nil, Invalid("The CA certificate is not valid PEM")
			}
		}
	default:
		return nil, Invalid("Unknown TLS mode %q", t.TLSMode)
	}
	return config, nil
}
