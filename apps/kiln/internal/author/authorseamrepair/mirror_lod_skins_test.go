package authorseamrepair

import (
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// coarseHalfBoxMesh is the -Z face of makeOpenHalfBoxMesh alone, a coarser level of it with two seam vertices and two at x == 1.
func coarseHalfBoxMesh() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: -0.5, Z: -0.5}, {X: 1, Y: -0.5, Z: -0.5}, {X: 1, Y: 0.5, Z: -0.5}, {X: 0, Y: 0.5, Z: -0.5}},
		Indices:   []uint32{0, 3, 2, 0, 2, 1},
	}
}

// seamSkin skins m like seamSkinnedHalfBoxBuilt: x == 0 half to left and half to spine, the rest to left alone.
func seamSkin(m render3d.Mesh) *scenemodel.PartSkin {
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
	return ps
}

// lodSkinnedHalfBoxBuilt is seamSkinnedHalfBoxBuilt with LOD levels as Build attaches them: level 0 shares the base part's mesh and skin object, and the two coarser levels share one skin object of their own.
func lodSkinnedHalfBoxBuilt() *scenemodel.Built {
	b := seamSkinnedHalfBoxBuilt("hand.L", "hand.R")
	p := &b.Drawables[0].Parts[0]
	coarse := coarseHalfBoxMesh()
	cs := seamSkin(coarse)
	p.LODs = []scenemodel.PartLOD{
		{Mesh: p.Mesh, Skin: p.Skin},
		{Mesh: coarse, Skin: cs},
		{Mesh: coarseHalfBoxMesh(), Skin: cs},
	}
	return b
}

// checkLevelBones requires skin to hold one influence per vertex of m, the x < 0 copies to follow joint 2 (hand.R), the x > 0 originals joint 1 (hand.L), and the seam vertices to keep [1 0 0 0].
func checkLevelBones(t *testing.T, level int, m render3d.Mesh, skin *scenemodel.PartSkin) {
	t.Helper()
	if skin == nil || len(skin.Joints) != len(m.Positions) || len(skin.Weights) != len(m.Positions) {
		t.Fatalf("level %d: skin does not match its %d vertices", level, len(m.Positions))
	}
	var neg, pos, seam int
	for i, v := range m.Positions {
		j := skin.Joints[i]
		switch {
		case v.X == 0:
			seam++
			if j != ([4]uint16{1, 0}) {
				t.Errorf("level %d seam vertex %d joints = %v, want [1 0 0 0]", level, i, j)
			}
		case v.X > 0:
			pos++
			if j[0] != 1 {
				t.Errorf("level %d kept vertex %d follows joint %d, want 1", level, i, j[0])
			}
		default:
			neg++
			if j[0] != 2 {
				t.Errorf("level %d mirrored vertex %d follows joint %d, want 2", level, i, j[0])
			}
		}
	}
	if neg == 0 || pos == 0 || seam == 0 {
		t.Fatalf("level %d vertices: %d mirrored, %d kept, %d on the seam; want some of each", level, neg, pos, seam)
	}
}

// lodRunners are the mirror operations that carry a part's LOD levels along.
var lodRunners = []struct {
	name string
	run  func(b *scenemodel.Built) (authormeshchair.MirrorBonesReport, error)
}{
	{"meshmirror", func(b *scenemodel.Built) (authormeshchair.MirrorBonesReport, error) {
		rep, err := authormeshchair.MirrorMeshBuilt(b, authormeshchair.DefaultMeshMirrorOptions())
		return rep.MirrorBonesReport, err
	}},
	{"meshsymmetry", func(b *scenemodel.Built) (authormeshchair.MirrorBonesReport, error) {
		rep, err := authormeshchair.SymmetrizeMeshBuilt(b, authormeshchair.DefaultMeshSymmetryOptions())
		return rep.MirrorBonesReport, err
	}},
}

