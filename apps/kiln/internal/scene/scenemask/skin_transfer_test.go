package scenemask

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	armSegments = 8
	armLength   = 2.0
)

// tubeMesh is an open tube along +Y of the given radius with rings every step metres, its vertices indexed ring*armSegments+segment and radial normals.
func tubeMesh(radius, step float64) render3d.Mesh {
	rings := int(math.Round(armLength/step)) + 1
	var m render3d.Mesh
	for r := range rings {
		y := float32(float64(r) * step)
		for s := range armSegments {
			a := 2 * math.Pi * float64(s) / armSegments
			c, sn := float32(math.Cos(a)), float32(math.Sin(a))
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(radius) * c, Y: y, Z: float32(radius) * sn})
			m.Normals = append(m.Normals, math3d.Vec3{X: c, Z: sn})
		}
	}
	for r := range rings - 1 {
		for s := range armSegments {
			a, b := uint32(r*armSegments+s), uint32(r*armSegments+(s+1)%armSegments)
			c, d := a+armSegments, b+armSegments
			m.Indices = append(m.Indices, a, c, b, b, c, d)
		}
	}
	return m
}

// armWeight is the body's share of the lower joint at height y: rigid upper arm below 0.75, a linear elbow blend to 1.25, rigid forearm above.
func armWeight(y float32) float32 {
	return float32(min(max((float64(y)-0.75)/0.5, 0), 1))
}

// skinnedArm builds a two-joint arm, upper at the origin and lower at y=1, skinning a tube of radius 0.2 with rings every 0.25 m, its inverse bind matrices the inverses of the joints' bind world matrices.
func skinnedArm() (*scenemodel.Built, *scene3d.Node) {
	layer := scene3d.NewNode("main")
	root := scene3d.NewNode("body")
	_ = layer.AddChild(root)
	upper := scene3d.NewNode("upper")
	_ = root.AddChild(upper)
	lower := scene3d.NewNode("lower")
	lower.SetPosition(math3d.Vec3{Y: 1})
	_ = upper.AddChild(lower)
	joints := []*scene3d.Node{upper, lower}
	ibms := make([]math3d.Mat4, len(joints))
	for i, j := range joints {
		ibms[i], _ = j.WorldMatrix().Inverse()
	}
	skin := &scenemodel.Skin{Name: "arm", Joints: joints, InverseBind: ibms}
	meshNode := scene3d.NewNode("arm")
	_ = root.AddChild(meshNode)
	m := tubeMesh(0.2, 0.25)
	ps := &scenemodel.PartSkin{}
	for _, p := range m.Positions {
		w := armWeight(p.Y)
		switch {
		case w <= 0:
			ps.Joints, ps.Weights = append(ps.Joints, [4]uint16{0}), append(ps.Weights, math3d.Vec4{X: 1})
		case w >= 1:
			ps.Joints, ps.Weights = append(ps.Joints, [4]uint16{1}), append(ps.Weights, math3d.Vec4{X: 1})
		default:
			ps.Joints, ps.Weights = append(ps.Joints, [4]uint16{0, 1}), append(ps.Weights, math3d.Vec4{X: 1 - w, Y: w})
		}
	}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"body": root},
		Drawables: []*scenemodel.Drawable{{
			Object: "body", Node: meshNode, Skin: skin,
			Parts: []scenemodel.Part{{MeshID: 1, MaterialID: 1, Mesh: m, Skin: ps}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}
	return b, lower
}

// shell builds an unskinned tube of the given radius and ring step around the arm.
func shell(radius, step float64) *scenemodel.Built {
	return makeTestBuilt("sleeve", tubeMesh(radius, step), nil)
}

// skinnedPositions poses every vertex of d's first part with linear blend skinning from its joints' current world matrices.
func skinnedPositions(d *scenemodel.Drawable) []math3d.Vec3 {
	p := &d.Parts[0]
	jm := scenecore2.SkinRestJointMatrices(d.Skin)
	out := make([]math3d.Vec3, len(p.Mesh.Positions))
	for v, pos := range p.Mesh.Positions {
		out[v] = scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
	}
	return out
}

// lowerShare is the weight vertex v of ps gives joint 1.
func lowerShare(ps *scenemodel.PartSkin, v int) float64 {
	w := ps.Weights[v]
	ws := [4]float32{w.X, w.Y, w.Z, w.W}
	s := 0.0
	for k := range 4 {
		if ps.Joints[v][k] == 1 {
			s += float64(ws[k])
		}
	}
	return s
}

func TestTransferSkinWeightsShellFollowsArm(t *testing.T) {
	for _, mapping := range []scenelod.SkinMapping{scenelod.SkinMapNearestFace, scenelod.SkinMapNearest, scenelod.SkinMapProjected} {
		t.Run(string(mapping), func(t *testing.T) {
			body, lower := skinnedArm()
			out, rep, err := sceneface.TransferSkinWeights(body, shell(0.25, 0.25), scenelod.TransferWeightsOptions{Mapping: mapping})
			if err != nil {
				t.Fatalf("TransferSkinWeights: %v", err)
			}
			n := len(body.Drawables[0].Parts[0].Mesh.Positions)
			if rep.Transferred != n || rep.Unmatched != 0 || math.Abs(rep.MaxDistance-0.05) > 1e-5 {
				t.Fatalf("report = %+v, want %d transferred, none unmatched, max distance 0.05", rep, n)
			}
			bodyD, shellD := body.Drawables[0], out.Drawables[0]
			if shellD.Skin != bodyD.Skin {
				t.Fatal("shell is not bound to the body's skin")
			}
			for v := range n {
				if got, want := lowerShare(shellD.Parts[0].Skin, v), lowerShare(bodyD.Parts[0].Skin, v); math.Abs(got-want) > 1e-4 {
					t.Fatalf("v%d lower weight = %g, want the body's %g", v, got, want)
				}
			}

			lower.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/3))
			bodyPos, shellPos := skinnedPositions(bodyD), skinnedPositions(shellD)
			jm := scenecore2.SkinRestJointMatrices(bodyD.Skin)
			for v := range n {
				bm := scenecore2.BlendRestMatrix(bodyD.Parts[0].Skin.Joints[v], bodyD.Parts[0].Skin.Weights[v], jm)
				rest := shell(0.25, 0.25).Drawables[0].Parts[0].Mesh.Positions[v]
				if d := shellPos[v].Sub(bm.TransformPoint(rest)).Len(); d > 1e-5 {
					t.Fatalf("posed v%d is %g from where the body's blend puts it", v, d)
				}
				if d := shellPos[v].Sub(bodyPos[v]).Len(); d < 0.04 || d > 0.06 {
					t.Fatalf("posed v%d is %g from the body, want about the 0.05 offset", v, d)
				}
			}
			if tip := shellPos[n-1]; tip.X > -0.5 {
				t.Fatalf("posed sleeve tip %v did not swing with the forearm", tip)
			}
		})
	}
}

