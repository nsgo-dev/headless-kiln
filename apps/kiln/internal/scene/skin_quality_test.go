package scene

import (
	"fmt"
	"math"
	"testing"
)

// TestSideBySide holds which far-apart joints skin-weight-bleed lets share a vertex: neighbouring links of a ring of like-named chains under Hips, as kiln rig -chains skirt adds, but not the feet, which hang as far below Hips as the chains' tips and nearer each other than Hips, however many chains hang beside them.
func TestSideBySide(t *testing.T) {
	joints := []SkinJoint{{Name: "Hips", Parent: -1, RestPos: Vec{0, 0.95, 0}}}
	add := func(name string, parent int, pos Vec) int {
		joints = append(joints, SkinJoint{Name: name, Parent: parent, RestPos: pos})
		return len(joints) - 1
	}
	add("Spine", 0, Vec{0, 1.1, 0})
	foot := map[string]int{}
	for _, side := range []struct {
		name string
		x    float64
	}{{"Left", 0.09}, {"Right", -0.09}} {
		up := add(side.name+"UpperLeg", 0, Vec{side.x, 0.9, 0})
		low := add(side.name+"LowerLeg", up, Vec{side.x, 0.48, 0})
		foot[side.name] = add(side.name+"Foot", low, Vec{side.x, 0.09, 0})
	}
	link := map[[2]int]int{}
	for c := range 8 {
		a := float64(c) * math.Pi / 4
		parent := 0
		for q := range 3 {
			r := 0.15 + 0.1*float64(q)
			parent = add(fmt.Sprintf("Skirt%d_%d", c, q), parent, Vec{r * math.Sin(a), 0.95 - 0.12*float64(q), r * math.Cos(a)})
			link[[2]int{c, q}] = parent
		}
	}
	if got := jointHops(joints, foot["Left"], foot["Right"]); got != 6 {
		t.Fatalf("feet are %d bones apart, want 6", got)
	}
	for _, tc := range []struct {
		name string
		a, b int
		want bool
	}{
		{"feet", foot["Left"], foot["Right"], false},
		{"neighbouring skirt chains", link[[2]int{0, 2}], link[[2]int{1, 2}], true},
		{"skirt chain links a joint apart", link[[2]int{0, 1}], link[[2]int{1, 2}], true},
		{"opposite skirt chains", link[[2]int{0, 2}], link[[2]int{4, 2}], false},
		{"skirt chain and foot", link[[2]int{2, 2}], foot["Left"], false},
	} {
		if got := sideBySide(joints, tc.a, tc.b); got != tc.want {
			t.Errorf("%s: sideBySide = %v, want %v", tc.name, got, tc.want)
		}
	}
}
