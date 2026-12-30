package formspec

import (
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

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
	if len(words) == 1 && want > 1 {
		// One number for all of them, as a cube's size is in other tools.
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

// ColorFix is the fix for a colour s that is not written '#rrggbb': the same colour written so when s is a common name, #rgb or #rrggbbaa.
func ColorFix(s string) string {
	hex := colorNames[strings.ToLower(strings.TrimSpace(s))]
	if h, ok := strings.CutPrefix(strings.TrimSpace(s), "#"); ok {
		switch len(h) {
		case 3:
			hex = "#" + string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		case 8:
			hex = "#" + h[:6]
		}
	}
	if hex == "" {
		return "write it as '#rrggbb', such as '#a08070', in quotes"
	}
	return "write '" + hex + "'"
}
