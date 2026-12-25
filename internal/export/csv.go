// Package export writes rows and structures as files.
package export

import (
	"encoding/hex"
	"io"
	"regexp"
	"strings"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

// CSV describes the flavour of a CSV file.
type CSV struct {
	Delimiter string `json:"delimiter"` // a comma, a semicolon or a tab
	BOM       bool   `json:"bom"`       // Excel needs it to recognise UTF-8
	// Protect puts an apostrophe before text that a spreadsheet would run as a formula.
	Protect bool `json:"protect"`
}

// Check fills in the default delimiter.
func (c *CSV) Check() error {
	if c.Delimiter == "" {
		c.Delimiter = ","
	}
	if !strings.Contains(",;\t", c.Delimiter) || len(c.Delimiter) != 1 {
		return engine.Invalid("Unknown delimiter %q", c.Delimiter)
	}
	return nil
}

type csvWriter struct {
	w io.Writer
	CSV
	line strings.Builder
}

func (c *csvWriter) header(names []string) error {
	if c.BOM {
		c.line.WriteString("\ufeff")
	}
	values := make([]engine.Value, len(names))
	for i, name := range names {
		values[i].Data = name
	}
	return c.row(values)
}

var number = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`)

// row writes NULL as nothing and an empty text as "", like PostgreSQL does.
func (c *csvWriter) row(values []engine.Value) error {
	for i, v := range values {
		if i > 0 {
			c.line.WriteString(c.Delimiter)
		}
		text := v.Data
		switch {
		case v.Null:
			if len(values) == 1 { // most programs skip an empty line
				c.line.WriteString("NULL")
			}
			continue
		case v.Binary:
			text = `\x` + hex.EncodeToString([]byte(text))
		case c.Protect && text != "" && strings.ContainsRune("=+-@\t\r\n＝＋－＠", []rune(text)[0]) && !number.MatchString(text):
			text = "'" + text
		}
		if text == "" || text == "NULL" || strings.ContainsAny(text, c.Delimiter+"\"\r\n") || strings.TrimSpace(text) != text {
			text = `"` + strings.ReplaceAll(text, `"`, `""`) + `"`
		}
		c.line.WriteString(text)
	}
	c.line.WriteString("\r\n")
	_, err := io.WriteString(c.w, c.line.String())
	c.line.Reset()
	return err
}
