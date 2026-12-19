package sceneclothedit2

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestSculptTubeErrors checks every tube validation error: each is a field error on its own key, placed on its line.
func TestSculptTubeErrors(t *testing.T) {
	const head = "version: 1\nprimitives:\n"
	for _, c := range []struct {
		name, body, field string
		line              int
	}{
		{"one point", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n", "primitives[0].points", 4},
		{"coincident points", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [0, 0, 0.0000001], radius: 0.1}\n", "primitives[0].points[1].pos", 6},
		{"closed coincident", "  - shape: tube\n    closed: true\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n      - {pos: [0, 1, 0], radius: 0.1}\n      - {pos: [0, 0, 0], radius: 0.1}\n", "primitives[0].points[3].pos", 9},
		{"negative radius", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: -0.1}\n", "primitives[0].points[1].radius", 6},
		{"negative width", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1, width: -1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].points[0].width", 5},
		{"infinite width", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1, width: .inf}\n", "primitives[0].points[1].width", 6},
		{"no volume", "  - shape: tube\n    points:\n      - {pos: [0, 0, 0]}\n      - {pos: [1, 0, 0]}\n", "primitives[0].points", 4},
		{"zero up", "  - shape: tube\n    up: [0, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].up", 4},
		{"parallel up", "  - shape: tube\n    up: [2, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].up", 4},
		{"closed two points", "  - shape: tube\n    closed: true\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].closed", 4},
		{"pos on a tube", "  - shape: tube\n    pos: [1, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].pos", 4},
		{"radius on a tube", "  - shape: tube\n    radius: 0.1\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].radius", 4},
		{"a on a tube", "  - shape: tube\n    a: [1, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].a", 4},
		{"radii on a tube", "  - shape: tube\n    radii: [1, 1, 1]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].radii", 4},
		{"points on a sphere", "  - shape: sphere\n    radius: 0.1\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n", "primitives[0].points", 5},
		{"up on a capsule", "  - shape: capsule\n    a: [0, 0, 0]\n    b: [1, 0, 0]\n    radius: 0.1\n    up: [0, 1, 0]\n", "primitives[0].up", 7},
		{"closed on a box", "  - shape: box\n    size: [1, 1, 1]\n    closed: true\n", "primitives[0].closed", 5},
		// A key is refused when the file sets it, even to its zero value.
		{"zero pos on a tube", "  - shape: tube\n    pos: [0, 0, 0]\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].pos", 4},
		{"zero radius on a tube", "  - shape: tube\n    radius: 0\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n", "primitives[0].radius", 4},
		{"empty points on a sphere", "  - shape: sphere\n    radius: 0.2\n    points: []\n", "primitives[0].points", 5},
		{"closed false on a sphere", "  - shape: sphere\n    radius: 0.2\n    closed: false\n", "primitives[0].closed", 5},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := []byte(head + c.body)
			doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", data)
			if len(ds) > 0 {
				t.Fatal(ds)
			}
			_, err := CompileSculpt(doc, 0)
			var fe *scenesculpt.SculptFieldError
			if !errors.As(err, &fe) || fe.Field != c.field {
				t.Fatalf("error = %v, want a field error on %s", err, c.field)
			}
			if d := scenesculpt.SculptDiagnostic("t.sculpt.yaml", data, err); d.Line != c.line {
				t.Errorf("%s is placed on line %d, want %d", c.field, d.Line, c.line)
			}
		})
	}

	// With rot set, the up a parallel-up error suggests is perpendicular to the tube as the file writes it, so feeding it back compiles.
	rotUp := head + "  - shape: tube\n    rot: [-1.5707963267948966, -1.5707963267948966, 1.5707963267948966]\n    up: %s\n    points:\n      - {pos: [0, 0, 0], radius: 0.1}\n      - {pos: [1, 0, 0], radius: 0.1}\n"
	rdoc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(fmt.Sprintf(rotUp, "[1, 0, 0]")))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	_, err := CompileSculpt(rdoc, 0)
	var ufe *scenesculpt.SculptFieldError
	if !errors.As(err, &ufe) || ufe.Field != "primitives[0].up" {
		t.Fatalf("rotated parallel up: error %v, want a field error on primitives[0].up", err)
	}
	m := regexp.MustCompile(`such as (\[[^\]]*\])`).FindStringSubmatch(ufe.Msg)
	if m == nil {
		t.Fatalf("rotated parallel up: %q names no perpendicular", ufe.Msg)
	}
	if m[1] == "[1, 0, 0]" {
		t.Fatalf("rotated parallel up suggests the up already written: %q", ufe.Msg)
	}
	if rdoc, ds = sceneparams.ParseSculpt("t.sculpt.yaml", []byte(fmt.Sprintf(rotUp, m[1]))); len(ds) > 0 {
		t.Fatal(ds)
	}
	if _, err := CompileSculpt(rdoc, 0); err != nil {
		t.Errorf("the suggested up %s does not compile: %v", m[1], err)
	}

	// More than 256 points, and more sub-segments than the sculpt may have.
	many := make([]scenesculpt.SculptTubePoint, scenesculpt.SculptTubeMaxPoints+1)
	for j := range many {
		many[j] = scenesculpt.SculptTubePoint{Pos: [3]float64{float64(j), 0, 0}, Radius: 0.1}
	}
	if _, err := CompileSculpt(&scenesculpt.SculptDoc{Version: 1, Primitives: []scenesculpt.SculptPrimitive{{Shape: "tube", Points: many}}}, 0); err == nil || !strings.Contains(err.Error(), "primitives[0].points: a tube needs 2 to 256 points") {
		t.Errorf("257 points: error %v", err)
	}
	var zigzag []scenesculpt.SculptTubePoint
	for j := range 256 {
		zigzag = append(zigzag, scenesculpt.SculptTubePoint{Pos: [3]float64{float64(j) * 0.1, float64(j%2) * 0.1, 0}, Radius: 0.01, Twist: float64(j%2) * 6})
	}
	doc := scenesculpt.SculptDoc{Version: 1}
	for range 4 {
		doc.Primitives = append(doc.Primitives, scenesculpt.SculptPrimitive{Shape: "tube", Points: zigzag})
	}
	var fe *scenesculpt.SculptFieldError
	if _, err := CompileSculpt(&doc, 0); !errors.As(err, &fe) || !strings.HasSuffix(fe.Field, ".points") || !strings.Contains(fe.Msg, "65536") {
		t.Errorf("too many sub-segments: error %v, want a field error on a tube's points naming the limit", err)
	}
}
