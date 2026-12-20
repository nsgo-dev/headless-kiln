// Package movelist turns a fighting game's move list in numpad notation into kiln movelist's outputs: an NSGo Game fighting.MoveSet, which its Recognizer runs, a command-list sheet drawn with inputprompts' glyph shapes and styles, and a cross-check against kiln framedata's moves.
package movelist

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/fighting"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// FormatVersion is the only version of the *.movelist.yaml format.
const FormatVersion = 1

// Defaults for the timing a file's defaults and its moves leave unset, in steps (frames at the game's fixed step rate).
const (
	// DefaultWindow is the steps allowed per motion entry after the first, so 236 gets 12 and 41236 24, as NSGo Game's own example move set gives a quarter circle.
	DefaultWindow = 6
	// DefaultBuffer is how many steps the button may come after a motion of two or more entries; a one-direction move such as 2K needs the direction held as the button is pressed.
	DefaultBuffer = 8
	// DefaultCharge is how many steps a charge is held, about three quarters of a second at 60 steps a second.
	DefaultCharge = 45
	// DefaultChargeGrace is how many steps may pass between releasing a charge and the motion after it.
	DefaultChargeGrace = 6
	// DefaultPressWindow is how many steps apart the buttons of a + chord may be pressed.
	DefaultPressWindow = 2
	// DefaultGap is the most steps between consecutive moves of a combo.
	DefaultGap = 20
)

// File is a move list: a *.movelist.yaml file, or a text file of name = input lines.
type File struct {
	Version int    `yaml:"version"`
	Name    string `yaml:"name,omitempty"`
	// Input names the actions and axes the directions come from; nil means the actions up, down, left and right.
	Input    *fighting.Input `yaml:"input,omitempty"`
	Buttons  []Button        `yaml:"buttons,omitempty"`
	Defaults Defaults        `yaml:"defaults,omitempty"`
	Moves    []Move          `yaml:"moves"`
	Combos   []Combo         `yaml:"combos,omitempty"`

	// text is set for a text file, whose positions are lines rather than YAML fields.
	text bool
}

// Button names a button label the inputs use: the action NSGo Game reads it from and the colour the sheet draws it in.
type Button struct {
	Label  string `yaml:"label"`
	Action string `yaml:"action,omitempty"`
	Color  string `yaml:"color,omitempty"`
}

// Defaults set the timing of every move and combo that does not set its own.
type Defaults struct {
	Window      *int `yaml:"window,omitempty"`
	Buffer      *int `yaml:"buffer,omitempty"`
	Charge      *int `yaml:"charge,omitempty"`
	ChargeGrace *int `yaml:"chargeGrace,omitempty"`
	PressWindow *int `yaml:"pressWindow,omitempty"`
	Gap         *int `yaml:"gap,omitempty"`
}

// Move is one move: its name, its input in numpad notation and, optionally, its timing.
type Move struct {
	Name  string `yaml:"name"`
	Input string `yaml:"input"`
	// Clip is the kiln framedata clip the move plays; empty means its name.
	Clip string `yaml:"clip,omitempty"`
	// Window is the move's whole motion window in steps, unlike Defaults.Window, which is per entry.
	Window      *int `yaml:"window,omitempty"`
	Buffer      *int `yaml:"buffer,omitempty"`
	Charge      *int `yaml:"charge,omitempty"`
	ChargeGrace *int `yaml:"chargeGrace,omitempty"`
	PressWindow *int `yaml:"pressWindow,omitempty"`
	Priority    *int `yaml:"priority,omitempty"`

	line     int
	notation Notation
}

// Combo is a target combo or chain: moves, named or written as their input, performed one after another.
type Combo struct {
	Name     string   `yaml:"name"`
	Sequence []string `yaml:"sequence"`
	Gap      *int     `yaml:"gap,omitempty"`

	line  int
	moves []int
}

// Notation returns the move's parsed input.
func (m *Move) Notation() Notation { return m.notation }

// ClipName is the framedata clip the move is checked against.
func (m *Move) ClipName() string {
	if m.Clip != "" {
		return m.Clip
	}
	return m.Name
}

// Moves returns the indexes of the combo's moves in File.Moves.
func (c *Combo) Moves() []int { return c.moves }