func TestTransferSkinWeightsLimitsAndNormalizes(t *testing.T) {
	// Each corner carries two joints, so the face centre sees six.
	src := makeTestSkinnedScene(
		[]string{"a", "b", "c", "d", "e", "f"},
		[]math3d.Vec3{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
		[]uint32{0, 1, 2},
		[][4]uint16{{0, 1}, {2, 3}, {4, 5}},
		[]math3d.Vec4{{X: 0.6, Y: 0.4}, {X: 0.55, Y: 0.45}, {X: 0.5, Y: 0.5}},
	)
	dst := makeTestBuilt("patch", render3d.Mesh{Positions: []math3d.Vec3{{X: 1.0 / 3, Y: 1.0 / 3, Z: 0.01}}}, nil)
	out, rep, err := sceneface.TransferSkinWeights(src, dst, scenelod.TransferWeightsOptions{})
	if err != nil {
		t.Fatalf("TransferSkinWeights: %v", err)
	}
	ps := out.Drawables[0].Parts[0].Skin
	if rep.MaxInfluences != 4 {
		t.Fatalf("max influences = %d, want 4", rep.MaxInfluences)
	}
	if s := weightSum(ps.Weights[0]); s != 1 {
		t.Fatalf("weights %v sum to %g, want 1", ps.Weights[0], s)
	}
}

func TestTransferSkinWeightsCutoffReportsUnmatched(t *testing.T) {
	body, _ := skinnedArm()
	sleeve := tubeMesh(0.25, 0.25)
	base := uint32(len(sleeve.Positions))
	sleeve.Positions = append(sleeve.Positions, math3d.Vec3{X: 5}, math3d.Vec3{X: 6}, math3d.Vec3{X: 5, Y: 1})
	sleeve.Normals = append(sleeve.Normals, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1})
	sleeve.Indices = append(sleeve.Indices, base, base+1, base+2)
	for _, mapping := range []scenelod.SkinMapping{scenelod.SkinMapNearestFace, scenelod.SkinMapNearest, scenelod.SkinMapProjected} {
		_, rep, err := sceneface.TransferSkinWeights(body, makeTestBuilt("sleeve", scenecore2.CloneMesh(sleeve), nil), scenelod.TransferWeightsOptions{Mapping: mapping, Cutoff: 0.1})
		if err != nil {
			t.Fatalf("%s: %v", mapping, err)
		}
		if rep.Unmatched != 3 || rep.FallbackVertices != 3 || math.Abs(rep.MaxDistance-0.05) > 1e-5 {
			t.Errorf("%s: report = %+v, want 3 unmatched with fallback and max distance 0.05", mapping, rep)
		}
	}
}

