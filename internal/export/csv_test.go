package export

import (
	"strings"
	"testing"

	"github.com/pm6422/luix-db-admin/internal/engine"
)

func TestCSV(t *testing.T) {
	text := func(s string) engine.Value { return engine.Value{Data: s} }
	for _, c := range []struct {
		options CSV
		values  []engine.Value
		want    string
	}{
		{CSV{Delimiter: ","}, []engine.Value{{Null: true}, text(""), text(`a"b`), text("a,b"), text("a;b"), text("x\ny"), text(" x"), {Binary: true, Data: "\x00\xff"}}, `,"","a""b","a,b",a;b,` + "\"x\ny\"" + `," x",\x00ff`},
		{CSV{Delimiter: ";"}, []engine.Value{text("a,b"), text("a;b"), text("=1")}, `a,b;"a;b";=1`},
		{CSV{Delimiter: ",", Protect: true}, []engine.Value{text("=1+1"), text("-5.20"), text("+1e3"), text("-a"), text("@x"), text("\t=1"), {Null: true}}, "'=1+1,-5.20,+1e3,'-a,'@x,'\t=1,"},
		{CSV{Delimiter: ","}, []engine.Value{{Null: true}}, "NULL"},
		{CSV{Delimiter: ","}, []engine.Value{text("NULL")}, `"NULL"`},
	} {
		var b strings.Builder
		w := &csvWriter{w: &b, CSV: c.options}
		if err := w.row(c.values); err != nil || b.String() != c.want+"\r\n" {
			t.Errorf("got %q, want %q", b.String(), c.want)
		}
	}
	var b strings.Builder
	if err := (&csvWriter{w: &b, CSV: CSV{Delimiter: ",", BOM: true, Protect: true}}).header([]string{"=a", "b"}); err != nil || b.String() != "\ufeff'=a,b\r\n" {
		t.Errorf("%q", b.String())
	}
	if (&CSV{Delimiter: "x"}).Check() == nil {
		t.Error("a wrong delimiter was accepted")
	}
}

func TestComment(t *testing.T) {
	if got := comment("a\nDROP TABLE x; \r--"); strings.Count(got, "\n") != 1 || strings.Contains(got, "\r") {
		t.Errorf("%q", got)
	}
}
