package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

const (
	boolOID     = 16
	byteaOID    = 17
	stopTimeout = 5 * time.Second
)

// session speaks the protocol itself. That way values stay the text that PostgreSQL wrote, and
// reading can stop after a number of rows without cancelling the statement, which would undo it.
type session struct {
	conn     *pgconn.PgConn
	readOnly bool
	maxRows  int
	result   *engine.Result // receives notices
	types    map[string]string
}

func (d *database) OpenSession(ctx context.Context, options engine.SessionOptions) (engine.Session, error) {
	config, err := configure(d.target)
	if err != nil {
		return nil, err
	}
	config.RuntimeParams["standard_conforming_strings"] = "on" // as sqlsplit expects
	s := &session{readOnly: d.target.ReadOnly, maxRows: options.MaxRows, result: &engine.Result{}, types: map[string]string{}}
	config.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) { s.result.AddNotice(n.Severity + ": " + n.Message) }
	if s.conn, err = pgconn.ConnectConfig(ctx, &config.Config); err != nil {
		return nil, err
	}
	if options.Schema != "" && options.Schema != "public" && !options.Edit {
		if _, err := s.send(ctx, "SET search_path TO "+(dialect{}).Quote(options.Schema)+", public", nil, nil); err != nil {
			_ = s.Close()
			return nil, err
		}
	}
	return s, nil
}

func (s *session) Run(ctx context.Context, statement engine.Statement) (*engine.Result, error) {
	s.result = &engine.Result{Sets: []engine.ResultSet{}, Notices: []string{}}
	result := s.result
	if s.readOnly {
		if err := s.protect(ctx); err != nil {
			return nil, err
		}
	}
	var set *engine.ResultSet
	var oids []pgproto3.FieldDescription
	tag, err := s.send(ctx, statement.SQL, nil, func(message pgproto3.BackendMessage) {
		switch m := message.(type) {
		case *pgproto3.RowDescription:
			columns := make([]engine.ResultColumn, len(m.Fields))
			for i, f := range m.Fields {
				columns[i].Name = string(f.Name)
			}
			oids = append(oids, m.Fields...) // reused by the next message, except for the numbers
			set = engine.NewResultSet(columns, s.maxRows)
		case *pgproto3.DataRow:
			if set == nil || set.Full() {
				return
			}
			cells := make([]engine.Cell, len(m.Values))
			for i, value := range m.Values {
				cells[i] = cell(value, oids[i].DataTypeOID)
			}
			set.Add(cells)
		}
	})
	if s.readOnly {
		if _, rollbackErr := s.send(ctx, "ROLLBACK", nil, nil); err == nil {
			err = rollbackErr
		}
	}
	if err != nil {
		return nil, err
	}
	if n := pgconn.NewCommandTag(tag); set == nil && strings.ContainsAny(tag, "0123456789") || n.Insert() || n.Update() || n.Delete() {
		affected := n.RowsAffected()
		result.Affected = &affected
	}
	if set != nil {
		for i, f := range oids {
			if set.Columns[i].Type, err = s.typeName(ctx, f); err != nil {
				return nil, err
			}
		}
		result.Sets = append(result.Sets, *set)
	}
	return result, nil
}

