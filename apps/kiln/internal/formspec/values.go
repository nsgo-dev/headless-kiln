package formspec

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// oneForAll are the keys whose value may be one number for every axis in other tools.
var oneForAll = map[string]bool{"size": true, "radii": true, "scale": true}

// VectorFix is the fix for the value n of field, which should be a list of want numbers: the line to write, with the numbers n has in it, as in write pos: [0, 0.3, 0].
func VectorFix(n *yaml.Node, field string, want int) string {
	name := field[strings.LastIndexByte(field, '.')+1:]
	name, _, _ = strings.Cut(name, "[")
	var words []string
	switch n.Kind {
	case yaml.SequenceNode:
		for _, e := range n.Content {
			words = append(words, e.Value)
		}
	case yaml.ScalarNode:
		words = strings.FieldsFunc(n.Value, func(r rune) bool { return strings.ContainsRune(" ,;()<>[]", r) })
	}
	whole := len(words) == want
	if len(words) == 1 && want > 1 && oneForAll[name] {
		// One number for all of them, as a cube's size is in other tools; one of a position or rotation does not say which axis it is for.
		words = slices.Repeat(words, want)
		whole = true
	}
	for _, w := range words {
		if _, err := strconv.ParseFloat(w, 64); err != nil {
			whole = false
		}
	}
	if !whole {
		letters := []string{"x", "y", "z", "w"}
		if want > len(letters) {
			return "write " + strconv.Itoa(want) + " values"
		}
		words = letters[:want]
	}
	return "write " + name + ": [" + strings.Join(words, ", ") + "]"
}

// colorNames are the CSS colours agents name most, as '#rrggbb'.
var colorNames = map[string]string{
	"black": "#000000", "white": "#ffffff", "gray": "#808080", "grey": "#808080", "silver": "#c0c0c0", "red": "#ff0000", "green": "#008000", "blue": "#0000ff", "yellow": "#ffff00", "orange": "#ffa500", "purple": "#800080", "pink": "#ffc0cb", "brown": "#a52a2a", "beige": "#f5f5dc", "gold": "#ffd700", "cyan": "#00ffff", "magenta": "#ff00ff", "navy": "#000080", "teal": "#008080", "tan": "#d2b48c", "darkgray": "#a9a9a9", "darkgrey": "#a9a9a9", "lightgray": "#d3d3d3", "lightgrey": "#d3d3d3",
}

// TextFix is the fix for the list or mapping n that key has where it takes text: for a colour the same one as '#rrggbb' when n is its red, green and blue as whole numbers up to 255 or as only ones and zeros, whose encoding does not matter; "" for any other key.
func TextFix(key string, n *yaml.Node) string {
	if !strings.Contains(strings.ToLower(key), "color") {
		return ""
	}
	var rgb []float64
	largest, whole := 0.0, true
	if n.Kind == yaml.SequenceNode && len(n.Content) >= 3 {
		for _, e := range n.Content[:3] {
			v, err := strconv.ParseFloat(e.Value, 64)
			if err != nil || v < 0 || v > 255 {
				return "write " + key + ": '#rrggbb'"
			}
			rgb = append(rgb, v)
			largest, whole = max(largest, v), whole && v == math.Trunc(v)
		}
	}
	if len(rgb) != 3 || !whole {
		return "write " + key + ": '#rrggbb'"
	}
	scale := 1.0
	if largest <= 1 {
		scale = 255
	}
	return fmt.Sprintf("write %s: '#%02x%02x%02x'", key, int(rgb[0]*scale), int(rgb[1]*scale), int(rgb[2]*scale))
}

// AngleFix is the fix for the value s of key, a rotation in radians written with a unit such as 45deg, or "".
func AngleFix(key, s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, unit := range []string{"degrees", "deg", "°"} {
		if number, ok := strings.CutSuffix(s, unit); ok {
			if v, err := strconv.ParseFloat(strings.TrimSpace(number), 64); err == nil {
				return "write " + key + ": " + radians(v) + ", the same in radians"
			}
		}
	}
	return ""
}

// radians writes v degrees in radians, to four decimals.
func radians(v float64) string {
	return strconv.FormatFloat(math.Round(v*math.Pi/180*1e4)/1e4, 'f', -1, 64)
}

// ColorFix is the fix for a colour s that is not written '#rrggbb': the same colour written so when s is a common name, #rgb or #rrggbbaa.
func ColorFix(s string) string {
	hex := colorNames[strings.ToLower(strings.TrimSpace(s))]
	h, ok := strings.CutPrefix(strings.TrimSpace(s), "#")
	if !ok {
		h, ok = strings.CutPrefix(strings.ToLower(h), "0x")
	}
	if ok && !strings.ContainsFunc(h, func(r rune) bool { return !strings.ContainsRune("0123456789abcdefABCDEF", r) }) {
		switch len(h) {
		case 3:
			hex = "#" + string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		case 6:
			hex = "#" + h
		case 8:
			hex = "#" + h[:6]
		}
	}
	if hex == "" {
		return "write it as '#rrggbb', such as '#a08070', in quotes"
	}
	return "write '" + hex + "'"
}
