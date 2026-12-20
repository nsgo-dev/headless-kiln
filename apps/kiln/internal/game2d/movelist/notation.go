package movelist

import (
	"fmt"
	"strings"
)

// Notation is one move's input in numpad notation, facing right: 6 is forward, 4 back, 2 down, 8 up, 5 neutral and 1, 3, 7 and 9 the diagonals, as NSGo Game's fighting package reads directions.
type Notation struct {
	// Charge is the directions written inside a leading [ ], such as "4" or "147"; empty without a charge.
	Charge string
	// Steps are the motion entries as written: one digit each, or the digits of a ( ) group, any of which satisfies that entry.
	Steps []string
	// Buttons are the button labels in order.
	Buttons []string
	// All is set when the buttons are joined by +, a chord pressed together; / joins buttons any one of which finishes the move.
	All bool
}

// ParseNotation reads a notation such as 236P, 623K, 41236HS, [4]6P, 66, (23)6P or P+K.
func ParseNotation(s string) (Notation, error) {
	var n Notation
	src := strings.Join(strings.Fields(s), "")
	if src == "" {
		return n, fmt.Errorf("empty input")
	}
	i := 0
	digits := func(open, close byte) (string, error) {
		end := strings.IndexByte(src[i:], close)
		if end < 0 {
			return "", fmt.Errorf("%q opens %c at %d without a closing %c", s, open, i+1, close)
		}
		body := src[i+1 : i+end]
		if err := checkDigits(body); err != nil {
			return "", fmt.Errorf("%q: %c%s%c: %v", s, open, body, close, err)
		}
		i += end + 1
		return body, nil
	}
	if src[0] == '[' {
		body, err := digits('[', ']')
		if err != nil {
			return n, err
		}
		if body == "5" {
			return n, fmt.Errorf("%q charges neutral; charge a direction such as [4] or [2]", s)
		}
		n.Charge = body
	}
motion:
	for i < len(src) {
		c := src[i]
		switch {
		case c >= '1' && c <= '9':
			n.Steps = append(n.Steps, string(c))
			i++
		case c == '(':
			body, err := digits('(', ')')
			if err != nil {
				return n, err
			}
			n.Steps = append(n.Steps, body)
		default:
			break motion
		}
	}
	if n.Charge != "" && len(n.Steps) == 0 {
		return n, fmt.Errorf("%q charges [%s] but has no motion after it, such as [4]6P", s, n.Charge)
	}
	var sep byte
	for i < len(src) {
		start := i
		if !isLetter(src[i]) {
			return n, fmt.Errorf("%q: unexpected %q at %d; write directions 1-9, then button labels joined by + or /", s, src[i], i+1)
		}
		for i < len(src) && (isLetter(src[i]) || src[i] == '_') {
			i++
		}
		label := src[start:i]
		for _, b := range n.Buttons {
			if b == label {
				return n, fmt.Errorf("%q presses %s twice", s, label)
			}
		}
		n.Buttons = append(n.Buttons, label)
		if i == len(src) {
			break
		}
		c := src[i]
		if c != '+' && c != '/' {
			return n, fmt.Errorf("%q: unexpected %q at %d; join buttons with + (together) or / (any one)", s, c, i+1)
		}
		if sep != 0 && c != sep {
			return n, fmt.Errorf("%q mixes + and /; a move is one chord or one choice of buttons", s)
		}
		sep = c
		i++
		if i == len(src) {
			return n, fmt.Errorf("%q ends with %c", s, c)
		}
	}
	n.All = sep == '+'
	if len(n.Steps) == 0 && len(n.Buttons) == 0 {
		return n, fmt.Errorf("%q has neither a motion nor a button", s)
	}
	for k := 1; k < len(n.Steps); k++ {
		if n.Steps[k] == "5" && n.Steps[k-1] == "5" {
			return n, fmt.Errorf("%q repeats 5; a double tap is a direction written twice, such as 66", s)
		}
	}
	return n, nil
}

// String writes n back in the notation ParseNotation reads.
func (n Notation) String() string {
	var b strings.Builder
	if n.Charge != "" {
		b.WriteString("[" + n.Charge + "]")
	}
	for _, s := range n.Steps {
		if len(s) > 1 {
			b.WriteString("(" + s + ")")
		} else {
			b.WriteString(s)
		}
	}
	sep := "/"
	if n.All {
		sep = "+"
	}
	b.WriteString(strings.Join(n.Buttons, sep))
	return b.String()
}

// Motion is the motion as NSGo Game's fighting.Move takes it: a direction written twice in a row, a double tap such as 66, becomes d, 5, d, since fighting matches entries on distinct steps and holding 6 for two steps would satisfy 6, 6.
func (n Notation) Motion() []string {
	var out []string
	for k, s := range n.Steps {
		if k > 0 && s == n.Steps[k-1] {
			out = append(out, "5")
		}
		out = append(out, s)
	}
	return out
}

// ChargeDirs is the charge as fighting.Charge.Dirs takes it: a single cardinal direction holds any direction pushed that way, so [4] accepts 147, [6] 369, [2] 123 and [8] 789, while a diagonal or several digits hold exactly those.
func (n Notation) ChargeDirs() string {
	switch n.Charge {
	case "4":
		return "147"
	case "6":
		return "369"
	case "2":
		return "123"
	case "8":
		return "789"
	}
	return n.Charge
}

// checkDigits checks a non-empty string of distinct digits 1 to 9.
func checkDigits(s string) error {
	if s == "" {
		return fmt.Errorf("no directions")
	}
	seen := map[rune]bool{}
	for _, r := range s {
		if r < '1' || r > '9' {
			return fmt.Errorf("%q is not a direction 1-9", r)
		}
		if seen[r] {
			return fmt.Errorf("direction %c twice", r)
		}
		seen[r] = true
	}
	return nil
}

func isLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }
