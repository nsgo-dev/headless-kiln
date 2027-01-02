package sceneparams

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestCrystalsOnABody grows crystals on a rock: they get a group and a material of their own, keep to their stretch of it, off the post that stands there, and the clump beside the middle has a reflection.
func TestCrystalsOnABody(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
mirror: x
primitives:
- {name: rock, shape: ellipsoid, pos: [0, .1, 0], radii: [.3, .1, .2]}
- {name: post, shape: capsule, a: [0, .1, 0], b: [0, .6, 0], radius: .04}
- {name: all, shape: crystals, on: rock, length: .1}
- {name: clump, shape: crystals, on: rock, length: .06, pos: [.2, .17, 0], radius: .06}
`)
	all, clump := primNamed(t, f, "all"), primNamed(t, f, "clump")
	if all.MirrorAxis != "" || clump.MirrorAxis != "x" {
		t.Errorf("mirrored across %q and %q, want the cover whole and the clump mirrored", all.MirrorAxis, clump.MirrorAxis)
	}
	if k := f.Materials[all.Mat].Look; k == nil || k.Kind.Name != "crystal" {
		t.Errorf("the crystals are made of %v", k)
	}
	pos, _, _ := all.Lay.(*sceneplume.Plumage).Mesh()
	for _, p := range pos {
		if p[1] < 0 {
			t.Fatalf("a crystal reaches under the rock, to %.3f", p[1])
		}
	}
	lo, hi := clump.Lay.Bounds()
	if lo[0] < .08 || hi[0] > .34 {
		t.Errorf("the clump reaches from %.2f to %.2f", lo[0], hi[0])
	}
}

// TestCrystalsFollowTheirBody grows a clump over the elbow of an arm: every crystal moves as one stiff piece, with the bones of the arm where it stands.
func TestCrystalsFollowTheirBody(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
groups: [{name: arm}]
bones: [{name: Upper, head: [0, .5, 0], tail: [.4, .5, 0]}, {name: Lower, head: [.4, .5, 0], tail: [.8, .5, 0], parent: Upper}]
primitives:
- {name: upper, group: arm, shape: capsule, a: [0, .5, 0], b: [.4, .5, 0], radius: .08, bone: Upper}
- {name: lower, group: arm, shape: capsule, a: [.4, .5, 0], b: [.8, .5, 0], radius: .08, bone: Lower}
- {name: spikes, shape: crystals, on: arm, length: .15, pos: [.4, .58, 0], radius: .2}
`)
	np, nb := len(f.Prims), len(f.Bones)
	s := &scenesculpt.SculptWeightScratch{Prim: make([]float64, np), Mirrored: make([]bool, np), Bone: make([]float64, nb), Env: make([]float64, nb), Dists: make([]float64, nb)}
	lay := primNamed(t, f, "spikes").Lay
	type bound struct {
		joints  [4]uint16
		weights math3d.Vec4
	}
	near := f.NewKeeps(scenesculpt.BlendBones, f.SkinBlend).Cursor()
	tag := int32(1)
	for f.Vanes(tag) == nil {
		tag++
	}
	stands := map[[3]float64]bound{}
	pos, _, _ := lay.(*sceneplume.Plumage).Mesh()
	for _, p := range pos {
		root := lay.Ground(p)
		shell, keep := near.At(tag, p[0], p[1], p[2])
		j, w := shell.BoneWeightsOf(keep, p[0], p[1], p[2], s)
		b, ok := stands[root]
		if !ok {
			stands[root] = bound{j, w}
			for a, want := range map[uint16]bool{0: root[0] < .3, 1: root[0] > .5} {
				if want && (j[0] != a || w.X < .95) {
					t.Errorf("the crystal at x = %.2f moves with %v %v, want bone %d", root[0], j, w, a)
				}
			}
			continue
		}
		if b != (bound{j, w}) {
			t.Fatalf("the crystal at %v bends: %v and %v %v", root, b, j, w)
		}
	}
	if len(stands) < 30 {
		t.Errorf("only %d crystals", len(stands))
	}
}

func TestCrystalsRefuse(t *testing.T) {
	for _, c := range []struct{ keys, want string }{
		{"length: .1", "on"},
		{"on: rock", "length"},
		{"on: rock, length: .1, radius: .1", "measured"},
		{"on: rock, length: .1, radii: [.1, .1, .1]", "radii"},
		{"on: rock, length: .1, op: subtract", "op"},
	} {
		err := compileSculptErr(t, `version: 1
primitives:
- {name: rock, shape: sphere, pos: [0, .1, 0], radius: .1}
- {shape: crystals, `+c.keys+`}
`)
		if !strings.Contains(err, c.want) {
			t.Errorf("%s: %q, want an error about %s", c.keys, err, c.want)
		}
	}
}
