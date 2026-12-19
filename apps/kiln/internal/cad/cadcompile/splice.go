package cadcompile

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// FormatCADNumber formats v as the shortest decimal string without an exponent or negative zero.
func FormatCADNumber(v float64) string {
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// SpliceCADNumbers rewrites, in data, each parameter's numeric literal to the corresponding
// value in values, leaving every other byte untouched so comments, key order, formatting,
// and expressions referencing params.* survive intact. The result is re-parsed with Parse
// and verified to read back every fitted value accurately.
func SpliceCADNumbers(file string, data []byte, params []CADParam, values []float64) ([]byte, error) {
	if len(params) != len(values) {
		return nil, fmt.Errorf("%d params but %d values", len(params), len(values))
	}
	type edit struct {
		off, end int
		text     string
	}
	var edits []edit
	for k, p := range params {
		old, err := strconv.ParseFloat(p.Value, 64)
		if err == nil && old == values[k] {
			continue
		}
		off, err := cadByteOffset(data, p.Line, p.Column)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", p.Path, err)
		}
		end := off + len(p.Value)
		if end > len(data) || !bytes.Equal(data[off:end], []byte(p.Value)) {
			return nil, fmt.Errorf("%s: the file does not hold %q at line %d, column %d", p.Path, p.Value, p.Line, p.Column)
		}
		edits = append(edits, edit{off: off, end: end, text: FormatCADNumber(values[k])})
	}
	// Apply from end of file backwards so earlier byte offsets remain valid.
	slices.SortFunc(edits, func(a, b edit) int { return b.off - a.off })
	for k := 1; k < len(edits); k++ {
		if edits[k].off == edits[k-1].off {
			return nil, fmt.Errorf("two params rewrite the number at byte %d", edits[k].off)
		}
	}
	out := slices.Clone(data)
	for _, e := range edits {
		out = slices.Concat(out[:e.off], []byte(e.text), out[e.end:])
	}
	doc, ds := cadcore.Parse(file, out)
	if doc == nil || len(ds) > 0 {
		return nil, fmt.Errorf("the rewritten CAD file does not parse: %v", ds)
	}
	for k := range params {
		if got := params[k].Get(doc); got != values[k] {
			return nil, fmt.Errorf("%s reads back as %v after rewriting, not %v", params[k].Path, got, values[k])
		}
	}
	return out, nil
}

func cadByteOffset(data []byte, line, col int) (int, error) {
	off := 0
	for l := 1; l < line; l++ {
		i := bytes.IndexByte(data[off:], '\n')
		if i < 0 {
			return 0, fmt.Errorf("line %d is past the end of the file", line)
		}
		off += i + 1
	}
	for c := 1; c < col; c++ {
		if off >= len(data) || data[off] == '\n' {
			return 0, fmt.Errorf("column %d is past the end of line %d", col, line)
		}
		_, n := utf8.DecodeRune(data[off:])
		off += n
	}
	return off, nil
}
