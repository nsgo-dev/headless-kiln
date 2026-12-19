// Package heatmap draws playtest heatmaps for `kiln heatmap`: it reads event logs of world positions, estimates their density per event type with a Gaussian kernel or binned cells on the pixel grid of a `kiln minimap`, colours each type through the ramps of `kiln texgradientmap`, and ranks the hotspots.
package heatmap

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultType is the type of an event whose row leaves type out or empty.
const DefaultType = "event"

// Event formats.
const (
	FormatCSV   = "csv"
	FormatJSONL = "jsonl"
)

// maxLineBytes bounds one JSON Lines row.
const maxLineBytes = 1 << 20

// Event is one playtest event at a position in Kiln world metres (right-handed, Y up).
type Event struct {
	Pos     [3]float64
	Type    string
	Session string
	// T is the event's time, in any unit that increases along a session; HasT says the row gave one.
	T    float64
	HasT bool
	// Line is the 1-based line of the row in its file.
	Line int
}

// LineError is a malformed row.
type LineError struct {
	Line int
	Msg  string
}

func (e LineError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Msg) }

// Axes maps the x, y and z columns of an event file onto Kiln's axes: Kiln axis k is Sign[k] times source column Src[k], then times Scale.
type Axes struct {
	Src   [3]int
	Sign  [3]float64
	Scale float64
}

// IdentityAxes reads events already in Kiln world metres.
var IdentityAxes = Axes{Src: [3]int{0, 1, 2}, Sign: [3]float64{1, 1, 1}, Scale: 1}

// ParseAxes reads an -axes value: three comma-separated source axes, each x, y or z with an optional sign, giving Kiln's X, Y and Z in turn. x,y,z is the identity and x,z,-y reads a right-handed Z-up export such as Blender's.
func ParseAxes(s string) (Axes, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return Axes{}, fmt.Errorf("want three source axes such as x,z,-y, got %q", s)
	}
	a := Axes{Scale: 1}
	var used [3]bool
	for k, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		sign := 1.0
		switch {
		case strings.HasPrefix(p, "-"):
			sign, p = -1, p[1:]
		case strings.HasPrefix(p, "+"):
			p = p[1:]
		}
		i := strings.Index("xyz", p)
		if len(p) != 1 || i < 0 {
			return Axes{}, fmt.Errorf("%q is not x, y or z with an optional sign", parts[k])
		}
		if used[i] {
			return Axes{}, fmt.Errorf("source axis %s appears twice in %q", p, s)
		}
		used[i] = true
		a.Src[k], a.Sign[k] = i, sign
	}
	return a, nil
}

// String writes a as ParseAxes reads it.
func (a Axes) String() string {
	parts := make([]string, 3)
	for k := range 3 {
		if a.Sign[k] < 0 {
			parts[k] = "-"
		}
		parts[k] += string("xyz"[a.Src[k]])
	}
	return strings.Join(parts, ",")
}

// Apply maps a source position to Kiln world metres.
func (a Axes) Apply(v [3]float64) [3]float64 {
	var out [3]float64
	for k := range 3 {
		out[k] = a.Sign[k] * v[a.Src[k]] * a.Scale
	}
	return out
}

// FormatOf picks an event file's format from its extension: .csv is CSV, .jsonl, .ndjson and .json are JSON Lines; anything else is JSON Lines when its first non-blank byte is '{' and CSV otherwise.
func FormatOf(path string, head []byte) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv":
		return FormatCSV
	case ".jsonl", ".ndjson", ".json":
		return FormatJSONL
	}
	if t := bytes.TrimLeft(head, " \t\r\n\ufeff"); len(t) > 0 && t[0] == '{' {
		return FormatJSONL
	}
	return FormatCSV
}

// ReadEvents reads every event of r in format, mapping positions through axes. Malformed rows come back as LineErrors and are left out; the error is for input that cannot be read at all, such as a CSV file without x, y and z columns.
func ReadEvents(r io.Reader, format string, axes Axes) ([]Event, []LineError, error) {
	switch format {
	case FormatCSV:
		return readCSV(r, axes)
	case FormatJSONL:
		return readJSONL(r, axes)
	}
	return nil, nil, fmt.Errorf("unknown event format %q (want csv or jsonl)", format)
}

func finite(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%q is not a finite number", s)
	}
	return v, nil
}

