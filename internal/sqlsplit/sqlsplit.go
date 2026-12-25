// Package sqlsplit divides a script into statements, because databases are sent one at a time.
package sqlsplit

import (
	"regexp"
	"slices"
	"strings"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

type token struct {
	text       string // keywords and names in upper case; empty for quoted text
	start, end int
	depth      int // open parentheses
}

// Split returns the statements of a script. Nothing is checked: the database reports what is wrong.
func Split(dialect, script string) []engine.Statement {
	s := &splitter{dialect: dialect, script: script, delimiter: ";", line: 1}
	for s.pos < len(script) {
		s.next()
	}
	s.finish()
	return s.out
}

type splitter struct {
	dialect   string
	script    string
	delimiter string // MySQL scripts can change it
	pos       int
	depth     int
	tokens    []token // of the current statement
	out       []engine.Statement
	line      int // at lineAt
	lineAt    int
}

func (s *splitter) add(text string, length int) {
	s.tokens = append(s.tokens, token{text: text, start: s.pos, end: s.pos + length, depth: s.depth})
	s.pos += length
}

// next reads one token.
func (s *splitter) next() {
	rest := s.script[s.pos:]
	mysql, postgres := s.dialect == engine.MySQL, s.dialect == engine.Postgres
	c := rest[0]
	switch {
	case strings.HasPrefix(rest, s.delimiter) && !s.inside():
		s.finish()
		s.pos += len(s.delimiter)
	case c <= ' ':
		s.pos++
	case strings.HasPrefix(rest, "--") && (!mysql || len(rest) == 2 || rest[2] <= ' '), mysql && c == '#':
		s.pos += until(rest, 0, "\n")
	case mysql && strings.HasPrefix(rest, "/*!"): // MySQL runs what is in these comments
		length := 3
		for length < len(rest) && rest[length] >= '0' && rest[length] <= '9' {
			length++
		}
		s.add("/*!", length)
	case mysql && strings.HasPrefix(rest, "*/"):
		s.add("*/", 2)
	case strings.HasPrefix(rest, "/*"):
		s.pos += comment(rest, postgres)
	case c == '\'':
		s.add("", quoted(rest, 0, '\'', mysql))
	case c == '"':
		s.add("", quoted(rest, 0, '"', mysql))
	case c == '`' && !postgres:
		s.add("", quoted(rest, 0, '`', false))
	case c == '[' && s.dialect == engine.SQLite:
		s.add("", until(rest, 1, "]"))
	case postgres && (c == 'e' || c == 'E') && len(rest) > 1 && rest[1] == '\'':
		s.add("", quoted(rest, 1, '\'', true))
	case postgres && c == '$' && dollar.MatchString(rest):
		tag := dollar.FindString(rest)
		s.add("", until(rest, len(tag), tag))
	case isWord(c):
		length := 1
		for length < len(rest) && (isWord(rest[length]) || rest[length] == '$') &&
			!(mysql && strings.HasPrefix(rest[length:], s.delimiter)) { // END$$
			length++
		}
		word := strings.ToUpper(rest[:length])
		if mysql && word == "DELIMITER" && len(s.tokens) == 0 {
			line := rest[:until(rest, 0, "\n")]
			if fields := strings.Fields(line); len(fields) > 1 {
				s.delimiter = fields[1]
			}
			s.pos += len(line)
			return
		}
		s.add(word, length)
	default:
		if c == ')' && s.depth > 0 {
			s.depth--
		}
		s.add(string(c), 1)
		if c == '(' {
			s.depth++
		}
	}
}

var dollar = regexp.MustCompile(`^\$([\pL_][\pL\pN_]*)?\$`)

// inside reports whether a semicolon belongs to the body of a function or trigger.
func (s *splitter) inside() bool {
	first := s.words(4)
	switch s.dialect {
	case engine.Postgres:
		if s.depth > 0 {
			return true
		}
		if len(first) == 0 || first[0] != "CREATE" || !slices.Contains(first, "FUNCTION") && !slices.Contains(first, "PROCEDURE") {
			return false
		}
		open := 0 // CREATE FUNCTION ... BEGIN ATOMIC ...; END
		for _, t := range s.tokens {
			switch {
			case t.text == "BEGIN", t.text == "CASE" && open > 0:
				open++
			case t.text == "END" && open > 0:
				open--
			}
		}
		return open > 0
	case engine.SQLite:
		if len(first) == 0 || first[0] != "CREATE" || !slices.Contains(first[:min(3, len(first))], "TRIGGER") {
			return false
		}
		if n := len(s.tokens); n > 1 && s.tokens[n-1].text == "END" && s.tokens[n-2].text == ";" {
			return false
		}
		return true
	}
	return false
}

func (s *splitter) words(n int) []string {
	var out []string
	for _, t := range s.tokens {
		if t.text != "" && isWord(t.text[0]) {
			if out = append(out, t.text); len(out) == n {
				break
			}
		}
	}
	return out
}

// finish ends the current statement. Comments around it are left out.
func (s *splitter) finish() {
	tokens := s.tokens
	s.tokens, s.depth = nil, 0
	if len(tokens) == 0 {
		return
	}
	start := tokens[0].start
	s.line += strings.Count(s.script[s.lineAt:start], "\n")
	s.lineAt = start
	statement := engine.Statement{SQL: s.script[start:tokens[len(tokens)-1].end], Line: s.line}
	describe(&statement, tokens)
	s.out = append(s.out, statement)
}

// describe finds what a statement does. It is a guess that protects from mistakes, not from intent.
func describe(s *engine.Statement, tokens []token) {
	previous := ""
	for i, t := range tokens {
		if t.text == "" || !isWord(t.text[0]) {
			previous = t.text
			continue
		}
		if s.Verb == "" {
			s.Verb = t.text
		}
		first := s.Verb == t.text && previous == "" || previous == "/*!"
		script := s.Verb == "WITH" || s.Verb == "EXPLAIN"
		switch t.text {
		case "DROP":
			if first || s.Verb == "ALTER" {
				s.Danger = "DROP"
			}
		case "TRUNCATE":
			if first || s.Verb == "ALTER" {
				s.Danger = "TRUNCATE"
			}
		case "INSERT", "INTO":
			s.Writes = s.Writes || first || script
		case "UPDATE", "DELETE":
			// Not SELECT ... FOR UPDATE, ON CONFLICT DO UPDATE or ON DELETE CASCADE.
			if !first && (!script || slices.Contains([]string{"FOR", "KEY", "DO", "ON"}, previous)) {
				break
			}
			s.Writes = true
			if !hasWhere(tokens[i+1:], t.depth) {
				s.Danger = t.text + " without WHERE"
			}
		}
		previous = t.text
	}
}

func hasWhere(tokens []token, depth int) bool {
	for _, t := range tokens {
		if t.depth < depth {
			return false
		}
		if t.depth == depth && t.text == "WHERE" {
			return true
		}
	}
	return false
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// until returns the position after the next end, searching from a position.
func until(s string, from int, end string) int {
	if i := strings.Index(s[from:], end); i >= 0 {
		return from + i + len(end)
	}
	return len(s)
}

// quoted returns the length of a text whose opening quote is at from. A doubled quote does not end it.
func quoted(s string, from int, quote byte, backslash bool) int {
	for i := from + 1; i < len(s); i++ {
		switch {
		case backslash && s[i] == '\\':
			i++
		case s[i] == quote && i+1 < len(s) && s[i+1] == quote:
			i++
		case s[i] == quote:
			return i + 1
		}
	}
	return len(s)
}

func comment(s string, nested bool) int {
	open := 1
	for i := 2; i < len(s)-1; i++ {
		switch {
		case nested && s[i] == '/' && s[i+1] == '*':
			open++
			i++
		case s[i] == '*' && s[i+1] == '/':
			if open--; open == 0 {
				return i + 2
			}
			i++
		}
	}
	return len(s)
}
