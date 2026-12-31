package geonodes

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// lineError is an error at a line of the file.
type lineError struct {
	line int
	msg  string
}

func (e *lineError) Error() string {
	if e.line <= 0 {
		return e.msg
	}
	return fmt.Sprintf("line %d: %s", e.line, e.msg)
}

func at(n *yaml.Node, format string, args ...any) error {
	line := 0
	if n != nil {
		line = n.Line
	}
	return &lineError{line, fmt.Sprintf(format, args...)}
}

// pair is one entry of a mapping.
type pair struct {
	name     string
	key, val *yaml.Node
}

func deref(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func isNull(n *yaml.Node) bool {
	return n == nil || n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

// pairs returns the entries of mapping n in order; what names it in errors, and keys, when set, are the keys it may have.
func pairs(n *yaml.Node, what string, keys ...string) ([]pair, error) {
	n = deref(n)
	if isNull(n) {
		return nil, nil
	}
	if n.Kind != yaml.MappingNode {
		return nil, at(n, "%s is a mapping, as in {name: value}", what)
	}
	seen := map[string]bool{}
	var out []pair
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], deref(n.Content[i+1])
		if k.Kind != yaml.ScalarNode {
			return nil, at(k, "%s has a key that is not a name", what)
		}
		if seen[k.Value] {
			return nil, at(k, "%s has %s twice", what, k.Value)
		}
		seen[k.Value] = true
		if keys != nil {
			known := false
			for _, w := range keys {
				known = known || w == k.Value
			}
			if !known {
				return nil, at(k, "%s has no key %q; %s", what, k.Value, formspec.UnknownKeyFix(k.Value, keys, ""))
			}
		}
		out = append(out, pair{k.Value, k, v})
	}
	return out, nil
}

func find(ps []pair, name string) *yaml.Node {
	for _, p := range ps {
		if p.name == name {
			return p.val
		}
	}
	return nil
}

func isText(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!str" }

// textOf returns the string scalar n holds, a number or boolean as it is written.
func textOf(n *yaml.Node, what string) (string, error) {
	if n = deref(n); n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return "", at(n, "%s is a text", what)
	}
	return n.Value, nil
}

// number returns the number n holds: one, or an expression of numbers such as pi/2.
func number(n *yaml.Node) (float64, bool) {
	n = deref(n)
	if n == nil || n.Kind != yaml.ScalarNode {
		return 0, false
	}
	switch n.Tag {
	case "!!int", "!!float":
		var v float64
		if n.Decode(&v) != nil {
			return 0, false
		}
		return v, true
	case "!!str":
		if strings.TrimSpace(n.Value) == "" {
			return 0, false
		}
		p, err := expr.NewProgram(n.Value, nil, nil)
		if err != nil {
			return 0, false
		}
		var stack []float64
		v := p.Eval(nil, &stack)
		return v, !math.IsNaN(v) && !math.IsInf(v, 0)
	}
	return 0, false
}

// numbersOf returns the numbers of n, a list of least to most of them or, with one, a single number.
func numbersOf(n *yaml.Node, least, most int, what string) ([]float64, error) {
	n = deref(n)
	if n != nil && n.Kind == yaml.SequenceNode {
		if len(n.Content) < least || len(n.Content) > most {
			want := strconv.Itoa(most)
			if least != most {
				want = fmt.Sprintf("%d to %d", least, most)
			}
			return nil, at(n, "%s takes %s numbers, not %d", what, want, len(n.Content))
		}
		out := make([]float64, len(n.Content))
		for i, c := range n.Content {
			v, ok := number(c)
			if !ok {
				return nil, at(c, "%s: %q is not a number", what, c.Value)
			}
			out[i] = v
		}
		return out, nil
	}
	v, ok := number(n)
	if !ok {
		shown := ""
		if n != nil && n.Kind == yaml.ScalarNode {
			shown = fmt.Sprintf(", not %q", n.Value)
		}
		return nil, at(n, "%s takes a number%s", what, shown)
	}
	return []float64{v}, nil
}

// colorOf returns the linear colour n holds: '#rrggbb' or '#rrggbbaa' in sRGB as a picture shows it, or linear numbers.
func colorOf(n *yaml.Node, what string) ([]float64, error) {
	n = deref(n)
	if n != nil && isText(n) && strings.HasPrefix(n.Value, "#") {
		h := n.Value[1:]
		v, err := strconv.ParseUint(h, 16, 32)
		if err != nil || len(h) != 6 && len(h) != 8 {
			return nil, at(n, "%s: %s", what, formspec.ColorFix(n.Value))
		}
		a := 1.0
		if len(h) == 8 {
			a = float64(v&255) / 255
			v >>= 8
		}
		out := make([]float64, 0, 4)
		for _, c := range []uint64{v >> 16 & 255, v >> 8 & 255, v & 255} {
			x := float64(c) / 255
			if x <= 0.04045 {
				x /= 12.92
			} else {
				x = math.Pow((x+0.055)/1.055, 2.4)
			}
			out = append(out, x)
		}
		return append(out, a), nil
	}
	if n != nil && isText(n) {
		if _, ok := number(n); !ok {
			return nil, at(n, "%s: %s", what, formspec.ColorFix(n.Value))
		}
	}
	v, err := numbersOf(n, 3, 4, what)
	if err != nil {
		return nil, err
	}
	if len(v) == 1 {
		v = []float64{v[0], v[0], v[0]}
	}
	if len(v) == 3 {
		v = append(v, 1)
	}
	return v, nil
}

func boolOf(n *yaml.Node, what string) (bool, error) {
	n = deref(n)
	var v bool
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag != "!!bool" || n.Decode(&v) != nil {
		return false, at(n, "%s is true or false", what)
	}
	return v, nil
}