func readCSV(r io.Reader, axes Axes) ([]Event, []LineError, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	cr.Comment = '#'
	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return nil, nil, errors.New("the CSV file has no header row")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read CSV header: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		h = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))
		if _, dup := col[h]; !dup {
			col[h] = i
		}
	}
	for _, need := range []string{"x", "y", "z"} {
		if _, ok := col[need]; !ok {
			line, _ := cr.FieldPos(0)
			return nil, nil, fmt.Errorf("line %d: the CSV header has no %s column (want x,y,z and optionally type,session,t)", line, need)
		}
	}
	var (
		events []Event
		bad    []LineError
	)
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var pe *csv.ParseError
			if errors.As(err, &pe) {
				// encoding/csv cannot resume after a syntax error, so the rest of the file is unread.
				bad = append(bad, LineError{Line: pe.Line, Msg: pe.Err.Error() + "; the rows after it were not read"})
				break
			}
			return nil, nil, err
		}
		line, _ := cr.FieldPos(0)
		field := func(name string) (string, bool) {
			i, ok := col[name]
			if !ok || i >= len(rec) {
				return "", false
			}
			return rec[i], true
		}
		var (
			p   [3]float64
			msg string
		)
		for k, name := range []string{"x", "y", "z"} {
			s, ok := field(name)
			if !ok || strings.TrimSpace(s) == "" {
				msg = "missing " + name
				break
			}
			v, err := finite(s)
			if err != nil {
				msg = name + ": " + err.Error()
				break
			}
			p[k] = v
		}
		ev := Event{Line: line}
		if msg == "" {
			if s, ok := field("t"); ok && strings.TrimSpace(s) != "" {
				v, err := finite(s)
				if err != nil {
					msg = "t: " + err.Error()
				}
				ev.T, ev.HasT = v, true
			}
		}
		if msg != "" {
			bad = append(bad, LineError{Line: line, Msg: msg})
			continue
		}
		ev.Pos = axes.Apply(p)
		s, _ := field("type")
		ev.Type = typeName(s)
		s, _ = field("session")
		ev.Session = strings.TrimSpace(s)
		events = append(events, ev)
	}
	return events, bad, nil
}

func typeName(s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return DefaultType
	}
	return s
}

func readJSONL(r io.Reader, axes Axes) ([]Event, []LineError, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	var (
		events []Event
		bad    []LineError
	)
	line := 0
	for sc.Scan() {
		line++
		raw := bytes.TrimSpace(sc.Bytes())
		if line == 1 {
			raw = bytes.TrimPrefix(raw, []byte("\ufeff"))
		}
		if len(raw) == 0 {
			continue
		}
		ev, err := jsonEvent(raw)
		if err != nil {
			bad = append(bad, LineError{Line: line, Msg: err.Error()})
			continue
		}
		ev.Line = line
		ev.Pos = axes.Apply(ev.Pos)
		events = append(events, ev)
	}
	if err := sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			bad = append(bad, LineError{Line: line + 1, Msg: fmt.Sprintf("longer than %d bytes; the rows after it were not read", maxLineBytes)})
			return events, bad, nil
		}
		return nil, nil, err
	}
	return events, bad, nil
}

func jsonEvent(raw []byte) (Event, error) {
	var obj map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return Event{}, errors.New("not a JSON object")
	}
	if dec.More() {
		return Event{}, errors.New("more than one JSON value on the line")
	}
	num := func(name string) (float64, bool, error) {
		v, ok := obj[name]
		if !ok || string(v) == "null" {
			return 0, false, nil
		}
		var n json.Number
		if err := json.Unmarshal(v, &n); err != nil {
			return 0, true, fmt.Errorf("%s: %s is not a number", name, v)
		}
		f, err := finite(n.String())
		if err != nil {
			return 0, true, fmt.Errorf("%s: %v", name, err)
		}
		return f, true, nil
	}
	var ev Event
	for k, name := range []string{"x", "y", "z"} {
		v, ok, err := num(name)
		if err != nil {
			return Event{}, err
		}
		if !ok {
			return Event{}, errors.New("missing " + name)
		}
		ev.Pos[k] = v
	}
	t, ok, err := num("t")
	if err != nil {
		return Event{}, err
	}
	ev.T, ev.HasT = t, ok
	ev.Type = DefaultType
	if v, ok := obj["type"]; ok && string(v) != "null" {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return Event{}, fmt.Errorf("type: %s is not a string", v)
		}
		ev.Type = typeName(s)
	}
	if v, ok := obj["session"]; ok && string(v) != "null" {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			var n json.Number
			if err := json.Unmarshal(v, &n); err != nil {
				return Event{}, fmt.Errorf("session: %s is not a string or number", v)
			}
			s = n.String()
		}
		ev.Session = strings.TrimSpace(s)
	}
	return ev, nil
}