// protect starts a transaction in which the next statement cannot write. Its first query fixes the
// mode, so the statement cannot change it.
func (s *session) protect(ctx context.Context) error {
	for _, sql := range []string{"BEGIN READ ONLY", "SELECT 1"} {
		if _, err := s.send(ctx, sql, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) Stream(ctx context.Context, sql string, begin func([]engine.ResultColumn) error, row func([]engine.Value) error) error {
	if err := s.protect(ctx); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var failure error
	fail := func(err error) {
		if failure == nil && err != nil {
			failure = err
			cancel() // the rest is of no use
		}
	}
	var oids []uint32
	var values []engine.Value
	s.maxRows = -1 // no limit
	_, err := s.send(ctx, sql, nil, func(message pgproto3.BackendMessage) {
		if failure != nil {
			return
		}
		switch m := message.(type) {
		case *pgproto3.RowDescription:
			columns := make([]engine.ResultColumn, len(m.Fields))
			for i, f := range m.Fields {
				columns[i].Name = string(f.Name)
				oids = append(oids, f.DataTypeOID)
			}
			values = make([]engine.Value, len(columns))
			fail(begin(columns))
		case *pgproto3.DataRow:
			for i, value := range m.Values {
				values[i] = engine.Value{Null: value == nil, Data: display(value, oids[i])}
				if oids[i] == byteaOID && value != nil {
					if data, err := engine.ParseBinary(string(value)); err == nil {
						values[i] = engine.Value{Binary: true, Data: string(data)}
					}
				}
			}
			fail(row(values))
		}
	})
	switch {
	case failure != nil:
		return failure
	case err != nil:
		return err
	case values == nil:
		return engine.ErrNoRows
	}
	return nil
}

func cell(value []byte, oid uint32) engine.Cell {
	if value == nil {
		return engine.Cell{Null: true}
	}
	if oid == byteaOID {
		if data, err := engine.ParseBinary(string(value)); err == nil {
			return engine.ValueCell(data, true)
		}
	}
	return engine.ValueCell(display(value, oid), false)
}

// display writes booleans like the rows of a table, where they are cast to text.
func display(value []byte, oid uint32) string {
	text := string(value)
	switch {
	case oid == boolOID && text == "t":
		return "true"
	case oid == boolOID && text == "f":
		return "false"
	}
	return text
}

func (s *session) typeName(ctx context.Context, f pgproto3.FieldDescription) (string, error) {
	key := fmt.Sprintf("%d, %d", f.DataTypeOID, f.TypeModifier)
	if name, ok := s.types[key]; ok {
		return name, nil
	}
	if s.InTransaction(ctx) && s.conn.TxStatus() == 'E' {
		return "", nil
	}
	_, err := s.send(ctx, "SELECT pg_catalog.format_type("+key+")", nil, func(message pgproto3.BackendMessage) {
		if row, ok := message.(*pgproto3.DataRow); ok {
			s.types[key] = string(row.Values[0])
		}
	})
	return s.types[key], err
}

// Exec passes the arguments without a type, so PostgreSQL treats them like quoted text.
func (s *session) Exec(ctx context.Context, sql string, args ...any) (int64, error) {
	if s.readOnly {
		return 0, engine.Invalid("This connection is read-only")
	}
	params := make([][]byte, len(args))
	for i, arg := range args {
		params[i] = []byte(fmt.Sprint(arg))
	}
	tag, err := s.send(ctx, sql, params, nil)
	return pgconn.NewCommandTag(tag).RowsAffected(), err
}

func (s *session) InTransaction(context.Context) bool {
	return !s.conn.IsClosed() && s.conn.TxStatus() != 'I'
}

func (s *session) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	return s.conn.Close(ctx) // the server rolls back
}

// send executes one statement and passes the messages of the result to receive.
func (s *session) send(ctx context.Context, sql string, params [][]byte, receive func(pgproto3.BackendMessage)) (tag string, err error) {
	if s.conn.IsClosed() {
		return "", errors.New("the connection was closed")
	}
	f := s.conn.Frontend()
	f.SendParse(&pgproto3.Parse{Query: sql})
	f.SendBind(&pgproto3.Bind{Parameters: params})
	f.SendDescribe(&pgproto3.Describe{ObjectType: 'P'})
	f.SendExecute(&pgproto3.Execute{MaxRows: uint32(s.maxRows + 1)})
	f.SendSync(&pgproto3.Sync{})
	if err := f.Flush(); err != nil {
		return "", err
	}
	var failure error
	for {
		message, err := s.conn.ReceiveMessage(ctx)
		if err != nil {
			s.stop()
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			if failure != nil { // e.g. the server ended the connection
				err = failure
			}
			return "", err
		}
		switch m := message.(type) {
		case *pgproto3.CommandComplete:
			tag = string(m.CommandTag)
		case *pgproto3.ErrorResponse:
			if failure == nil {
				failure = &engine.StatementError{Code: m.Code, Message: m.Message, Detail: m.Detail, Hint: m.Hint}
				if m.Position > 0 {
					failure.(*engine.StatementError).Line = engine.LineAt(sql, int(m.Position))
				}
			}
		case *pgproto3.CopyInResponse:
			failure = engine.Invalid("COPY ... FROM STDIN is not supported")
			f.Send(&pgproto3.CopyFail{Message: "not supported"})
			f.SendSync(&pgproto3.Sync{}) // the first one was ignored
			if err := f.Flush(); err != nil {
				return "", err
			}
		case *pgproto3.CopyOutResponse:
			failure = engine.Invalid("COPY ... TO STDOUT is not supported")
		case *pgproto3.ReadyForQuery:
			return tag, failure
		default:
			if receive != nil {
				receive(message)
			}
		}
	}
}

// stop also ends the statement on the server, which would not notice the closed connection.
func (s *session) stop() {
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	_ = s.conn.CancelRequest(ctx)
	_ = s.conn.Close(ctx)
}
