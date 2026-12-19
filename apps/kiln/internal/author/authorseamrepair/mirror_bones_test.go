package authorseamrepair

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// seamSkinnedHalfBoxBuilt skins the open half box x in [0, 1] with joints spine, left and right: the x == 1 vertices to left alone and the x == 0 seam vertices half to left and half to spine, so a rebound seam copy would show.
func seamSkinnedHalfBoxBuilt(left, right string) *scenemodel.Built {
	m := makeOpenHalfBoxMesh()
	ps := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		if p.X == 0 {
			ps.Joints = append(ps.Joints, [4]uint16{1, 0})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 0.5, Y: 0.5})
		} else {
			ps.Joints = append(ps.Joints, [4]uint16{1})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
		}
	}
	joints := []*scene3d.Node{scene3d.NewNode("spine"), scene3d.NewNode(left), scene3d.NewNode(right)}
	skin := &scenemodel.Skin{Name: "body", Joints: joints, InverseBind: make([]math3d.Mat4, len(joints))}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{
			Object: "body", Node: scene3d.NewNode("body"), Skin: skin,
			Parts: []scenemodel.Part{{Mesh: m, Skin: ps}},
		}},
		Skins: []*scenemodel.Skin{skin},
	}
}

// mirrorBonesRunners mirrors a seam-skinned half box across X with each of the four mirror operations, keeping the +x half.
var mirrorBonesRunners = []struct {
	name string
	run  func(b *scenemodel.Built, bones authormeshchair.MirrorBones) (authormeshchair.MirrorBonesReport, error)
}{
	{"mirror", func(b *scenemodel.Built, bones authormeshchair.MirrorBones) (authormeshchair.MirrorBonesReport, error) {
		rep, err := MirrorBuilt(b, authormeshchair.MirrorOptions{Axis: authormeshchair.MirrorAxisX, Side: authormeshchair.MirrorSidePositive, WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon, Bones: bones})
		return rep.MirrorBonesReport, err
	}},
	{"symmetrize", func(b *scenemodel.Built, bones authormeshchair.MirrorBones) (authormeshchair.MirrorBonesReport, error) {
		opts := authormeshchair.DefaultSymmetrizeOptions()
		opts.Bones = bones
		rep, err := authormeshchair.SymmetrizeBuilt(b, opts)
		return rep.MirrorBonesReport, err
	}},
	{"meshsymmetry", func(b *scenemodel.Built, bones authormeshchair.MirrorBones) (authormeshchair.MirrorBonesReport, error) {
		opts := authormeshchair.DefaultMeshSymmetryOptions()
		opts.Bones = bones
		rep, err := authormeshchair.SymmetrizeMeshBuilt(b, opts)
		return rep.MirrorBonesReport, err
	}},
	{"meshmirror", func(b *scenemodel.Built, bones authormeshchair.MirrorBones) (authormeshchair.MirrorBonesReport, error) {
		opts := authormeshchair.DefaultMeshMirrorOptions()
		opts.Bones = bones
		rep, err := authormeshchair.MirrorMeshBuilt(b, opts)
		return rep.MirrorBonesReport, err
	}},
}

// checkMirrorBones requires each vertex of b's part to follow wantNeg on the -x side, joint 1 on the +x side, and the seam vertices to keep their joints.
func checkMirrorBones(t *testing.T, b *scenemodel.Built, wantNeg uint16) {
	t.Helper()
	p := b.Drawables[0].Parts[0]
	if p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) || len(p.Skin.Weights) != len(p.Mesh.Positions) {
		t.Fatal("the mirrored part lost its skin or its skin no longer matches its vertices")
	}
	var neg, pos, seam int
	for i, v := range p.Mesh.Positions {
		j := p.Skin.Joints[i]
		switch {
		case v.X == 0:
			seam++
			if j != ([4]uint16{1, 0}) {
				t.Errorf("seam vertex %d at %v joints = %v, want its own [1 0 0 0]", i, v, j)
			}
		case v.X > 0:
			pos++
			if j[0] != 1 {
				t.Errorf("kept vertex %d at %v follows joint %d, want 1", i, v, j[0])
			}
		default:
			neg++
			if j[0] != wantNeg {
				t.Errorf("mirrored vertex %d at %v follows joint %d, want %d", i, v, j[0], wantNeg)
			}
		}
	}
	if neg == 0 || pos == 0 || seam == 0 {
		t.Fatalf("vertices: %d mirrored, %d kept, %d on the seam; want some of each", neg, pos, seam)
	}
}

func TestMirrorBonesDefaultRebindsMirroredHalf(t *testing.T) {
	for _, r := range mirrorBonesRunners {
		t.Run(r.name, func(t *testing.T) {
			b := seamSkinnedHalfBoxBuilt("hand.L", "hand.R")
			rep, err := r.run(b, authormeshchair.MirrorBonesAuto)
			if err != nil {
				t.Fatal(err)
			}
			if !rep.MirrorGroups || rep.SkinnedParts != 1 || rep.BonePairs != 1 || rep.RemappedVertices == 0 || len(rep.UnpairedSkins) != 0 {
				t.Fatalf("report = %+v, want the mirrored half rebound through 1 pair", rep)
			}
			checkMirrorBones(t, b, 2)
			if b.Drawables[0].Parts[0].Mesh.Positions[0].X < 0 {
				t.Fatal("the kept half moved")
			}

			off := seamSkinnedHalfBoxBuilt("hand.L", "hand.R")
			orep, err := r.run(off, authormeshchair.MirrorBonesOff)
			if err != nil {
				t.Fatal(err)
			}
			if orep.MirrorGroups || orep.RemappedVertices != 0 || orep.SkinnedParts != 1 {
				t.Fatalf("MirrorBonesOff report = %+v, want no rebinding", orep)
			}
			checkMirrorBones(t, off, 1)
			bp, op := b.Drawables[0].Parts[0], off.Drawables[0].Parts[0]
			if !slices.Equal(bp.Mesh.Positions, op.Mesh.Positions) || !slices.Equal(bp.Mesh.Indices, op.Mesh.Indices) || !slices.Equal(bp.Skin.Weights, op.Skin.Weights) {
				t.Fatal("rebinding changed geometry or weights; it must only change joints")
			}
		})
	}
}

