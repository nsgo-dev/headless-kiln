package sceneparams

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenehand"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const handArm = `version: 1
resolution: 64
mirror: x
primitives:
- {name: torso, shape: ellipsoid, pos: [0, 1, 0], radii: [.15, .2, .1]}
- {name: arm, shape: capsule, a: [.14, 1.1, 0], b: [.5, 1.1, 0], radius: .03}
`

func TestSculptHand(t *testing.T) {
	f := compileSculptYAML(t, handArm+"- {shape: hand, a: [.49, 1.1, 0], b: [.66, 1.1, 0]}\n")
	hand := primNamed(t, f, "hand")
	if hand.Group < 0 || !f.Groups[hand.Group].Separate {
		t.Fatal("the hand is no surface of its own")
	}
	if g := f.Groups[hand.Group]; g.Hand == nil || *g.Hand <= 0 {
		t.Error("a bare hand does not run over into the arm")
	}
	joints := scenehand.Joints(f.Prims, f.Groups[hand.Group].Members)
	sides := map[bool]int{}
	for _, j := range joints {
		sides[j.At.X > 0]++
	}
	if sides[true] < 8 || sides[true] != sides[false] {
		t.Errorf("the hands bend at %d places on one side and %d on the other", sides[true], sides[false])
	}
	g := compileSculptYAML(t, handArm+"- {name: mitt, shape: hand, style: mitten, a: [.49, 1.1, 0], b: [.66, 1.1, 0]}\n")
	if h := g.Groups[primNamed(t, g, "mitt").Group].Hand; h == nil || *h != 0 {
		t.Error("a mitten runs over into the arm it is pulled over")
	}
}

// TestSculptHandReflected reads the field of a hand sampled on one side and reflected: it is the same on both, so the maps baked for the reflection find the hand there and not the arm.
func TestSculptHandReflected(t *testing.T) {
	f := compileSculptYAML(t, handArm+"- {shape: hand, a: [.49, 1.1, 0], b: [.66, 1.1, 0]}\n")
	in := 0
	for i := range f.Shells {
		sh := &f.Shells[i]
		if sh.Mirror != 0 {
			t.Fatalf("shell %d is reflected across axis %d, want x", i, sh.Mirror)
		}
		for x := .5; x < .67; x += .01 {
			for y := 1.06; y < 1.14; y += .01 {
				for z := -.05; z < .05; z += .01 {
					d, r := sh.Field.SdfOf(nil, x, y, z), sh.Field.SdfOf(nil, -x, y, z)
					if math.Abs(d-r) > 1e-9 {
						t.Fatalf("the hand is %g from (%g, %g, %g) and its reflection %g", d, x, y, z, r)
					}
					if d < 0 {
						in++
					}
				}
			}
		}
	}
	if in < 50 {
		t.Errorf("only %d of the points are in the hand", in)
	}
}

func TestSculptHandErrors(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"- {shape: hand, style: claw, a: [.49, 1.1, 0], b: [.66, 1.1, 0]}", "claw"},
		{"- {shape: hand, a: [.49, 1.1, 0], b: [.49, 1.1, 0]}", "fingertips"},
		{"- {shape: hand, up: [1, 0, 0], a: [.49, 1.1, 0], b: [.66, 1.1, 0]}", "up"},
		{"- {shape: hand, a: [.49, 1.1, 0], b: [.66, 1.1, 0], hand: {curl: 2}}", "curl"},
		{"- {shape: hand, a: [.49, 1.1, 0], b: [.66, 1.1, 0], hand: {broad: 3}}", "broad"},
		{"- {shape: hand, a: [.49, 1.1, 0], b: [.66, 1.1, 0], hand: {side: up}}", "side"},
		{"- {shape: hand, op: subtract, a: [.49, 1.1, 0], b: [.66, 1.1, 0]}", "op"},
		{"- {shape: hand, pos: [0, 1, 0], a: [.49, 1.1, 0], b: [.66, 1.1, 0]}", "pos"},
		{"- {shape: sphere, radius: .1, hand: {curl: 1}}", "only a hand"},
	} {
		if err := compileSculptErr(t, handArm+c.line+"\n"); !strings.Contains(err, c.want) {
			t.Errorf("%s: %v", c.line, err)
		}
	}
}

// TestSculptHandBroad makes a hand wider for its length and no longer.
func TestSculptHandBroad(t *testing.T) {
	size := func(extra string) (long, wide float64) {
		f := compileSculptYAML(t, handArm+"- {shape: hand, a: [.49, 1.1, 0], b: [.66, 1.1, 0]"+extra+"}\n")
		for i := range f.Prims {
			if lo, hi := scenesculpt.PrimBounds(&f.Prims[i]); f.Names[f.Srcs[i]] == "hand" {
				long, wide = max(long, hi[0]), max(wide, hi[2], -lo[2])
			}
		}
		return long, wide
	}
	l0, w0 := size("")
	l1, w1 := size(", hand: {broad: 1.5}")
	if math.Abs(l1-l0) > .01 || w1 < 1.3*w0 {
		t.Errorf("broad: 1.5 reaches %g and is %g wide, from %g and %g", l1, w1, l0, w0)
	}
}
