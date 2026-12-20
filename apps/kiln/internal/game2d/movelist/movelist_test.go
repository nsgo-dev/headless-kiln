package movelist

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/fighting"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

func mustLoad(t *testing.T, name string) (*File, []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(path, data, strings.HasSuffix(name, ".yaml"))
	if err != nil {
		t.Fatalf("Parse %s: %v", name, err)
	}
	return f, data
}

func mustSet(t *testing.T, f *File) *fighting.MoveSet {
	t.Helper()
	set, err := f.MoveSet()
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestParseNotation(t *testing.T) {
	tests := []struct {
		in       string
		want     Notation
		motion   []string
		charge   string
		priority int
	}{
		{in: "236P", want: Notation{Steps: []string{"2", "3", "6"}, Buttons: []string{"P"}}, motion: []string{"2", "3", "6"}, priority: 31},
		{in: "623K", want: Notation{Steps: []string{"6", "2", "3"}, Buttons: []string{"K"}}, motion: []string{"6", "2", "3"}, priority: 31},
		{in: "41236HS", want: Notation{Steps: []string{"4", "1", "2", "3", "6"}, Buttons: []string{"HS"}}, motion: []string{"4", "1", "2", "3", "6"}, priority: 51},
		{in: "[4]6P", want: Notation{Charge: "4", Steps: []string{"6"}, Buttons: []string{"P"}}, motion: []string{"6"}, charge: "147", priority: 16},
		{in: "[2]8K", want: Notation{Charge: "2", Steps: []string{"8"}, Buttons: []string{"K"}}, motion: []string{"8"}, charge: "123", priority: 16},
		{in: "[1]9P", want: Notation{Charge: "1", Steps: []string{"9"}, Buttons: []string{"P"}}, motion: []string{"9"}, charge: "1", priority: 16},
		{in: "[147]6P", want: Notation{Charge: "147", Steps: []string{"6"}, Buttons: []string{"P"}}, motion: []string{"6"}, charge: "147", priority: 16},
		{in: "66", want: Notation{Steps: []string{"6", "6"}}, motion: []string{"6", "5", "6"}, priority: 30},
		{in: "44", want: Notation{Steps: []string{"4", "4"}}, motion: []string{"4", "5", "4"}, priority: 30},
		{in: "656", want: Notation{Steps: []string{"6", "5", "6"}}, motion: []string{"6", "5", "6"}, priority: 30},
		{in: "P+K", want: Notation{Buttons: []string{"P", "K"}, All: true}, priority: 11},
		{in: "LP+LK+LS", want: Notation{Buttons: []string{"LP", "LK", "LS"}, All: true}, priority: 21},
		{in: "P/K", want: Notation{Buttons: []string{"P", "K"}}, priority: 1},
		{in: "236 P+K", want: Notation{Steps: []string{"2", "3", "6"}, Buttons: []string{"P", "K"}, All: true}, motion: []string{"2", "3", "6"}, priority: 41},
		{in: "(23)6P", want: Notation{Steps: []string{"23", "6"}, Buttons: []string{"P"}}, motion: []string{"23", "6"}, priority: 21},
		{in: "5P", want: Notation{Steps: []string{"5"}, Buttons: []string{"P"}}, motion: []string{"5"}, priority: 1},
		{in: "2K", want: Notation{Steps: []string{"2"}, Buttons: []string{"K"}}, motion: []string{"2"}, priority: 11},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			n, err := ParseNotation(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if n.Charge != tt.want.Charge || !slices.Equal(n.Steps, tt.want.Steps) || !slices.Equal(n.Buttons, tt.want.Buttons) || n.All != tt.want.All {
				t.Errorf("ParseNotation = %+v, want %+v", n, tt.want)
			}
			if !slices.Equal(n.Motion(), tt.motion) {
				t.Errorf("Motion = %v, want %v", n.Motion(), tt.motion)
			}
			if n.ChargeDirs() != tt.charge {
				t.Errorf("ChargeDirs = %q, want %q", n.ChargeDirs(), tt.charge)
			}
			if p := Priority(n); p != tt.priority {
				t.Errorf("Priority = %d, want %d", p, tt.priority)
			}
			back, err := ParseNotation(n.String())
			if err != nil || back.String() != n.String() {
				t.Errorf("String %q does not parse back: %v", n.String(), err)
			}
		})
	}
}

