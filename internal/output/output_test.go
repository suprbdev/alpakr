package output

import (
	"bytes"
	"fmt"
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/suprbdev/alpakr/internal/record"
	"gopkg.in/yaml.v3"
)

func TestJSONWriter_NoHTMLEscape(t *testing.T) {
	var buf bytes.Buffer
	w := &JSONWriter{Out: &buf}
	if err := w.Write(map[string]interface{}{"u": "a?b=1&c=<d>"}); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), `{"u":"a?b=1&c=<d>"}`+"\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestJSONWriter_Indent(t *testing.T) {
	var buf bytes.Buffer
	w := &JSONWriter{Indent: 2, Out: &buf}
	if err := w.Write(map[string]interface{}{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), "{\n  \"a\": 1\n}\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestJSONWriter_IndentZeroIsCompact(t *testing.T) {
	var buf bytes.Buffer
	w := &JSONWriter{Indent: 0, Out: &buf}
	if err := w.Write([]interface{}{map[string]interface{}{"a": 1}, 2}); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), `[{"a":1},2]`+"\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestJSONWriter_WriteOne(t *testing.T) {
	var buf bytes.Buffer
	w := &JSONWriter{Indent: 4, Out: &buf}
	for _, v := range []interface{}{map[string]interface{}{"a": "<"}, map[string]interface{}{"a": 2}} {
		if err := w.WriteOne(v); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := buf.String(), "{\"a\":\"<\"}\n{\"a\":2}\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestYAMLWriter_WriteOne(t *testing.T) {
	var buf bytes.Buffer
	w := &YAMLWriter{Out: &buf}
	for _, v := range []interface{}{map[string]interface{}{"a": 1}, map[string]interface{}{"a": 2}} {
		if err := w.WriteOne(v); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := buf.String(), "---\na: 1\n---\na: 2\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNew(t *testing.T) {
	for format, want := range map[string]string{"json": "*output.JSONWriter", "yaml": "*output.YAMLWriter", "yml": "*output.YAMLWriter"} {
		w, err := New(format, 2, &bytes.Buffer{})
		if err != nil {
			t.Fatalf("New(%q): %v", format, err)
		}
		if got := fmt.Sprintf("%T", w); got != want {
			t.Errorf("New(%q) = %s, want %s", format, got, want)
		}
	}
}

func TestNew_UnknownFormat(t *testing.T) {
	if _, err := New("toml", 2, &bytes.Buffer{}); err == nil {
		t.Fatal("expected error for unknown format")
	}
}

func TestWriters_BigInt(t *testing.T) {
	b, _ := new(big.Int).SetString("12345678901234567890", 10)
	v := map[string]interface{}{"id": b, "a": []interface{}{b}}

	var js bytes.Buffer
	if err := (&JSONWriter{Out: &js}).Write(v); err != nil {
		t.Fatal(err)
	}
	if want := `{"a":[12345678901234567890],"id":12345678901234567890}` + "\n"; js.String() != want {
		t.Errorf("json = %q, want %q", js.String(), want)
	}

	var ys bytes.Buffer
	if err := (&YAMLWriter{Out: &ys}).Write(v); err != nil {
		t.Fatal(err)
	}
	if want := "a:\n    - 12345678901234567890\nid: 12345678901234567890\n"; ys.String() != want {
		t.Errorf("yaml = %q, want %q", ys.String(), want)
	}
}

func TestJSONWriter_NonFiniteFloats(t *testing.T) {
	v := map[string]interface{}{"inf": math.Inf(1), "ninf": []interface{}{math.Inf(-1)}, "nan": math.NaN(), "ok": 1.5}
	var buf bytes.Buffer
	w := &JSONWriter{Out: &buf}
	if err := w.Write(v); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteOne(v); err != nil {
		t.Fatal(err)
	}
	line := `{"inf":1.7976931348623157e+308,"nan":null,"ninf":[-1.7976931348623157e+308],"ok":1.5}` + "\n"
	if buf.String() != line+line {
		t.Errorf("got %q, want %q twice", buf.String(), line)
	}
}

func TestYAMLWriter_HugeBigIntRoundTrips(t *testing.T) {
	b, _ := new(big.Int).SetString("123456789012345678901234567890", 10)
	var buf bytes.Buffer
	if err := (&YAMLWriter{Out: &buf}).Write(map[string]interface{}{"id": b}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "id: 123456789012345678901234567890\n" {
		t.Errorf("got %q", buf.String())
	}
	var back map[string]interface{}
	if err := yaml.Unmarshal(buf.Bytes(), &back); err != nil {
		t.Errorf("output does not parse back: %v", err)
	}
}

func TestScalarNode_MatchesYAMLEncode(t *testing.T) {
	values := []interface{}{
		nil, true, false, 0, -42, 1 << 40, 1.5, 3.0, 1e21, 1e-7, math.Inf(1), math.Inf(-1), math.NaN(),
		"", "plain", "n", "Yes", "off", "1:20", "123", "1.5", "true", "null", "~", "-", "- x", "a: b",
		"#c", "x #y", "multi\nline", "trailing\n", " lead", "trail ", "'q'", `"dq"`, "{a}", "[1]",
		"*ref", "&anc", "!tag", "%dir", "@at", "`bt", "0x1F", "0o17", ".inf", "2024-01-01", "é", "\t",
	}
	for _, v := range values {
		want := &yaml.Node{}
		if err := want.Encode(map[string]interface{}{"k": v}); err != nil {
			t.Fatal(err)
		}
		wantOut, err := yaml.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := (&YAMLWriter{Out: &buf}).Write(map[string]interface{}{"k": v}); err != nil {
			t.Fatal(err)
		}
		if buf.String() != string(wantOut) {
			t.Errorf("%#v: got %q, want %q", v, buf.String(), wantOut)
		}
	}
}

func TestNDJSONWriter(t *testing.T) {
	var buf bytes.Buffer
	w, err := New("NDJSON", 4, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Write([]interface{}{map[string]interface{}{"a": "<"}, 2, nil}); err != nil {
		t.Fatal(err)
	}
	if err := w.Write(map[string]interface{}{"b": 1}); err != nil {
		t.Fatal(err)
	}
	if err := w.Write(nil); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteOne(3); err != nil {
		t.Fatal(err)
	}
	if got, want := buf.String(), "{\"a\":\"<\"}\n2\nnull\n{\"b\":1}\n3\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, err := New("jsonl", 0, &buf); err != nil {
		t.Errorf("jsonl alias: %v", err)
	}
}

func TestNDJSONWriter_WriteOneFlattensArrays(t *testing.T) {
	var buf bytes.Buffer
	w, _ := New("ndjson", 0, &buf)
	if err := w.WriteOne([]interface{}{1, 2}); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteOne(map[string]interface{}{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "1\n2\n{\"a\":1}\n" {
		t.Errorf("got %q", got)
	}
}

func TestCSVWriter(t *testing.T) {
	var buf bytes.Buffer
	w, err := New("CSV", 2, &buf)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{"id", "name", "meta", "ok"}
	recs := []interface{}{
		&record.Object{Keys: keys, Values: []interface{}{1, "Ann, A", map[string]interface{}{"b": 1, "a": "<"}, true}},
		nil,
		&record.Object{Keys: keys, Values: []interface{}{big.NewInt(2), "say \"hi\"", []interface{}{1.5}, nil}},
	}
	if err := w.Write(recs); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteOne(map[string]interface{}{"name": "Cy", "id": 3}); err != nil {
		t.Fatal(err)
	}
	want := "id,name,meta,ok\n1,\"Ann, A\",\"{\"\"a\"\":\"\"<\"\",\"\"b\"\":1}\",true\n2,\"say \"\"hi\"\"\",[1.5],\n3,Cy,,\n"
	if got := buf.String(); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCSVWriter_NullAs(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts []Option
		want string
	}{
		{"default", nil, "a,b,c\n,,0\n,,\"a,b\"\n"},
		{"empty marker", []Option{NullAs("")}, "a,b,c\n,\"\",0\n,,\"a,b\"\n"},
		{"collision", []Option{NullAs("0"), Delimiter(';')}, "a;b;c\n0;\"\";\"0\"\n0;0;a,b\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			w, err := New("csv", 0, &buf, tc.opts...)
			if err != nil {
				t.Fatal(err)
			}
			if err := w.Write([]interface{}{
				&record.Object{Keys: []string{"a", "b", "c"}, Values: []interface{}{nil, "", 0}},
				map[string]interface{}{"c": "a,b"},
			}); err != nil {
				t.Fatal(err)
			}
			if got := buf.String(); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCSVWriter_NullAsPreservesQuoting(t *testing.T) {
	var buf bytes.Buffer
	w, err := New("csv", 0, &buf, NullAs("NULL"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []interface{}{nil, "NULL", " leading", "say \"hi\"\nnext"} {
		if err := w.WriteOne(map[string]interface{}{"value": v}); err != nil {
			t.Fatal(err)
		}
	}
	want := "value\nNULL\n\"NULL\"\n\" leading\"\n\"say \"\"hi\"\"\nnext\"\n"
	if got := buf.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCSVWriter_Errors(t *testing.T) {
	w := NewCSVWriter(&bytes.Buffer{}, ';')
	if err := w.WriteOne(map[string]interface{}{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteOne(map[string]interface{}{"a": 1, "z": 2}); err == nil || !strings.Contains(err.Error(), `"z" is not in the header`) {
		t.Errorf("extra field: err = %v", err)
	}
	if err := w.WriteOne(42); err == nil {
		t.Error("non-object record should error")
	}
}

func TestCSVWriter_Delimiter(t *testing.T) {
	var buf bytes.Buffer
	w, _ := New("csv", 0, &buf, Delimiter('\t'))
	if err := w.WriteOne(&record.Object{Keys: []string{"a", "b"}, Values: []interface{}{"x", 1}}); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "a\tb\nx\t1\n" {
		t.Errorf("got %q", buf.String())
	}
}
