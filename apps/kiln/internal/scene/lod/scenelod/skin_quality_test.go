package scenelod

import (
	"fmt"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
)

// TestSideBySide holds which far-apart joints skin-weight-bleed lets share a vertex: neighbouring links of a ring of like-named chains under Hips, as kiln rig -chains skirt adds, including the two either side of a chain the ring leaves out, and of a ring of three hair chains under Head, a lock standing up between two of them; but not the feet, which hang as far below Hips as the chains' tips and nearer each other than Hips, however many chains hang beside them, nor chains with another between them or more than 90 degrees apart.
func TestSideBySide(t *testing.T) {
	joints := []scenecore5.SkinJoint{{Name: "Hips", Parent: -1, RestPos: scenecore2.Vec{0, 0.95, 0}}}
	add := func(name string, parent int, pos scenecore2.Vec) int {
		joints = append(joints, scenecore5.SkinJoint{Name: name, Parent: parent, RestPos: pos})
		return len(joints) - 1
	}
	add("Spine", 0, scenecore2.Vec{0, 1.1, 0})
	foot := map[string]int{}
	for _, side := range []struct {
		name string
		x    float64
	}{{"Left", 0.09}, {"Right", -0.09}} {
		up := add(side.name+"UpperLeg", 0, scenecore2.Vec{side.x, 0.9, 0})
		low := add(side.name+"LowerLeg", up, scenecore2.Vec{side.x, 0.48, 0})
		foot[side.name] = add(side.name+"Foot", low, scenecore2.Vec{side.x, 0.09, 0})
	}
	head := add("Head", 1, scenecore2.Vec{0, 1.43, 0})
	// ring adds chains of name under parent at rest position at, one per sector of sectors, 3 links each, and returns its links by sector and link.
	ring := func(name string, parent int, at scenecore2.Vec, sectors []int, step float64) map[[2]int]int {
		link := map[[2]int]int{}
		for _, c := range sectors {
			a := float64(c) * step
			p := parent
			for q := range 3 {
				r := 0.15 + 0.1*float64(q)
				p = add(fmt.Sprintf("%s%d_%d", name, c, q), p, scenecore2.Vec{at[0] + r*math.Sin(a), at[1] - 0.12*float64(q), at[2] + r*math.Cos(a)})
				link[[2]int{c, q}] = p
			}
		}
		return link
	}
	link := ring("Skirt", 0, scenecore2.Vec{0, 0.95, 0}, []int{0, 1, 2, 3, 4, 5, 6, 7}, math.Pi/4)
	// A ring of coat tails with sectors 1 and 4 to 6 left out, under Spine.
	tail := ring("Tail", 1, scenecore2.Vec{0, 1.1, 0}, []int{0, 2, 3, 7}, math.Pi/4)
	// Hair at the back only: the left back, back and right back sectors.
	hair := ring("Hair", head, scenecore2.Vec{0, 1.43, 0}, []int{3, 4, 5}, math.Pi/4)
	// A lock standing up out of the hair between the left back and back chains, as kiln rig's Hair9 does.
	lock := head
	for q := range 3 {
		a := 3.5 * math.Pi / 4
		lock = add(fmt.Sprintf("Hair9_%d", q), lock, scenecore2.Vec{0.12 * math.Sin(a), 1.5 + 0.05*float64(q), 0.12 * math.Cos(a)})
	}
	if got := JointHops(joints, foot["Left"], foot["Right"]); got != 6 {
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
		{"skirt chains with one between", link[[2]int{1, 2}], link[[2]int{3, 2}], false},
		{"tail chains either side of a missing one", tail[[2]int{0, 2}], tail[[2]int{2, 2}], true},
		{"neighbouring tail chains", tail[[2]int{2, 1}], tail[[2]int{3, 1}], true},
		{"tail chains across the front", tail[[2]int{7, 2}], tail[[2]int{0, 2}], true},
		{"tail chains across a wide gap", tail[[2]int{3, 2}], tail[[2]int{7, 2}], false},
		{"neighbouring hair chains", hair[[2]int{3, 2}], hair[[2]int{4, 2}], true},
		{"hair chains either side of a standing lock", hair[[2]int{3, 0}], hair[[2]int{4, 1}], true},
		{"hair chains either side of the back", hair[[2]int{3, 2}], hair[[2]int{5, 2}], false},
	} {
		if got := SideBySide(joints, tc.a, tc.b); got != tc.want {
			t.Errorf("%s: sideBySide = %v, want %v", tc.name, got, tc.want)
		}
	}
}
