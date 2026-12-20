package movelist

import (
	"fmt"
	"reflect"
	"regexp"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/fighting"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// DefaultInput is the input a file that sets none reads: the digital actions up, down, left and right.
var DefaultInput = fighting.Input{Up: "up", Down: "down", Left: "left", Right: "right"}

// Priority is the priority a move gets when it sets none, so a game performs the move with the longest input: 10 per motion entry (a double tap counts its neutral step, a lone 5 counts nothing), 5 for a charge, 1 for a button and 10 more for each further button of a + chord. 41236P (51) beats 236P (31), which beats 6P (11) and 5P or P (1); P+K (11) beats P, and 236P+K (41) beats 236P. Moves of equal priority keep the list's order, so list a dragon punch, 623, before a fireball, 236, whose input it contains, or give it a higher priority.
func Priority(n Notation) int {
	p := 10 * len(n.Motion())
	if len(n.Steps) == 1 && n.Steps[0] == "5" {
		p = 0
	}
	if n.Charge != "" {
		p += 5
	}
	if len(n.Buttons) > 0 {
		p++
	}
	if n.All {
		p += 10 * (len(n.Buttons) - 1)
	}
	return p
}

// MoveSet builds the NSGo Game move set: every move and combo in the list's order, with the file's defaults for the timing a move leaves unset.
func (f *File) MoveSet() (*fighting.MoveSet, error) {
	set := &fighting.MoveSet{Version: fighting.FormatVersion, Input: DefaultInput}
	if f.Input != nil {
		set.Input = *f.Input
	}
	or := func(v, d *int, fallback int) int {
		switch {
		case v != nil:
			return *v
		case d != nil:
			return *d
		}
		return fallback
	}
	for i := range f.Moves {
		m := &f.Moves[i]
		n := m.notation
		fm := fighting.Move{Name: m.Name, Motion: n.Motion()}
		steps := len(fm.Motion)
		if m.Window != nil {
			if steps < 2 {
				return nil, f.at("moves", i, m.line, "window", "remove window, which only a motion of two or more directions takes", "move %q sets a window but its motion has %d direction", m.Name, steps)
			}
			fm.Window = *m.Window
		} else if steps >= 2 {
			per := DefaultWindow
			if f.Defaults.Window != nil {
				per = *f.Defaults.Window
			}
			fm.Window = per * (steps - 1)
		}
		if n.Charge != "" {
			fm.Charge = &fighting.Charge{Dirs: n.ChargeDirs(), Steps: or(m.Charge, f.Defaults.Charge, DefaultCharge), Grace: or(m.ChargeGrace, f.Defaults.ChargeGrace, DefaultChargeGrace)}
		} else if m.Charge != nil || m.ChargeGrace != nil {
			return nil, f.at("moves", i, m.line, "charge", "write the held direction in [ ], such as [4]6P, or remove charge and chargeGrace", "move %q sets a charge time but its input %q holds no charge", m.Name, m.Input)
		}
		for _, b := range n.Buttons {
			fm.Press = append(fm.Press, f.Action(b))
		}
		if n.All && len(n.Buttons) > 1 {
			fm.PressAll = true
			fm.PressWindow = or(m.PressWindow, f.Defaults.PressWindow, DefaultPressWindow)
		} else if m.PressWindow != nil {
			return nil, f.at("moves", i, m.line, "pressWindow", "join two or more buttons with +, or remove pressWindow", "move %q sets a pressWindow but its input %q is no chord", m.Name, m.Input)
		}
		switch {
		case len(fm.Press) > 0 && steps > 0:
			fallback := 0
			if steps >= 2 {
				fallback = DefaultBuffer
				if f.Defaults.Buffer != nil {
					fallback = *f.Defaults.Buffer
				}
			}
			fm.Buffer = or(m.Buffer, nil, fallback)
		case m.Buffer != nil:
			return nil, f.at("moves", i, m.line, "buffer", "remove buffer, which only a motion finished by a button takes", "move %q sets a buffer but its input %q is not a motion and a button", m.Name, m.Input)
		}
		fm.Priority = Priority(n)
		if m.Priority != nil {
			fm.Priority = *m.Priority
		}
		set.Moves = append(set.Moves, fm)
	}
	for i := range f.Combos {
		c := &f.Combos[i]
		fc := fighting.Combo{Name: c.Name, Gap: or(c.Gap, f.Defaults.Gap, DefaultGap)}
		for _, k := range c.moves {
			fc.Sequence = append(fc.Sequence, f.Moves[k].Name)
		}
		set.Combos = append(set.Combos, fc)
	}
	if err := set.Validate(); err != nil {
		return nil, f.relocate(err)
	}
	return set, nil
}

// movesField matches the move or combo a fighting.Validate field names.
var movesField = regexp.MustCompile(`^(moves|combos)\[(\d+)\]`)

// relocate points an error fighting.Validate returns at the move or combo of the list it names: the same field of a YAML file, whose moves and combos keep their indexes, or the line of a text file.
func (f *File) relocate(err error) error {
	e, ok := loaderr.As(err)
	if !ok {
		return err
	}
	out := *e
	out.Problem = "movelist: NSGo Game refuses the move set: " + e.Problem
	m := movesField.FindStringSubmatch(e.Field)
	if f.text {
		out.Field = ""
		if m != nil {
			i, _ := strconv.Atoi(m[2])
			if m[1] == "moves" && i < len(f.Moves) {
				out.Line = f.Moves[i].line
			} else if m[1] == "combos" && i < len(f.Combos) {
				out.Line = f.Combos[i].line
			}
		}
	} else if m != nil {
		out.Field = m[0]
	}
	return &out
}

// Encode writes the move set as fighting.Encode does and parses it back with fighting.Parse, so what is written is exactly what NSGo Game loads.
func Encode(set *fighting.MoveSet) ([]byte, *fighting.MoveSet, error) {
	data, err := fighting.Encode(set)
	if err != nil {
		return nil, nil, err
	}
	back, err := fighting.Parse(data)
	if err != nil {
		return nil, nil, fmt.Errorf("movelist: NSGo Game cannot parse the move set it encoded: %w", err)
	}
	if !reflect.DeepEqual(back, set) {
		return nil, nil, fmt.Errorf("movelist: the move set changed through fighting.Encode and fighting.Parse")
	}
	return data, back, nil
}
