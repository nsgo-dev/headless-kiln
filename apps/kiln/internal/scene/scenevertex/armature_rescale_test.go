package scenevertex

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// evalClip returns every skinned vertex and every named node's world matrix of glb with clip sampled at t, or at rest when clip is empty.
func evalClip(t *testing.T, glb []byte, clip string, at float32) ([]math3d.Vec3, map[string]math3d.Mat4) {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	local := make([]math3d.Mat4, len(doc.Nodes))
	trs := make([]math3d.Transform, len(doc.Nodes))
	for i, n := range doc.Nodes {
		trs[i] = math3d.Transform{Pos: n.Translation, Rot: n.Rotation, Scale: n.Scale}
		local[i] = n.LocalMatrix
	}
	if clip != "" {
		ai := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == clip })
		if ai < 0 {
			t.Fatalf("clip %q not found", clip)
		}
		for _, s := range doc.Animations[ai].Sample(at) {
			switch s.Path {
			case gltf.PathTranslation:
				trs[s.Node].Pos = s.Translation
			case gltf.PathRotation:
				trs[s.Node].Rot = s.Rotation
			case gltf.PathScale:
				trs[s.Node].Scale = s.Scale
			default:
				continue
			}
			local[s.Node] = trs[s.Node].ToMat4()
		}
	}
	world := make([]math3d.Mat4, len(doc.Nodes))
	done := make([]bool, len(doc.Nodes))
	var resolve func(int) math3d.Mat4
	resolve = func(i int) math3d.Mat4 {
		if !done[i] {
			world[i] = local[i]
			if p := doc.Nodes[i].Parent; p >= 0 {
				world[i] = resolve(p).Mul(local[i])
			}
			done[i] = true
		}
		return world[i]
	}
	named := map[string]math3d.Mat4{}
	for i, n := range doc.Nodes {
		if n.Name != "" {
			named[n.Name] = resolve(i)
		}
	}
	var verts []math3d.Vec3
	for _, n := range doc.Nodes {
		if n.Mesh < 0 || n.Skin < 0 {
			continue
		}
		sk := doc.Skins[n.Skin]
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for v, pos := range p.Positions {
				var acc math3d.Vec3
				w := p.Weights0[v]
				for c, wc := range [4]float32{w.X, w.Y, w.Z, w.W} {
					if wc != 0 {
						k := p.Joints0[v][c]
						acc = acc.Add(resolve(sk.Joints[k]).Mul(sk.InverseBindMatrices[k]).TransformPoint(pos).Scale(wc))
					}
				}
				verts = append(verts, acc)
			}
		}
	}
	return verts, named
}

