package scene

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"unicode/utf8"
)

// FormatSculptNumber is how kiln writes a number into a sculpt file: the shortest decimal that reads back as v, without an exponent or a negative zero.
func FormatSculptNumber(v float64) string {
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// SpliceSculptNumbers rewrites, in data, the number of each param to the value at the same index of values, and leaves every other byte as it is, so comments, key order, flow or block style and a JSON layout survive. A value equal to the number already written keeps its text. The result is parsed again with ParseSculpt and must read back every value exactly; otherwise it is an error and nothing is returned.
func SpliceSculptNumbers(file string, data []byte, params []SculptParam, values []float64) ([]byte, error) {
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
		off, err := byteOffset(data, p.Line, p.Column)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", p.Path, err)
		}
		end := off + len(p.Value)
		if end > len(data) || !bytes.Equal(data[off:end], []byte(p.Value)) {
			return nil, fmt.Errorf("%s: the file does not hold %q at line %d, column %d", p.Path, p.Value, p.Line, p.Column)
		}
		edits = append(edits, edit{off: off, end: end, text: FormatSculptNumber(values[k])})
	}
	// From the end of the file backwards, so each splice leaves the offsets before it valid.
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
	doc, ds := ParseSculpt(file, out)
	if doc == nil || len(ds) > 0 {
		return nil, fmt.Errorf("the rewritten sculpt does not parse: %v", ds)
	}
	for k := range params {
		if got := params[k].Get(doc); got != values[k] {
			return nil, fmt.Errorf("%s reads back as %v after rewriting, not %v", params[k].Path, got, values[k])
		}
	}
	return out, nil
}

// byteOffset is the byte offset of 1-based line and column in data, the column counting characters as yaml.v3 counts them.
func byteOffset(data []byte, line, col int) (int, error) {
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