// Parse reads a move list, YAML when yamlFile is set and text otherwise, and checks every input. Errors carry the file's name and position as a *loaderr.Error.
func Parse(file string, data []byte, yamlFile bool) (*File, error) {
	var (
		f   *File
		err error
	)
	if yamlFile {
		f, err = parseYAML(data)
	} else {
		f, err = parseText(data)
	}
	if err == nil {
		err = f.resolve()
	}
	if err != nil {
		if yamlFile {
			return nil, loaderr.Locate(err, file, data, fixYAML)
		}
		return nil, loaderr.WithFile(err, file)
	}
	return f, nil
}

const fixYAML = "write a version: 1 move list with moves of name and input"

func parseYAML(data []byte) (*File, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", fixYAML, "movelist: empty file")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("movelist: decode: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, loaderr.Errorf("", "keep one YAML document in the file", "movelist: unexpected trailing YAML document")
	}
	if f.Version != FormatVersion {
		return nil, loaderr.Errorf("version", fmt.Sprintf("set version to %d", FormatVersion), "movelist: unsupported version %d", f.Version)
	}
	return &f, nil
}

// parseText reads lines of name = input; an input holding > is a combo of the moves it lists, and # starts a comment.
func parseText(data []byte) (*File, error) {
	f := &File{Version: FormatVersion, text: true}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line, _, _ := strings.Cut(sc.Text(), "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, input, ok := strings.Cut(line, "=")
		name, input = strings.TrimSpace(name), strings.TrimSpace(input)
		if !ok || name == "" || input == "" {
			return nil, &loaderr.Error{Line: n, Problem: fmt.Sprintf("movelist: %q is not name = input", line), Fix: "write one move a line as name = input, such as Hadoken = 236P, or a combo as name = move > move"}
		}
		if strings.Contains(input, ">") {
			c := Combo{Name: name, line: n}
			for item := range strings.SplitSeq(input, ">") {
				c.Sequence = append(c.Sequence, strings.TrimSpace(item))
			}
			f.Combos = append(f.Combos, c)
			continue
		}
		f.Moves = append(f.Moves, Move{Name: name, Input: input, line: n})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return f, nil
}

// at returns an error at a move's or combo's field: a YAML field path, or the line of a text file.
func (f *File) at(list string, i, line int, key, fix, format string, args ...any) error {
	e := loaderr.Errorf(loaderr.Path(list, i, key), fix, "movelist: "+format, args...)
	if f.text {
		e.Field, e.Line = "", line
	}
	return e
}

// resolve parses every input, the buttons and the combos' moves, and checks names and step counts.
func (f *File) resolve() error {
	if len(f.Moves) == 0 {
		return loaderr.Errorf("moves", "add at least one move", "movelist: no moves")
	}
	labels := map[string]bool{}
	for i := range f.Buttons {
		b := &f.Buttons[i]
		field := func(k string) string { return loaderr.Path("buttons", i, k) }
		if b.Label == "" || !validLabel(b.Label) {
			return loaderr.Errorf(field("label"), "write a label of letters and _, such as LP or HS", "movelist: button %d label %q", i, b.Label)
		}
		if labels[b.Label] {
			return loaderr.Errorf(field("label"), "list each button once", "movelist: button %s twice", b.Label)
		}
		labels[b.Label] = true
		if b.Color != "" {
			if _, err := parseColor(b.Color); err != nil {
				return loaderr.Errorf(field("color"), "write #rrggbb", "movelist: button %s colour: %v", b.Label, err)
			}
		}
	}
	for _, d := range []struct {
		key string
		v   *int
		lo  int
	}{{"window", f.Defaults.Window, 1}, {"buffer", f.Defaults.Buffer, 0}, {"charge", f.Defaults.Charge, 1}, {"chargeGrace", f.Defaults.ChargeGrace, 0}, {"pressWindow", f.Defaults.PressWindow, 0}, {"gap", f.Defaults.Gap, 1}} {
		if d.v != nil && (*d.v < d.lo || *d.v > fighting.MaxSteps) {
			return loaderr.Errorf(loaderr.Path("defaults", d.key), fmt.Sprintf("set %s to %d to %d steps", d.key, d.lo, fighting.MaxSteps), "movelist: defaults %s %d", d.key, *d.v)
		}
	}
	names := map[string]bool{}
	byInput := map[string]int{}
	for i := range f.Moves {
		m := &f.Moves[i]
		if m.Name == "" {
			return f.at("moves", i, m.line, "name", "give the move a name", "move %d has no name", i+1)
		}
		if names[m.Name] {
			return f.at("moves", i, m.line, "name", "give each move and combo its own name", "%q is named twice", m.Name)
		}
		names[m.Name] = true
		n, err := ParseNotation(m.Input)
		if err != nil {
			return f.at("moves", i, m.line, "input", "write numpad directions then buttons, such as 236P, [4]6P, 66 or P+K", "move %q: %v", m.Name, err)
		}
		for _, b := range n.Buttons {
			if len(f.Buttons) > 0 && !labels[b] {
				return f.at("moves", i, m.line, "input", "add the button to buttons, or use one listed there", "move %q presses %s, which buttons does not list", m.Name, b)
			}
		}
		m.notation = n
		if _, dup := byInput[n.String()]; !dup {
			byInput[n.String()] = i
		}
		for _, s := range []struct {
			key string
			v   *int
		}{{"window", m.Window}, {"buffer", m.Buffer}, {"charge", m.Charge}, {"chargeGrace", m.ChargeGrace}, {"pressWindow", m.PressWindow}} {
			if s.v != nil && (*s.v < 0 || *s.v > fighting.MaxSteps) {
				return f.at("moves", i, m.line, s.key, fmt.Sprintf("set %s to 0 to %d steps", s.key, fighting.MaxSteps), "move %q %s %d", m.Name, s.key, *s.v)
			}
		}
	}
	all := f.ButtonLabels()
	if len(all) > fighting.MaxButtons {
		return loaderr.Errorf("moves", fmt.Sprintf("use at most %d buttons", fighting.MaxButtons), "movelist: %d buttons, and NSGo Game's fighting takes at most %d", len(all), fighting.MaxButtons)
	}
	actions := map[string]string{}
	for _, b := range all {
		a := f.Action(b)
		if other, dup := actions[a]; dup {
			return loaderr.Errorf("buttons", "give the buttons distinct actions in buttons", "movelist: buttons %s and %s are both read from the action %q", other, b, a)
		}
		actions[a] = b
	}
	for i := range f.Combos {
		c := &f.Combos[i]
		if c.Name == "" {
			return f.at("combos", i, c.line, "name", "give the combo a name", "combo %d has no name", i+1)
		}
		if names[c.Name] {
			return f.at("combos", i, c.line, "name", "give each move and combo its own name", "%q is named twice", c.Name)
		}
		names[c.Name] = true
		if len(c.Sequence) < 2 {
			return f.at("combos", i, c.line, "sequence", "list at least two moves", "combo %q has %d move", c.Name, len(c.Sequence))
		}
		if c.Gap != nil && (*c.Gap < 1 || *c.Gap > fighting.MaxSteps) {
			return f.at("combos", i, c.line, "gap", fmt.Sprintf("set gap to 1 to %d steps", fighting.MaxSteps), "combo %q gap %d", c.Name, *c.Gap)
		}
		c.moves = c.moves[:0]
		for _, item := range c.Sequence {
			k, ok := f.lookup(item, byInput)
			if !ok {
				return f.at("combos", i, c.line, "sequence", "name a move of the list, or write its input exactly", "combo %q: no move is named or has the input %q", c.Name, item)
			}
			c.moves = append(c.moves, k)
		}
	}
	return nil
}

// lookup finds a move by name, else by its input.
func (f *File) lookup(item string, byInput map[string]int) (int, bool) {
	for i := range f.Moves {
		if f.Moves[i].Name == item {
			return i, true
		}
	}
	if n, err := ParseNotation(item); err == nil {
		if k, ok := byInput[n.String()]; ok {
			return k, true
		}
	}
	return 0, false
}

// ButtonLabels are the labels of the buttons: those buttons lists, in its order, else every label the inputs press in order of first use.
func (f *File) ButtonLabels() []string {
	if len(f.Buttons) > 0 {
		out := make([]string, len(f.Buttons))
		for i, b := range f.Buttons {
			out[i] = b.Label
		}
		return out
	}
	var out []string
	seen := map[string]bool{}
	for i := range f.Moves {
		for _, b := range f.Moves[i].notation.Buttons {
			if !seen[b] {
				seen[b] = true
				out = append(out, b)
			}
		}
	}
	return out
}

// Action is the action a button label is read from: its buttons entry's action, else the label in lower case.
func (f *File) Action(label string) string {
	for _, b := range f.Buttons {
		if b.Label == label && b.Action != "" {
			return b.Action
		}
	}
	return strings.ToLower(label)
}

func validLabel(s string) bool {
	if s == "" || !isLetter(s[0]) {
		return false
	}
	for i := range len(s) {
		if c := s[i]; !isLetter(c) && c != '_' {
			return false
		}
	}
	return true
}
