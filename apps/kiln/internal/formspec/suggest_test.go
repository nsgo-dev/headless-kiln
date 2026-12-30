package formspec

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestUnknownKeyFix(t *testing.T) {
	scene := []string{"id", "x", "y", "posZ", "rotX", "rotY", "rotZ", "scaleX", "scaleY", "scaleZ"}
	sculpt := []string{"shape", "pos", "rot", "radius", "size"}
	many := strings.Fields(strings.Repeat("aKeyOfMany ", 40))
	for _, tc := range []struct {
		key    string
		known  []string
		format string
		want   string
	}{
		{"position", scene, "scene", "write x, y and posZ, each a number"},
		{"Rotation", scene, "scene", "write rotX, rotY and rotZ, each in radians (90 degrees is 1.5708)"},
		{"position", sculpt, "sculpt", "write pos: [x, y, z]"},
		{"cube", sculpt, "sculpt", "write shape: box, size: [width, height, depth]"},
		{"r", sculpt, "sculpt", "write radius instead"},
		{"diameter", sculpt, "sculpt", "write radius, half the diameter"},
		{"base_color", []string{"baseColor"}, "material", "write baseColor instead"},
		{"raduis", sculpt, "sculpt", `did you mean "radius"?`},
		{"radus", sculpt, "sculpt", `did you mean "radius"?`},
		{"RADIUS", sculpt, "sculpt", "write radius instead"},
		{"zzzzzzzz", sculpt, "sculpt", "use one of: shape, pos, rot, radius, size"},
		{"zzzzzzzz", many, "sculpt", "kiln spec sculpt shows the keys"},
		{"zzzzzzzz", []string{"version", "views"}, "", "use one of: version, views"},
	} {
		if got := UnknownKeyFix(tc.key, tc.known, tc.format); got != tc.want {
			t.Errorf("UnknownKeyFix(%q, %s) = %q, want %q", tc.key, tc.format, got, tc.want)
		}
	}
}

// TestValueFix checks the choice suggested for a value another tool uses or a misspelt one.
func TestValueFix(t *testing.T) {
	ops, shapes := []string{"union", "subtract", "intersect"}, []string{"sphere", "box", "capsule", "tube"}
	for _, tc := range []struct {
		key, value string
		choices    []string
		want       string
	}{
		{"op", "difference", ops, "write op: subtract"},
		{"op", "Union", ops, "write op: union"},
		{"op", "substract", ops, "write op: subtract"},
		{"shape", "uv_sphere", shapes, "write shape: sphere"},
		{"shape", "cylinder", shapes, "write shape: capsule"},
		{"shape", "zzzz", shapes, "rest"},
	} {
		if got := ValueFix(tc.key, tc.value, tc.choices, "rest"); got != tc.want {
			t.Errorf("ValueFix(%q, %q) = %q, want %q", tc.key, tc.value, got, tc.want)
		}
	}
}

// TestVectorFix checks that the line it shows keeps the numbers the value has.
func TestVectorFix(t *testing.T) {
	for in, want := range map[string]string{
		"0 0.3 0":      "write pos: [0, 0.3, 0]",
		"0.5":          "write pos: [x, y, z]",
		"[1, 2]":       "write pos: [x, y, z]",
		"[1, 2, 3, 4]": "write pos: [x, y, z]",
		"wide":         "write pos: [x, y, z]",
	} {
		var n yaml.Node
		if err := yaml.Unmarshal([]byte(in), &n); err != nil {
			t.Fatal(err)
		}
		if got := VectorFix(n.Content[0], "primitives[2].pos", 3); got != want {
			t.Errorf("VectorFix(%s) = %q, want %q", in, got, want)
		}
	}
	// A cube's one size is every side's, while one number of a position is on no known axis.
	if got := VectorFix(&yaml.Node{Kind: yaml.ScalarNode, Value: "0.5"}, "primitives[2].size", 3); got != "write size: [0.5, 0.5, 0.5]" {
		t.Errorf("size: 0.5 gives %q", got)
	}
}

// TestColorFix checks that a named or short colour is written out.
func TestColorFix(t *testing.T) {
	for in, want := range map[string]string{"red": "write '#ff0000'", "#abc": "write '#aabbcc'", "#11223344": "write '#112233'", "sky": "write it as '#rrggbb', such as '#a08070', in quotes"} {
		if got := ColorFix(in); got != want {
			t.Errorf("ColorFix(%q) = %q, want %q", in, got, want)
		}
	}
}
