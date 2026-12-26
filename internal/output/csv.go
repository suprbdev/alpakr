package output

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"math/big"
	"sort"
	"strconv"

	"github.com/suprbdev/alpakr/internal/record"
)

// CSVWriter writes object records as CSV rows. The header row is taken from
// the first record's fields, in config order (sorted for objects built by
// jq). Nested values are written as compact JSON.
type CSVWriter struct {
	w      *csv.Writer
	header []string
	index  map[string]struct{}
	nullAs *string
	out    io.Writer
	rowBuf *bytes.Buffer
}

// NewCSVWriter returns a CSVWriter using delimiter (',' when zero).
func NewCSVWriter(out io.Writer, delimiter rune) *CSVWriter {
	return newCSVWriter(out, delimiter, nil)
}

func newCSVWriter(out io.Writer, delimiter rune, nullAs *string) *CSVWriter {
	c := &CSVWriter{nullAs: nullAs}
	if nullAs != nil {
		c.out = out
		c.rowBuf = new(bytes.Buffer)
		out = c.rowBuf
	}
	c.w = csv.NewWriter(out)
	if delimiter != 0 {
		c.w.Comma = delimiter
	}
	return c
}

// Write writes an array result one row per element, or a single object as
// one row. A nil result writes nothing.
func (c *CSVWriter) Write(v interface{}) error {
	return c.WriteOne(v)
}

// WriteOne writes a record as a row, or each element of an array result as
// a row.
func (c *CSVWriter) WriteOne(v interface{}) error {
	switch x := v.(type) {
	case nil:
		return nil
	case []interface{}:
		for _, e := range x {
			if err := c.row(e); err != nil {
				return err
			}
		}
	default:
		if err := c.row(v); err != nil {
			return err
		}
	}
	c.w.Flush()
	return c.w.Error()
}

func (c *CSVWriter) row(v interface{}) error {
	if v == nil {
		return nil
	}
	keys, get, err := csvFields(v)
	if err != nil {
		return err
	}
	if c.header == nil {
		c.header = keys
		c.index = make(map[string]struct{}, len(keys))
		for _, k := range keys {
			c.index[k] = struct{}{}
		}
		if err := c.w.Write(keys); err != nil {
			return err
		}
	}
	if o, ok := v.(*record.Object); ok && sameKeys(o.Keys, c.header) {
		return c.writeCells(func(i int) interface{} { return o.Values[i] })
	}
	for _, k := range keys {
		if _, ok := c.index[k]; !ok {
			return fmt.Errorf("encoding CSV: record field %q is not in the header (columns come from the first record)", k)
		}
	}
	return c.writeCells(func(i int) interface{} { return get(c.header[i]) })
}

func (c *CSVWriter) writeCells(value func(int) interface{}) error {
	if c.nullAs != nil {
		return c.writeMarked(value, *c.nullAs)
	}
	cells := make([]string, len(c.header))
	for i := range cells {
		cell, err := csvCell(value(i))
		if err != nil {
			return err
		}
		cells[i] = cell
	}
	return c.w.Write(cells)
}

// encoding/csv cannot force quotes around empty strings or literal markers.
// Write those fields explicitly, leaving all other escaping to encoding/csv.
func (c *CSVWriter) writeMarked(value func(int) interface{}, marker string) error {
	c.w.Flush() // include the header, if any, before writing directly to rowBuf
	for i := range c.header {
		if i > 0 {
			c.rowBuf.WriteRune(c.w.Comma)
		}
		v := value(i)
		cell, err := csvCell(v)
		if err != nil {
			return err
		}
		switch {
		case v == nil:
			c.rowBuf.WriteString(marker)
		case cell == "" || cell == marker:
			c.rowBuf.WriteByte('"')
			c.rowBuf.WriteString(cell)
			c.rowBuf.WriteByte('"')
		default:
			if err := c.w.Write([]string{cell}); err != nil {
				return err
			}
			c.w.Flush()
			c.rowBuf.Truncate(c.rowBuf.Len() - 1) // remove the single-field record's newline
		}
	}
	c.rowBuf.WriteByte('\n')
	_, err := c.rowBuf.WriteTo(c.out)
	return err
}

// sameKeys reports whether a and b are the same shared key slice, as for
// objects built from one handler's field list.
func sameKeys(a, b []string) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func csvFields(v interface{}) ([]string, func(string) interface{}, error) {
	switch x := v.(type) {
	case *record.Object:
		return x.Keys, func(k string) interface{} { val, _ := x.Get(k); return val }, nil
	case map[string]interface{}:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return keys, func(k string) interface{} { return x[k] }, nil
	}
	return nil, nil, fmt.Errorf("encoding CSV: records must be objects, got %T", v)
}

func csvCell(v interface{}) (string, error) {
	switch x := v.(type) {
	case nil:
		return "", nil
	case string:
		return x, nil
	case bool:
		return strconv.FormatBool(x), nil
	case int:
		return strconv.Itoa(x), nil
	case *big.Int:
		return x.String(), nil
	}
	data, err := encodeJSON(nil, v)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
