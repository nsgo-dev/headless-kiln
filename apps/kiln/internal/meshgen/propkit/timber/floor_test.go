package timber

import (
	"math"
	"reflect"
	"testing"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// TestFloorBoards checks that the boards of a floor fill it without lying on each other, that they are as wide and as long as asked and that no end lines up with one in the row beside it.
func TestFloorBoards(t *testing.T) {
	build := func(seed int64) [][4]float64 {
		m, err := Floor(&Options{Style: "oak", Seed: seed, Rand: NewRand(seed)})
		if err != nil {
			t.Fatal(err)
		}
		b, err := m.Built("floor")
		if err != nil {
			t.Fatal(err)
		}
		mesh := b.Drawables[0].Parts[0].Mesh
		// The tops are the only faces that look straight up, two triangles each.
		var tops [][4]float64
		for i := 0; i < len(mesh.Indices); i += 3 {
			box := [4]float64{math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)}
			up := true
			for _, v := range mesh.Indices[i : i+3] {
				p := mesh.Positions[v]
				up = up && p.Y > 0.0179
				box = [4]float64{min(box[0], float64(p.X)), max(box[1], float64(p.X)), min(box[2], float64(p.Z)), max(box[3], float64(p.Z))}
			}
			if up && (len(tops) == 0 || tops[len(tops)-1] != box) {
				tops = append(tops, box)
			}
		}
		return tops
	}
	tops := build(1)
	area := 0.0
	for i, a := range tops {
		l, w := a[1]-a[0], a[3]-a[2]
		area += l * w
		if l > 1.5 || l < 0.2 || w < 0.13 || w > 0.15 {
			t.Errorf("a board of %.3f by %.3f m", l, w)
		}
		for _, b := range tops[:i] {
			if min(a[1], b[1]) > max(a[0], b[0]) && min(a[3], b[3]) > max(a[2], b[2]) {
				t.Errorf("boards %v and %v overlap", a, b)
			}
			if next := math.Abs(a[2]-b[2]) < 0.2 && a[2] != b[2]; next && a[1] < 1.9 && math.Abs(a[1]-b[1]) < 0.08 {
				t.Errorf("two boards side by side end at %.3f and %.3f", a[1], b[1])
			}
		}
	}
	if area < 12*0.96 || area > 12 {
		t.Errorf("the boards cover %.2f m2 of 12", area)
	}
	if !reflect.DeepEqual(tops, build(1)) {
		t.Error("two floors of one seed differ")
	}
	if reflect.DeepEqual(tops, build(2)) {
		t.Error("another seed lays the same floor")
	}
}
