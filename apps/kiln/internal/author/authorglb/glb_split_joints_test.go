package authorglb

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const jointSplitTestJoints = 8

// makeJointSplitBuilt returns a strip of jointSplitTestJoints segments up Y, skinned to a chain of as many joints, with normals, UVs, colors, tangents and one morph target. Row r weighs on joints r-1 and r, and carries a zero-weight influence on the last joint.
func makeJointSplitBuilt(t *testing.T) *scenemodel.Built {
	t.Helper()
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}
	body := scene3d.NewNode("body")
	body.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 0.5, Z: -1}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	body.SetParent(root, false)
	b.Objects["body"] = body

	skin := &scenemodel.Skin{Name: "rig"}
	parent := root
	for i := range jointSplitTestJoints {
		j := scene3d.NewNode(fmt.Sprintf("j%d", i))
		if i > 0 {
			j.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: 1}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
		}
		j.SetParent(parent, false)
		parent = j
		inv, _ := j.WorldMatrix().Inverse()
		skin.Joints = append(skin.Joints, j)
		skin.JointNodes = append(skin.JointNodes, i)
		skin.InverseBind = append(skin.InverseBind, inv.Mul(body.WorldMatrix()))
	}

	var m render3d.Mesh
	ps := &scenemodel.PartSkin{}
	var vcol []math3d.Vec4
	var delta []math3d.Vec3
	for r := 0; r <= jointSplitTestJoints; r++ {
		for c := range 2 {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(c), Y: float32(r)})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(c), Y: float32(r) / jointSplitTestJoints})
			m.Tangents = append(m.Tangents, math3d.Vec4{X: 1, W: 1})
			vcol = append(vcol, math3d.Vec4{X: float32(r) / jointSplitTestJoints, Y: float32(c), Z: 0.5, W: 1})
			delta = append(delta, math3d.Vec3{X: 0.01 * float32(r), Z: 0.02 * float32(c)})
			a, bj := max(r-1, 0), min(r, jointSplitTestJoints-1)
			ps.Joints = append(ps.Joints, [4]uint16{uint16(a), uint16(bj), jointSplitTestJoints - 1})
			if a == bj {
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 1})
			} else {
				ps.Weights = append(ps.Weights, math3d.Vec4{X: 0.4, Y: 0.6})
			}
		}
	}
	for r := range jointSplitTestJoints {
		v := uint32(2 * r)
		m.Indices = append(m.Indices, v, v+1, v+2, v+2, v+1, v+3)
	}
	m.LinearColors = vcol
	d := &scenemodel.Drawable{
		Node:   body,
		Object: "body",
		Skin:   skin,
		Parts:  []scenemodel.Part{{Mesh: m, VertexColors: vcol, MeshID: 1, MaterialID: 1, Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}, Skin: ps}},
	}
	if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "bulge", Positions: delta}}); err != nil {
		t.Fatal(err)
	}
	b.Drawables = []*scenemodel.Drawable{d}
	return b
}

func poseJointSplitBuilt(b *scenemodel.Built) {
	skin := b.Drawables[0].Skin
	for i, j := range skin.Joints {
		l := j.Local
		l.Rot = math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.15*float32(i+1))
		l.Pos.X += 0.05 * float32(i)
		j.SetLocal(l)
	}
}

type jointSplitCorner struct {
	rest, posed math3d.Vec3
	uv          math3d.Vec2
	color       math3d.Vec4
	delta       math3d.Vec3
}

// jointSplitTriangles returns every triangle of b keyed by its rest corners, rotated to start at its smallest corner so winding survives, with the world-space position each corner skins to under the current pose.
func jointSplitTriangles(t *testing.T, b *scenemodel.Built) map[string][3]jointSplitCorner {
	t.Helper()
	out := map[string][3]jointSplitCorner{}
	for _, d := range b.Drawables {
		jm := d.Skin.JointMatrices(nil, d.Node)
		world := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			morphs := d.MorphTargets(pi)
			idx := p.Mesh.Indices
			for tri := range len(idx) / 3 {
				var cs [3]jointSplitCorner
				for c := range 3 {
					v := idx[3*tri+c]
					sp, _ := render3d.SkinVertex(p.Mesh.Positions[v], p.Mesh.Normals[v], p.Skin.Joints[v], p.Skin.Weights[v], jm)
					cs[c] = jointSplitCorner{rest: p.Mesh.Positions[v], posed: world.TransformPoint(sp), uv: p.Mesh.UVs[v], color: p.VertexColors[v], delta: morphs[0].Positions[v]}
				}
				start := 0
				for c := 1; c < 3; c++ {
					if fmt.Sprint(cs[c].rest) < fmt.Sprint(cs[start].rest) {
						start = c
					}
				}
				cs = [3]jointSplitCorner{cs[start], cs[(start+1)%3], cs[(start+2)%3]}
				key := fmt.Sprint(cs[0].rest, cs[1].rest, cs[2].rest)
				if _, dup := out[key]; dup {
					t.Fatalf("triangle %s appears twice", key)
				}
				out[key] = cs
			}
		}
	}
	return out
}