func TestParseNotationRefuses(t *testing.T) {
	for in, want := range map[string]string{
		"":       "empty",
		"[4]P":   "no motion after it",
		"[5]6P":  "charges neutral",
		"[4":     "without a closing ]",
		"(23":    "without a closing )",
		"(22)6P": "twice",
		"[0]6P":  "not a direction",
		"236P+":  "ends with +",
		"P+K/S":  "mixes + and /",
		"P+P":    "twice",
		"236P6":  "unexpected",
		"j.236P": "unexpected",
		"55P":    "repeats 5",
		"2-3-6P": "unexpected",
	} {
		_, err := ParseNotation(in)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseNotation(%q) = %v, want an error with %q", in, err, want)
		}
	}
}

// TestMoveSetRoundTrips builds the sample's move set, writes it with fighting.Encode and requires fighting.Parse to read back the same set, and the timing the defaults and overrides give.
func TestMoveSetRoundTrips(t *testing.T) {
	f, _ := mustLoad(t, "sample.movelist.yaml")
	set := mustSet(t, f)
	data, back, err := Encode(set)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := fighting.Parse(data)
	if err != nil {
		t.Fatalf("fighting.Parse: %v\n%s", err, data)
	}
	again, err := fighting.Encode(parsed)
	if err != nil || string(again) != string(data) {
		t.Fatalf("Encode(Parse(data)) differs: %v\n%s", err, again)
	}
	if back.Input != DefaultInput {
		t.Errorf("input %+v", back.Input)
	}
	if !slices.Equal(back.Buttons(), []string{"p", "k", "s", "heavy"}) {
		t.Errorf("buttons %v", back.Buttons())
	}
	byName := map[string]fighting.Move{}
	for _, m := range back.Moves {
		byName[m.Name] = m
	}
	if m := byName["Fireball"]; m.Window != 12 || m.Buffer != DefaultBuffer || m.Priority != 31 || !slices.Equal(m.Press, []string{"p"}) {
		t.Errorf("Fireball %+v", m)
	}
	if m := byName["Super"]; m.Window != 24 || !slices.Equal(m.Press, []string{"heavy"}) {
		t.Errorf("Super %+v", m)
	}
	if m := byName["Dragon Punch"]; m.Priority != 40 {
		t.Errorf("Dragon Punch %+v", m)
	}
	if m := byName["Sonic Boom"]; m.Charge == nil || *m.Charge != (fighting.Charge{Dirs: "147", Steps: 40, Grace: DefaultChargeGrace}) || m.Buffer != 0 {
		t.Errorf("Sonic Boom %+v", m)
	}
	if m := byName["Flash Kick"]; m.Charge == nil || m.Charge.Dirs != "123" || m.Charge.Steps != DefaultCharge {
		t.Errorf("Flash Kick %+v", m)
	}
	if m := byName["Forward Dash"]; !slices.Equal(m.Motion, []string{"6", "5", "6"}) || m.Window != 12 || len(m.Press) != 0 {
		t.Errorf("Forward Dash %+v", m)
	}
	if m := byName["Throw"]; !m.PressAll || m.PressWindow != DefaultPressWindow || len(m.Motion) != 0 || m.Priority != 11 {
		t.Errorf("Throw %+v", m)
	}
	if m := byName["Low Kick"]; !slices.Equal(m.Motion, []string{"2"}) || m.Buffer != 0 || m.Window != 0 {
		t.Errorf("Low Kick %+v", m)
	}
	if len(back.Combos) != 2 || !slices.Equal(back.Combos[0].Sequence, []string{"Punch", "Slash"}) || back.Combos[0].Gap != DefaultGap || !slices.Equal(back.Combos[1].Sequence, []string{"Low Kick", "Fireball"}) || back.Combos[1].Gap != 16 {
		t.Errorf("combos %+v", back.Combos)
	}
}

// TestTextMatchesYAML reads the text sample, the YAML sample less its timing, buttons and priorities, into the same inputs and combos.
func TestTextMatchesYAML(t *testing.T) {
	y, _ := mustLoad(t, "sample.movelist.yaml")
	x, _ := mustLoad(t, "sample.movelist.txt")
	if len(x.Moves) != len(y.Moves) || len(x.Combos) != len(y.Combos) {
		t.Fatalf("text has %d moves and %d combos", len(x.Moves), len(x.Combos))
	}
	for i := range x.Moves {
		if x.Moves[i].Name != y.Moves[i].Name || x.Moves[i].notation.String() != y.Moves[i].notation.String() {
			t.Errorf("move %d: %s %s, want %s %s", i, x.Moves[i].Name, x.Moves[i].notation, y.Moves[i].Name, y.Moves[i].notation)
		}
	}
	for i := range x.Combos {
		if !slices.Equal(x.Combos[i].moves, y.Combos[i].moves) {
			t.Errorf("combo %d: %v, want %v", i, x.Combos[i].moves, y.Combos[i].moves)
		}
	}
	set := mustSet(t, x)
	if !slices.Equal(set.Buttons(), []string{"p", "k", "s", "hs"}) {
		t.Errorf("text buttons %v", set.Buttons())
	}
}

