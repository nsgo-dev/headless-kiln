package gltfvalidate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// kind is the JSON type of a value.
type kind uint8

const (
	kindNull kind = iota
	kindBool
	kindNumber
	kindString
	kindArray
	kindObject
)

// value is one JSON value as the file wrote it: objects keep their key order, so the validator walks them, and reports what it finds, in the file's order.
type value struct {
	kind kind
	b    bool
	num  json.Number
	str  string
	arr  []*value
	keys []string
	vals map[string]*value
}

// float returns a number's value; a literal too large for a float64 is infinite.
func (v *value) float() float64 {
	f, err := strconv.ParseFloat(string(v.num), 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return math.NaN()
	}
	return f
}

// integer returns a number's value when it is an integer that fits an int64.
func (v *value) integer() (int64, bool) {
	if v.kind != kindNumber {
		return 0, false
	}
	if i, err := strconv.ParseInt(string(v.num), 10, 64); err == nil {
		return i, true
	}
	f := v.float()
	if f != math.Trunc(f) || math.Abs(f) > 1<<53 {
		return 0, false
	}
	return int64(f), true
}

// typeName is the name the schema gives a value's type, as TYPE_MISMATCH reports it.
func (v *value) typeName() string {
	switch v.kind {
	case kindNull:
		return "null"
	case kindBool:
		return "boolean"
	case kindNumber:
		return "number"
	case kindString:
		return "string"
	case kindArray:
		return "array"
	}
	return "object"
}

// String renders the value as compact JSON, cut short after 64 bytes, for messages.
func (v *value) String() string {
	var b strings.Builder
	v.write(&b)
	s := b.String()
	if len(s) > 64 {
		cut := 61
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut] + "..."
	}
	return s
}

func (v *value) write(b *strings.Builder) {
	if b.Len() > 64 {
		return
	}
	switch v.kind {
	case kindNull:
		b.WriteString("null")
	case kindBool:
		b.WriteString(strconv.FormatBool(v.b))
	case kindNumber:
		b.WriteString(string(v.num))
	case kindString:
		b.WriteString(strconv.Quote(v.str))
	case kindArray:
		b.WriteByte('[')
		for i, e := range v.arr {
			if i > 0 {
				b.WriteByte(',')
			}
			e.write(b)
		}
		b.WriteByte(']')
	case kindObject:
		b.WriteByte('{')
		for i, k := range v.keys {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(strconv.Quote(k))
			b.WriteByte(':')
			v.vals[k].write(b)
		}
		b.WriteByte('}')
	}
}

// maxJSONDepth bounds nesting, which no glTF needs beyond a few dozen levels, so a hostile file cannot exhaust the stack.
const maxJSONDepth = 512

// parseJSON reads one JSON document with encoding/json's tokenizer, keeping each object's key order; a repeated key keeps its last value, as JSON parsers commonly do.
func parseJSON(data []byte) (*value, error) {
	if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
		return nil, errors.New("JSON must not start with a byte order mark")
	}
	if !utf8.Valid(data) {
		return nil, errors.New("JSON is not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := readValue(dec, 0)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("unexpected data after the top-level value")
		}
		return nil, err
	}
	return v, nil
}

func readValue(dec *json.Decoder, depth int) (*value, error) {
	if depth > maxJSONDepth {
		return nil, fmt.Errorf("JSON nests deeper than %d levels", maxJSONDepth)
	}
	tok, err := dec.Token()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	switch t := tok.(type) {
	case nil:
		return &value{kind: kindNull}, nil
	case bool:
		return &value{kind: kindBool, b: t}, nil
	case json.Number:
		return &value{kind: kindNumber, num: t}, nil
	case string:
		return &value{kind: kindString, str: t}, nil
	case json.Delim:
		switch t {
		case '[':
			v := &value{kind: kindArray, arr: []*value{}}
			for dec.More() {
				e, err := readValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				v.arr = append(v.arr, e)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return v, nil
		case '{':
			v := &value{kind: kindObject, vals: map[string]*value{}}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := kt.(string)
				if !ok {
					return nil, fmt.Errorf("object key %v is not a string", kt)
				}
				e, err := readValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				if _, dup := v.vals[key]; !dup {
					v.keys = append(v.keys, key)
				}
				v.vals[key] = e
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return v, nil
		}
	}
	return nil, fmt.Errorf("unexpected token %v", tok)
}

// escapePointer escapes one JSON pointer reference token.
func escapePointer(s string) string {
	if !strings.ContainsAny(s, "~/") {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}