func TestSplitGLBSkinsByJointsPreservesSkinning(t *testing.T) {
	const maxJoints = 3
	b := makeJointSplitBuilt(t)
	poseJointSplitBuilt(b)
	before := jointSplitTriangles(t, b)

	split, palettes, unbound, err := splitGLBSkinsByJoints(b, maxJoints)
	if err != nil {
		t.Fatal(err)
	}
	if split != 1 || palettes < 3 || len(b.Drawables) != palettes {
		t.Fatalf("split=%d palettes=%d drawables=%d, want 1 skin split into >=3 palettes, one drawable each", split, palettes, len(b.Drawables))
	}
	if len(unbound) != 0 {
		t.Fatalf("unbound joints %v, want every joint in some palette", unbound)
	}
	for _, d := range b.Drawables {
		if len(d.Skin.Joints) > maxJoints {
			t.Fatalf("%s skin has %d joints, want <= %d", d.Node.Name, len(d.Skin.Joints), maxJoints)
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			used := map[uint16]bool{}
			for v, js := range p.Skin.Joints {
				for s, j := range js {
					if int(j) >= len(d.Skin.Joints) {
						t.Fatalf("%s part %d vertex %d joint %d out of %d", d.Node.Name, pi, v, j, len(d.Skin.Joints))
					}
					if [4]float32{p.Skin.Weights[v].X, p.Skin.Weights[v].Y, p.Skin.Weights[v].Z, p.Skin.Weights[v].W}[s] != 0 {
						used[j] = true
					}
				}
			}
			if len(used) > maxJoints {
				t.Fatalf("%s part %d references %d joints, want <= %d", d.Node.Name, pi, len(used), maxJoints)
			}
			if len(p.Mesh.Tangents) != len(p.Mesh.Positions) || len(p.Mesh.LinearColors) != len(p.Mesh.Positions) || p.MaterialID != 1 {
				t.Fatalf("%s part %d lost tangents, colors or material", d.Node.Name, pi)
			}
		}
		if names := d.MorphTargetNames(); !slices.Equal(names, []string{"bulge"}) {
			t.Fatalf("%s morph targets %v, want [bulge]", d.Node.Name, names)
		}
		if d.Node.Parent() == nil || d.Node.Parent().Name != "root" {
			t.Fatalf("%s is not beside the source node", d.Node.Name)
		}
	}

	after := jointSplitTriangles(t, b)
	if len(after) != len(before) {
		t.Fatalf("triangles %d -> %d", len(before), len(after))
	}
	for key, want := range before {
		got, ok := after[key]
		if !ok {
			t.Fatalf("triangle %s missing after split", key)
		}
		for c := range 3 {
			g, w := got[c], want[c]
			dp := math.Sqrt(float64(authormeshchair.Vec3DistSq64(g.posed, w.posed)))
			if dp > 1e-5 || g.uv != w.uv || g.color != w.color || g.delta != w.delta {
				t.Fatalf("triangle %s corner %d: posed %v want %v (|d|=%g), uv %v/%v, color %v/%v, delta %v/%v", key, c, g.posed, w.posed, dp, g.uv, w.uv, g.color, w.color, g.delta, w.delta)
			}
		}
	}
}

func TestSplitGLBSkinsByJointsExportDeterministic(t *testing.T) {
	export := func() []byte {
		b := makeJointSplitBuilt(t)
		if _, err := OptimizeBuiltGLB(b, GLBOptOptions{MaxJoints: 3, CacheOpt: true, DedupVerts: true, StripDegen: true}); err != nil {
			t.Fatal(err)
		}
		out, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	a, c := export(), export()
	if !bytes.Equal(a, c) {
		t.Fatal("split export differs between runs")
	}
}

func TestSplitGLBSkinsByJointsLeavesFittingSkins(t *testing.T) {
	b := makeJointSplitBuilt(t)
	d := b.Drawables[0]
	skin, parts := d.Skin, d.Parts
	split, _, _, err := splitGLBSkinsByJoints(b, jointSplitTestJoints)
	if err != nil || split != 0 || len(b.Drawables) != 1 || b.Drawables[0].Skin != skin || &b.Drawables[0].Parts[0] != &parts[0] {
		t.Fatalf("split=%d err=%v: a skin within the limit must stay untouched", split, err)
	}
}

func TestSplitGLBSkinsByJointsNamesOversizedTriangle(t *testing.T) {
	b := makeJointSplitBuilt(t)
	_, _, _, err := splitGLBSkinsByJoints(b, 1)
	if err == nil || !strings.Contains(err.Error(), "triangle 0 weighs on 2 joints, more than -max-joints 1") {
		t.Fatalf("err = %v, want the first two-joint triangle named", err)
	}
}