func TestParseErrorsArePlaced(t *testing.T) {
	tests := []struct {
		name, data string
		yaml       bool
		line       int
		want       string
	}{
		{name: "bad input", yaml: true, data: "version: 1\nmoves:\n  - name: a\n    input: 236P\n  - name: b\n    input: 2x6P\n", line: 6, want: "unexpected"},
		{name: "unknown key", yaml: true, data: "version: 1\nmoves:\n  - name: a\n    input: 236P\n    speed: 3\n", line: 5, want: "speed"},
		{name: "version", yaml: true, data: "version: 2\nmoves:\n  - {name: a, input: P}\n", line: 1, want: "version"},
		{name: "undeclared button", yaml: true, data: "version: 1\nbuttons:\n  - label: P\nmoves:\n  - name: a\n    input: 236K\n", line: 6, want: "buttons does not list"},
		{name: "combo", yaml: true, data: "version: 1\nmoves:\n  - {name: a, input: P}\ncombos:\n  - name: c\n    sequence: [a, 236Z]\n", line: 6, want: "no move is named"},
		{name: "duplicate", yaml: false, data: "a = P\n\nb = K\na = 236P\n", line: 4, want: "named twice"},
		{name: "text line", yaml: false, data: "# moves\nFireball 236P\n", line: 2, want: "not name = input"},
		{name: "text combo", yaml: false, data: "a = P\nc = a > b\n", line: 2, want: "no move is named"},
		{name: "same action", yaml: false, data: "a = P\nb = p\n", line: 0, want: "both read from"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse("list", []byte(tt.data), tt.yaml)
			e, ok := loaderr.As(err)
			if !ok || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Parse = %v, want a loaderr with %q", err, tt.want)
			}
			if e.Line != tt.line || e.File != "list" {
				t.Errorf("at %s:%d, want list:%d (%v)", e.File, e.Line, tt.line, err)
			}
		})
	}
}

func TestMoveSetErrors(t *testing.T) {
	for data, want := range map[string]string{
		"version: 1\nmoves:\n  - {name: a, input: 236P, window: 1}\n":                 "window",
		"version: 1\nmoves:\n  - {name: a, input: 2P, window: 4}\n":                   "sets a window",
		"version: 1\nmoves:\n  - {name: a, input: 236P, charge: 30}\n":                "holds no charge",
		"version: 1\nmoves:\n  - {name: a, input: P, pressWindow: 3}\n":               "no chord",
		"version: 1\nmoves:\n  - {name: a, input: 66, buffer: 3}\n":                   "not a motion and a button",
		"version: 1\ndefaults: {window: 200}\nmoves:\n  - {name: a, input: 41236P}\n": "NSGo Game refuses",
	} {
		f, err := Parse("list", []byte(data), true)
		if err != nil {
			t.Fatalf("%q: %v", data, err)
		}
		_, err = f.MoveSet()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: MoveSet = %v, want %q", data, err, want)
		}
		if e, ok := loaderr.As(err); !ok || !strings.HasPrefix(e.Field, "moves[0]") {
			t.Errorf("%q: error %v is not at moves[0]", data, err)
		}
	}
	f, err := Parse("list", []byte("a = P\nb = 41236K\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	f.Defaults.Window = new(200)
	_, err = f.MoveSet()
	if e, ok := loaderr.As(err); !ok || e.Line != 2 || e.Field != "" {
		t.Errorf("text MoveSet = %v, want it at line 2", err)
	}
	var many strings.Builder
	for i := range fighting.MaxButtons + 1 {
		many.WriteString("m" + string(rune('a'+i/26)) + string(rune('a'+i%26)) + " = B" + string(rune('a'+i/26)) + string(rune('a'+i%26)) + "\n")
	}
	if _, err := Parse("list", []byte(many.String()), false); err == nil || !strings.Contains(err.Error(), "at most 32") {
		t.Errorf("33 buttons: %v", err)
	}
}