func TestTransferSkinWeightsKeepsTargetWeights(t *testing.T) {
	body, _ := skinnedArm()
	// A target already bound wholly to a joint named like the body's forearm.
	m := tubeMesh(0.25, 0.25)
	n := len(m.Positions)
	ps := &scenemodel.PartSkin{Joints: make([][4]uint16, n), Weights: make([]math3d.Vec4, n)}
	for v := range n {
		ps.Weights[v] = math3d.Vec4{X: 1}
	}
	dst := makeTestSkinnedScene([]string{"lower"}, m.Positions, m.Indices, ps.Joints, ps.Weights)
	out, _, err := sceneface.TransferSkinWeights(body, dst, scenelod.TransferWeightsOptions{Keep: 0.5})
	if err != nil {
		t.Fatalf("TransferSkinWeights: %v", err)
	}
	got := out.Drawables[0].Parts[0].Skin
	// The bottom ring is wholly upper arm on the body, so half its weight stays on the target's forearm.
	if w := lowerShare(got, 0); math.Abs(w-0.5) > 1e-4 {
		t.Fatalf("bottom ring lower weight = %g, want 0.5", w)
	}
	if w := lowerShare(got, n-1); math.Abs(w-1) > 1e-4 {
		t.Fatalf("top ring lower weight = %g, want 1", w)
	}
}

// maxWeightJump is the largest change of the lower joint's weight across an edge of the first part of out.
func maxWeightJump(out *scenemodel.Built) float64 {
	p := &out.Drawables[0].Parts[0]
	jump := 0.0
	for t := 0; t+2 < len(p.Mesh.Indices); t += 3 {
		for k := range 3 {
			a, b := int(p.Mesh.Indices[t+k]), int(p.Mesh.Indices[t+(k+1)%3])
			jump = max(jump, math.Abs(lowerShare(p.Skin, a)-lowerShare(p.Skin, b)))
		}
	}
	return jump
}

func TestTransferSkinWeightsSmoothingEvensSeams(t *testing.T) {
	body, _ := skinnedArm()
	raw, _, err := sceneface.TransferSkinWeights(body, shell(0.25, 0.05), scenelod.TransferWeightsOptions{Mapping: scenelod.SkinMapNearest})
	if err != nil {
		t.Fatalf("TransferSkinWeights: %v", err)
	}
	body, _ = skinnedArm()
	smoothed, rep, err := sceneface.TransferSkinWeights(body, shell(0.25, 0.05), scenelod.TransferWeightsOptions{Mapping: scenelod.SkinMapNearest, Smooth: 6})
	if err != nil {
		t.Fatalf("TransferSkinWeights smooth: %v", err)
	}
	if rep.SmoothIterations != 6 || rep.Smoothed == 0 {
		t.Fatalf("report = %+v, want 6 smoothing passes", rep)
	}
	before, after := maxWeightJump(raw), maxWeightJump(smoothed)
	if after >= before*0.75 {
		t.Fatalf("largest weight jump %g after smoothing, want well under %g", after, before)
	}
	for v, w := range smoothed.Drawables[0].Parts[0].Skin.Weights {
		if s := weightSum(w); math.Abs(float64(s)-1) > 1e-6 {
			t.Fatalf("v%d weights sum to %g", v, s)
		}
	}
}

func TestTransferSkinWeightsDeterministic(t *testing.T) {
	run := func() *scenemodel.Part {
		body, _ := skinnedArm()
		out, _, err := sceneface.TransferSkinWeights(body, shell(0.25, 0.05), scenelod.TransferWeightsOptions{Mapping: scenelod.SkinMapProjected, Smooth: 3})
		if err != nil {
			t.Fatalf("TransferSkinWeights: %v", err)
		}
		return &out.Drawables[0].Parts[0]
	}
	a, b := run(), run()
	for v := range a.Mesh.Positions {
		if a.Mesh.Positions[v] != b.Mesh.Positions[v] || a.Skin.Joints[v] != b.Skin.Joints[v] || a.Skin.Weights[v] != b.Skin.Weights[v] {
			t.Fatalf("v%d differs between runs", v)
		}
	}
}
