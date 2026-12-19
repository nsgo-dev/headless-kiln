package scenemask

import (
	"bytes"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// maskStripScene is a skinned strip of five quads over columns x = 0..5: columns 0-2 weigh fully on J0, column 3 splits 0.4 J0 and 0.6 J1, and columns 4-5 weigh fully on J2, a child of J1.
func maskStripScene(t *testing.T) *scenemodel.Built {
	t.Helper()
	var (
		pos     []math3d.Vec3
		joints  [][4]uint16
		weights []math3d.Vec4
		idx     []uint32
	)
	for i := range 6 {
		for y := range 2 {
			pos = append(pos, math3d.Vec3{X: float32(i), Y: float32(y)})
			switch {
			case i <= 2:
				joints = append(joints, [4]uint16{0, 0, 0, 0})
				weights = append(weights, math3d.Vec4{X: 1})
			case i == 3:
				joints = append(joints, [4]uint16{0, 1, 0, 0})
				weights = append(weights, math3d.Vec4{X: 0.4, Y: 0.6})
			default:
				joints = append(joints, [4]uint16{2, 0, 0, 0})
				weights = append(weights, math3d.Vec4{X: 1})
			}
		}
		if i > 0 {
			a, b, c, d := uint32(2*i-2), uint32(2*i-1), uint32(2*i), uint32(2*i+1)
			idx = append(idx, a, c, b, b, c, d)
		}
	}
	b := makeTestSkinnedScene([]string{"J0", "J1", "J2"}, pos, idx, joints, weights)
	sk := b.Skins[0]
	sk.Joints[2].Parent().RemoveChild(sk.Joints[2])
	if err := sk.Joints[1].AddChild(sk.Joints[2]); err != nil {
		t.Fatal(err)
	}
	return b
}

func maskTris(b *scenemodel.Built) int {
	n := 0
	for _, d := range b.Drawables {
		for _, p := range d.Parts {
			n += scenecore2.TriangleCount(p.Mesh)
		}
	}
	return n
}

func TestApplyMaskModifierModes(t *testing.T) {
	cases := []struct {
		name  string
		spec  MaskModifierSpec
		tris  int
		maxX  float32
		parts int
	}{
		{"bones", MaskModifierSpec{Bones: []string{"J0"}}, 6, 3, 1},
		{"group", MaskModifierSpec{Group: "joint:J0"}, 6, 3, 1},
		{"threshold", MaskModifierSpec{Bones: []string{"J0"}, Threshold: 0.5}, 4, 2, 1},
		{"invert", MaskModifierSpec{Bones: []string{"J0"}, Invert: true}, 2, 5, 1},
		{"children", MaskModifierSpec{Bones: []string{"J1"}, Children: true}, 4, 5, 1},
		{"no children", MaskModifierSpec{Bones: []string{"J1"}}, 0, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := maskStripScene(t)
			rep, err := ApplyMaskModifier(b, tc.spec)
			if err != nil {
				t.Fatal(err)
			}
			if got := maskTris(b); got != tc.tris || rep.TrianglesAfter != tc.tris || rep.TrianglesBefore != 10 {
				t.Fatalf("triangles %d, report %+v, want %d", got, rep, tc.tris)
			}
			d := b.Drawables[0]
			if len(d.Parts) != tc.parts {
				t.Fatalf("%d parts, want %d", len(d.Parts), tc.parts)
			}
			for _, p := range d.Parts {
				n := len(p.Mesh.Positions)
				if n != rep.VerticesAfter || len(p.Skin.Joints) != n || len(p.Skin.Weights) != n {
					t.Fatalf("%d vertices, report %d, skin %d/%d", n, rep.VerticesAfter, len(p.Skin.Joints), len(p.Skin.Weights))
				}
				used := make([]bool, n)
				for _, i := range p.Mesh.Indices {
					used[i] = true
				}
				var hi float32
				for v, u := range used {
					if !u {
						t.Fatalf("vertex %d is loose", v)
					}
					hi = max(hi, p.Mesh.Positions[v].X)
				}
				if hi != tc.maxX {
					t.Fatalf("largest kept x %v, want %v", hi, tc.maxX)
				}
			}
		})
	}
}

func TestApplyMaskModifierChildrenReportsBones(t *testing.T) {
	b := maskStripScene(t)
	rep, err := ApplyMaskModifier(b, MaskModifierSpec{Bones: []string{"J1"}, Children: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(rep.Bones, ",") != "J1,J2" || rep.Mode != "armature" {
		t.Fatalf("report %+v", rep)
	}
}

func TestApplyMaskModifierKeepsMorphDeltas(t *testing.T) {
	b := maskStripScene(t)
	d := b.Drawables[0]
	n := len(d.Parts[0].Mesh.Positions)
	delta := make([]math3d.Vec3, n)
	for v := range delta {
		delta[v] = math3d.Vec3{Z: float32(v)}
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "bulge", Positions: delta}}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMorphWeights([]float32{0.25}); err != nil {
		t.Fatal(err)
	}
	before := append([]math3d.Vec3(nil), d.Parts[0].Mesh.Positions...)
	if _, err := ApplyMaskModifier(b, MaskModifierSpec{Bones: []string{"J0"}, Invert: true}); err != nil {
		t.Fatal(err)
	}
	targets := d.MorphTargets(0)
	if len(targets) != 1 || targets[0].Name != "bulge" {
		t.Fatalf("targets %+v", targets)
	}
	if w := d.MorphWeights(); len(w) != 1 || w[0] != 0.25 {
		t.Fatalf("weights %v", w)
	}
	for v, p := range d.Parts[0].Mesh.Positions {
		old := -1
		for o, q := range before {
			if q == p {
				old = o
			}
		}
		if old < 0 || targets[0].Positions[v].Z != float32(old) {
			t.Fatalf("vertex %d at %v carries delta %v, want the delta of old vertex %d", v, p, targets[0].Positions[v], old)
		}
	}
}

func TestApplyMaskModifierDeterministic(t *testing.T) {
	export := func() []byte {
		b := maskStripScene(t)
		if _, err := ApplyMaskModifier(b, MaskModifierSpec{Bones: []string{"J1"}, Children: true}); err != nil {
			t.Fatal(err)
		}
		data, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(export(), export()) {
		t.Fatal("two runs exported different bytes")
	}
}

func TestApplyMaskModifierRefuses(t *testing.T) {
	for _, tc := range []struct {
		spec MaskModifierSpec
		want string
	}{
		{MaskModifierSpec{}, "set group"},
		{MaskModifierSpec{Group: "joint:J0", Bones: []string{"J0"}}, "exclusive"},
		{MaskModifierSpec{Group: "joint:J0", Children: true}, "children"},
		{MaskModifierSpec{Group: "group:head"}, "must be joint"},
		{MaskModifierSpec{Group: "joint:J0", Threshold: 1}, "threshold"},
		{MaskModifierSpec{Bones: []string{"J0", "Tail"}}, "Tail"},
		{MaskModifierSpec{Group: "joint:Tail"}, "Tail"},
	} {
		_, err := ApplyMaskModifier(maskStripScene(t), tc.spec)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%+v: error %v, want %q", tc.spec, err, tc.want)
		}
	}
}
