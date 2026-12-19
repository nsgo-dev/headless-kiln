package scenevertex

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// TestTransformRigKeepsSkinAndClips turns, scales and moves the test rig, with a clip on its root node, and checks every skinned vertex follows the same similarity at rest and at clip times.
func TestTransformRigKeepsSkinAndClips(t *testing.T) {
	glb := addTestWalkClip(t, makeTestPoseRigGLB(t, 0.2, false))
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	root := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Parent < 0 && n.Name == "char" })
	if root < 0 {
		t.Fatal("root node char not found")
	}
	// A drift clip on the root itself exercises composing the rigid part onto root keys.
	r0, r1 := math3d.QuatIdentity(), scenelod.EulerXYZDegToQuat([3]float64{10, 50, 0})
	glb, _, err = scenecore6.AppendGLBAnimations(glb, []scenecore4.GLBNodeAnimation{{
		Name:  "drift",
		Times: []float32{0, 1},
		Channels: []scenecore2.GLBNodeChannel{
			{Node: root, Path: "translation", Values: []float32{0, 0, 0, 1, 0.2, -0.5}},
			{Node: root, Path: "rotation", Values: []float32{r0.X, r0.Y, r0.Z, r0.W, r1.X, r1.Y, r1.Z, r1.W}},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	const s = 0.01
	half := 0.5 * 70 * math.Pi / 180
	q := [4]float64{0, math.Sin(half), 0, math.Cos(half)}
	shift := [3]float64{0.3, -0.02, 1.5}
	out, _, err := scenecore8.TransformRig(glb, scenecore3.RigTransform{Scale: s, Rotation: q, Shift: shift})
	if err != nil {
		t.Fatalf("TransformRig: %v", err)
	}
	rot := math3d.Quat{Y: float32(q[1]), W: float32(q[3])}
	want := func(p math3d.Vec3) math3d.Vec3 {
		r := rot.RotateVec3(p).Scale(s)
		return math3d.Vec3{X: r.X + float32(shift[0]), Y: r.Y + float32(shift[1]), Z: r.Z + float32(shift[2])}
	}
	for _, tc := range []struct {
		clip string
		at   float32
	}{{"", 0}, {"walk", 0.25}, {"walk", 0.5}, {"walk", 0.8}, {"wave", 0.6}, {"drift", 0.4}, {"drift", 1}} {
		before, _ := evalClip(t, glb, tc.clip, tc.at)
		after, _ := evalClip(t, out, tc.clip, tc.at)
		if len(before) == 0 || len(before) != len(after) {
			t.Fatalf("%s@%g: %d vs %d skinned vertices", tc.clip, tc.at, len(before), len(after))
		}
		worst := 0.0
		for i := range before {
			worst = math.Max(worst, float64(want(before[i]).Sub(after[i]).Len()))
		}
		if worst > 1e-4*s {
			t.Errorf("%s@%g: skinned vertices off by %g", tc.clip, tc.at, worst)
		}
	}
}