// addTestWalkClip appends a "walk" clip translating Hips and bending LeftLowerArm, so rescale has translation keys to fix.
func addTestWalkClip(t *testing.T, glb []byte) []byte {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	idx := func(name string) int {
		i := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == name })
		if i < 0 {
			t.Fatalf("node %s not found", name)
		}
		return i
	}
	q0, q1 := math3d.QuatIdentity(), scenelod.EulerXYZDegToQuat([3]float64{0, 40, 70})
	out, _, err := scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{
		Name:  "walk",
		Times: []float32{0, 0.5, 1},
		Channels: []scenecore2.GLBNodeChannel{
			{Node: idx("Hips"), Path: "translation", Values: []float32{0, 1, 0, 0.3, 1.1, 0.2, 0.6, 1, 0.4}},
			{Node: idx("LeftLowerArm"), Path: "rotation", Values: []float32{q0.X, q0.Y, q0.Z, q0.W, q1.X, q1.Y, q1.Z, q1.W, q0.X, q0.Y, q0.Z, q0.W}},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func maxDist(a, b []math3d.Vec3, scaleA float32) float64 {
	d := 0.0
	for i := range a {
		d = math.Max(d, float64(a[i].Scale(scaleA).Sub(b[i]).Len()))
	}
	return d
}

func TestRescaleRigKeepsSkinAndClips(t *testing.T) {
	glb := addTestWalkClip(t, makeTestPoseRigGLB(t, 0.2, false))
	const s = 0.01
	out, rep, err := scenecore8.RescaleRig(glb, scenecore1.RescaleRigOptions{Scale: s})
	if err != nil {
		t.Fatalf("RescaleRig: %v", err)
	}
	if rep.Skins != 1 || rep.TranslationChannels != 1 || rep.PositionAccessors != 1 {
		t.Fatalf("unexpected report %+v", rep)
	}
	for _, tc := range []struct {
		clip string
		at   float32
	}{{"", 0}, {"walk", 0.25}, {"walk", 0.5}, {"walk", 0.8}, {"wave", 0.6}} {
		before, jb := evalClip(t, glb, tc.clip, tc.at)
		after, ja := evalClip(t, out, tc.clip, tc.at)
		if len(before) == 0 || len(before) != len(after) {
			t.Fatalf("%s@%g: %d vs %d skinned vertices", tc.clip, tc.at, len(before), len(after))
		}
		// Positions are compared at the scaled size, so 1e-4 of the original rig is 1e-6 here.
		if d := maxDist(before, after, s); d > 1e-4*s {
			t.Errorf("%s@%g: skinned vertices off by %g after rescale", tc.clip, tc.at, d)
		}
		for name, m := range jb {
			p := m.TransformPoint(math3d.Vec3{}).Scale(s)
			q := ja[name].TransformPoint(math3d.Vec3{})
			if float64(p.Sub(q).Len()) > 1e-4*s {
				t.Errorf("%s@%g: joint %s at %v, want %v", tc.clip, tc.at, name, q, p)
			}
		}
	}

	// Scaling back restores the original deformation.
	back, _, err := scenecore8.RescaleRig(out, scenecore1.RescaleRigOptions{Scale: 1 / s})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := evalClip(t, glb, "walk", 0.4)
	b, _ := evalClip(t, back, "walk", 0.4)
	if d := maxDist(a, b, 1); d > 1e-4 {
		t.Errorf("round trip off by %g", d)
	}

	for _, bad := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, _, err := scenecore8.RescaleRig(glb, scenecore1.RescaleRigOptions{Scale: bad}); err == nil {
			t.Errorf("scale %g: want error", bad)
		}
	}
}

func TestPoseBakeRestKeepsClips(t *testing.T) {
	glb := makeTestPoseRigGLB(t, 0.2, false)
	pose, err := scenelod.UnmarshalPoseYAML([]byte("version: 1\nname: a\nbones:\n  LeftUpperArm:\n    rotation: [0, 0, 45]\n  LeftLowerArm:\n    rotation: [0, 30, 0]\n"))
	if err != nil {
		t.Fatal(err)
	}
	out, rep, err := ApplyPose(glb, pose, scenelod.PoseApplyOptions{Blend: 1, BakeRest: true})
	if err != nil {
		t.Fatalf("ApplyPose: %v", err)
	}
	if !slices.Equal(rep.KeptClips, []string{"wave"}) || rep.DroppedChannels != 0 {
		t.Fatalf("unexpected report %+v", rep)
	}
	// wave keys only LeftUpperArm rotation, so LeftLowerArm's moved rotation needs a hold key.
	if rep.HeldChannels != 1 {
		t.Errorf("held channels = %d, want 1", rep.HeldChannels)
	}
	for _, at := range []float32{0, 0.3, 0.7, 1} {
		before, jb := evalClip(t, glb, "wave", at)
		after, ja := evalClip(t, out, "wave", at)
		if len(before) != len(after) {
			t.Fatalf("t=%g: %d vs %d vertices", at, len(before), len(after))
		}
		if d := maxDist(before, after, 1); d > 1e-4 {
			t.Errorf("t=%g: skinned vertices off by %g after bake-rest", at, d)
		}
		for name, m := range jb {
			if _, ok := ja[name]; !ok {
				continue
			}
			for k := range m {
				if math.Abs(float64(m[k]-ja[name][k])) > 1e-4 {
					t.Errorf("t=%g: joint %s world matrix differs: %v vs %v", at, name, m, ja[name])
					break
				}
			}
		}
	}
}
