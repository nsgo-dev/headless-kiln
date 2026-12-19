package sceneboids

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

// archObjects is a three-piece arch, a top slab with two leg children, dropped over a passive block that fits between its legs.
const archObjects = `      - id: arch
        "y": 1.45
        scaleX: 3
        scaleY: 0.5
        mesh: box
        children:
          - id: legL
            "x": -0.33333334
            "y": -1.5
            scaleX: 0.33333334
            scaleY: 2
            mesh: box
          - id: legR
            "x": 0.33333334
            "y": -1.5
            scaleX: 0.33333334
            scaleY: 2
            mesh: box
      - id: block
        "y": 0.3
        scaleX: 0.6
        scaleY: 0.6
        scaleZ: 0.6
        mesh: box
`

func TestRigidCompoundArchStraddlesWhatItsHullWouldRestOn(t *testing.T) {
	bakeArch := func(shape string) *RigidBodyBake {
		t.Helper()
		opts := rigidOpts(48)
		opts.Ground = true
		opts.Rules = []RigidBodyRule{{Match: "arch", Shape: shape}, {Match: "block", Type: RigidBodyPassive, Shape: RigidShapeBox}}
		bake, err := BakeRigidBodies(loadRigidScene(t, archObjects), opts)
		if err != nil {
			t.Fatal(err)
		}
		return bake
	}
	compound := bakeArch(RigidShapeCompound)
	arch := compound.Bodies[0]
	if arch.Name != "arch" || arch.Shape != RigidShapeCompound || arch.Pieces != 3 {
		t.Fatalf("want arch as a three-piece compound, got %+v", arch)
	}
	// The legs reach the ground on either side of the block, so the slab ends 0.2 m lower, level and centred.
	if y := arch.End[1]; math.Abs(y-1.25) > 0.03 || math.Abs(arch.End[0]) > 0.03 {
		t.Fatalf("compound arch ends at %v, want its legs on the ground at y 1.25", arch.End)
	}
	if !reflect.DeepEqual(compound, bakeArch(RigidShapeCompound)) {
		t.Fatal("two compound bakes differ")
	}
	// One hull around the whole arch fills the space between the legs and lands on the block instead.
	if y := bakeArch(RigidShapeConvex).Bodies[0].End[1]; y < 1.5 {
		t.Fatalf("convex arch ends at y %v, want it held up by the block", y)
	}
}

func TestRigidCollectionsLetBodiesPassThroughEachOther(t *testing.T) {
	objects := `      - id: shelf
        "y": 1
        scaleX: 2
        scaleY: 0.2
        scaleZ: 2
        mesh: box
      - id: crate
        "y": 2
        mesh: box
      - id: ghost
        "x": 0.2
        "y": 4
        mesh: box
`
	spec, err := ParseRigidBodySpec([]byte("bodies:\n  - match: shelf\n    type: passive\n  - match: ghost\n    collections: [2]\n"))
	if err != nil {
		t.Fatal(err)
	}
	opts := rigidOpts(72)
	opts.Ground = true
	opts.Rules = spec.Bodies
	bake, err := BakeRigidBodies(loadRigidScene(t, objects), opts)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]RigidBodyReport{}
	for _, b := range bake.Bodies {
		by[b.Name] = b
	}
	// The crate shares collection 1 with the shelf and rests on it; the ghost, alone in collection 2, falls through the shelf and the crate to the ground, which collides with every collection.
	if y := by["crate"].End[1]; math.Abs(y-1.6) > 0.03 {
		t.Fatalf("crate ends at y %v, want 1.6 on the shelf", y)
	}
	if g := by["ghost"]; math.Abs(g.End[1]-0.5) > 0.03 || !reflect.DeepEqual(g.Collections, []int{2}) {
		t.Fatalf("ghost ends at %v in %v, want y 0.5 on the ground in collection 2", g.End, g.Collections)
	}
	if by["crate"].Collections != nil {
		t.Fatalf("a body in collection 1 alone reports no collections, got %v", by["crate"].Collections)
	}

	// Sharing any one collection is enough to collide.
	opts.Defaults.Collections = []int{1, 3}
	opts.Rules[1].Collections = []int{2, 3}
	bake, err = BakeRigidBodies(loadRigidScene(t, objects), opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bake.Bodies {
		if b.Name == "ghost" && b.End[1] < 2.2 {
			t.Fatalf("ghost sharing collection 3 with the crate ends at y %v, want it on top of the crate", b.End[1])
		}
	}

	for _, bad := range []string{
		"bodies:\n  - match: ghost\n    collections: [0]\n",
		"bodies:\n  - match: ghost\n    collections: [21]\n",
		"bodies:\n  - match: ghost\n    collections: []\n",
	} {
		if _, err := ParseRigidBodySpec([]byte(bad)); err == nil || !strings.Contains(err.Error(), "collection") {
			t.Fatalf("want a collections error for %q, got %v", bad, err)
		}
	}
}