func TestMirrorLODSkinsRebindEveryLevel(t *testing.T) {
	for _, r := range lodRunners {
		t.Run(r.name, func(t *testing.T) {
			b := lodSkinnedHalfBoxBuilt()
			want := seamSkinnedHalfBoxBuilt("hand.L", "hand.R")
			wrep, err := r.run(want)
			if err != nil {
				t.Fatal(err)
			}
			rep, err := r.run(b)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(rep, wrep) {
				t.Fatalf("report = %+v, want %+v as without LOD levels", rep, wrep)
			}
			p := b.Drawables[0].Parts[0]
			checkMirrorBones(t, b, 2)
			if !reflect.DeepEqual(p.Skin, want.Drawables[0].Parts[0].Skin) {
				t.Fatal("LOD levels changed the base part's skin")
			}
			if p.LODs[0].Skin != p.Skin {
				t.Fatal("level 0 no longer shares the base part's skin")
			}
			if !slices.Equal(p.LODs[0].Mesh.Positions, p.Mesh.Positions) {
				t.Fatal("level 0 geometry differs from the base part's")
			}
			for li, lod := range p.LODs {
				checkLevelBones(t, li, lod.Mesh, lod.Skin)
			}
			if !reflect.DeepEqual(p.LODs[1].Skin, p.LODs[2].Skin) {
				t.Fatal("the two levels that shared a skin were mirrored differently")
			}
		})
	}
}

func TestMirrorLODSkinsOffKeepsBones(t *testing.T) {
	b := lodSkinnedHalfBoxBuilt()
	opts := authormeshchair.DefaultMeshMirrorOptions()
	opts.Bones = authormeshchair.MirrorBonesOff
	if _, err := authormeshchair.MirrorMeshBuilt(b, opts); err != nil {
		t.Fatal(err)
	}
	for li, lod := range b.Drawables[0].Parts[0].LODs {
		if len(lod.Skin.Joints) != len(lod.Mesh.Positions) {
			t.Fatalf("level %d: %d influences for %d vertices", li, len(lod.Skin.Joints), len(lod.Mesh.Positions))
		}
		for i, j := range lod.Skin.Joints {
			if j[0] != 1 {
				t.Errorf("level %d vertex %d follows joint %d, want 1 with rebinding off", li, i, j[0])
			}
		}
	}
}

func TestMirrorLODRigidLevelsUnchanged(t *testing.T) {
	for _, r := range lodRunners {
		t.Run(r.name, func(t *testing.T) {
			b := lodSkinnedHalfBoxBuilt()
			d := b.Drawables[0]
			d.Skin, b.Skins = nil, nil
			p := &d.Parts[0]
			p.Skin = nil
			for li := range p.LODs {
				p.LODs[li].Skin = nil
			}
			// Each level mirrored as a lone rigid part is what the operations did before they mirrored LOD skins.
			want := make([]render3d.Mesh, len(p.LODs))
			for li, lod := range p.LODs {
				lb := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Object: "body", Node: d.Node, Parts: []scenemodel.Part{{Mesh: cloneMesh(lod.Mesh)}}}}}
				if _, err := r.run(lb); err != nil {
					t.Fatal(err)
				}
				want[li] = lb.Drawables[0].Parts[0].Mesh
			}
			if _, err := r.run(b); err != nil {
				t.Fatal(err)
			}
			for li, lod := range p.LODs {
				if lod.Skin != nil {
					t.Fatalf("rigid level %d gained a skin", li)
				}
				if !reflect.DeepEqual(lod.Mesh, want[li]) {
					t.Fatalf("rigid level %d mesh differs from mirroring it alone", li)
				}
			}
		})
	}
}

func cloneMesh(m render3d.Mesh) render3d.Mesh {
	m.Positions = slices.Clone(m.Positions)
	m.Normals = slices.Clone(m.Normals)
	m.UVs = slices.Clone(m.UVs)
	m.Indices = slices.Clone(m.Indices)
	return m
}