func TestMirrorBonesWarnsWithoutPairs(t *testing.T) {
	for _, r := range mirrorBonesRunners {
		t.Run(r.name, func(t *testing.T) {
			b := seamSkinnedHalfBoxBuilt("armA", "armB")
			rep, err := r.run(b, authormeshchair.MirrorBonesAuto)
			if err != nil {
				t.Fatal(err)
			}
			if rep.BonePairs != 0 || rep.RemappedVertices != 0 || !slices.Equal(rep.UnpairedSkins, []string{"body"}) {
				t.Fatalf("report = %+v, want skin body unpaired and nothing rebound", rep)
			}
			checkMirrorBones(t, b, 1)

			if rep, _ := r.run(seamSkinnedHalfBoxBuilt("armA", "armB"), authormeshchair.MirrorBonesOff); len(rep.UnpairedSkins) != 0 {
				t.Fatalf("MirrorBonesOff report = %+v, want no warning", rep)
			}
		})
	}
}

func TestMirrorBonesRigidReportEmpty(t *testing.T) {
	for _, r := range mirrorBonesRunners {
		t.Run(r.name, func(t *testing.T) {
			b := seamSkinnedHalfBoxBuilt("hand.L", "hand.R")
			b.Drawables[0].Parts[0].Skin = nil
			b.Drawables[0].Skin = nil
			rep, err := r.run(b, authormeshchair.MirrorBonesAuto)
			if err != nil {
				t.Fatal(err)
			}
			if rep.MirrorGroups || rep.SkinnedParts != 0 || rep.BonePairs != 0 || rep.RemappedVertices != 0 || rep.UnpairedSkins != nil {
				t.Fatalf("rigid report = %+v, want empty", rep)
			}
		})
	}
}

// TestMirrorBonesAxisParity mirrors across Y with kiln mirror and across X then Z with kiln meshmirror: only a copy reflected an odd number of times across a rebinding axis changes side.
func TestMirrorBonesAxisParity(t *testing.T) {
	b := seamSkinnedHalfBoxBuilt("hand.L", "hand.R")
	rep, err := MirrorBuilt(b, authormeshchair.MirrorOptions{Axis: authormeshchair.MirrorAxisY, Side: authormeshchair.MirrorSidePositive, WeldEpsilon: authormeshchair.DefaultMirrorWeldEpsilon})
	if err != nil {
		t.Fatal(err)
	}
	if rep.MirrorGroups || rep.RemappedVertices != 0 || len(rep.UnpairedSkins) != 0 || rep.SkinnedParts != 1 {
		t.Fatalf("Y mirror report = %+v, want no rebinding by default", rep)
	}
	for i, j := range b.Drawables[0].Parts[0].Skin.Joints {
		if j[0] != 1 {
			t.Fatalf("Y-mirrored vertex %d follows joint %d, want the original 1", i, j[0])
		}
	}

	n := len(makeOpenHalfBoxMesh().Positions)
	for _, tc := range []struct {
		axes  string
		bones authormeshchair.MirrorBones
		// want is the first joint of every vertex in each quarter of the output: the original, its first-axis copy, the second-axis copy of the original and the copy of both.
		want [4]uint16
		// wantSeam is the same for the x == 0 vertices, whose copies across X keep their joints; MirrorBonesOn also rebinds them across Z, which they do not lie on.
		wantSeam [4]uint16
	}{
		{"xz", authormeshchair.MirrorBonesAuto, [4]uint16{1, 2, 1, 2}, [4]uint16{1, 1, 1, 1}},
		{"zx", authormeshchair.MirrorBonesAuto, [4]uint16{1, 1, 2, 2}, [4]uint16{1, 1, 1, 1}},
		{"xz", authormeshchair.MirrorBonesOn, [4]uint16{1, 2, 2, 1}, [4]uint16{1, 1, 2, 2}},
		{"xz", authormeshchair.MirrorBonesOff, [4]uint16{1, 1, 1, 1}, [4]uint16{1, 1, 1, 1}},
	} {
		b := seamSkinnedHalfBoxBuilt("hand.L", "hand.R")
		opts := authormeshchair.DefaultMeshMirrorOptions()
		opts.Axes, opts.Bones = tc.axes, tc.bones
		if _, err := authormeshchair.MirrorMeshBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		p := b.Drawables[0].Parts[0]
		if len(p.Skin.Joints) != 4*n {
			t.Fatalf("%s: %d skinned vertices, want %d", tc.axes, len(p.Skin.Joints), 4*n)
		}
		for i, j := range p.Skin.Joints {
			q := i / n
			want := tc.want[q]
			if p.Mesh.Positions[i].X == 0 {
				want = tc.wantSeam[q]
			}
			if j[0] != want {
				t.Errorf("axes %s bones %d: vertex %d (quarter %d) at %v follows joint %d, want %d", tc.axes, tc.bones, i, q, p.Mesh.Positions[i], j[0], want)
			}
		}
	}
}
