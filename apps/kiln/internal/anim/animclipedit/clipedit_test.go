package animclipedit

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestLoopVelocity(t *testing.T) {
	for _, end := range []float64{1, .95} {
		c := animcore.SampledClip{Times: animcore.FrameTimes(end, 10)}
		for _, at := range c.Times {
			x := float32(at)
			q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, 3+x).Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, x*x))
			if at >= .6 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
			}
			c.Frames = append(c.Frames, []math3d.Transform{{Pos: math3d.Vec3{X: x * x, Y: 1 + x}, Rot: q, Scale: math3d.Vec3{X: 1 + x, Y: 1, Z: 1}}})
		}
		p := RigPose{RestG: c.Frames[0]}
		before := c.Frames[5][0]
		_, _, travel := p.loop(c, .4, 0)
		n := len(c.Frames) - 1
		a, b, y, z := c.Frames[0][0], c.Frames[1][0], c.Frames[n-1][0], c.Frames[n][0]
		if before != c.Frames[5][0] || math.Abs(travel-end*end) > 1e-6 || math.Abs(float64(z.Pos.X)-travel) > 1e-6 || z.Pos.Y != a.Pos.Y || !z.Rot.ApproxEqual(a.Rot, 1e-6) {
			t.Fatalf("root travel or endpoint changed at %g: %+v", end, z)
		}
		ratio := float32((end - c.Times[n-1]) / c.Times[1])
		if !z.Pos.Sub(y.Pos).ApproxEqual(b.Pos.Sub(a.Pos).Scale(ratio), 1e-5) || !z.Scale.Sub(y.Scale).ApproxEqual(b.Scale.Sub(a.Scale).Scale(ratio), 1e-5) {
			t.Errorf("duration %g: unequal position or scale velocities at seam: %v %v", end, z.Pos.Sub(y.Pos), z.Scale.Sub(y.Scale))
		}
		step := math3d.QuatIdentity().Slerp(b.Rot.Mul(a.Rot.Inverse()), ratio)
		if !z.Rot.Mul(y.Rot.Inverse()).ApproxEqual(step, 1e-5) {
			t.Errorf("duration %g: angular velocity jumped", end)
		}
	}
}

func TestLoopMorphVelocity(t *testing.T) {
	ch := gltf.AnimationChannel{TargetNode: 0, Path: gltf.PathWeights, Stride: 2, Interpolation: gltf.InterpolationLinear, Times: []float32{0, 1}, Values: []float32{.4, 0, .9, 1}}
	doc := gltf.Document{Nodes: []gltf.Node{{Mesh: 0}}, Meshes: []gltf.Mesh{{Primitives: []gltf.Primitive{{Targets: make([]gltf.MorphTarget, 2)}}}}, Animations: []gltf.Animation{{Channels: []gltf.AnimationChannel{ch}}}}
	var out scenecore4.GLBNodeAnimation
	editMorphs(&out, &doc, 0, EditOptions{Op: EditLoop, Blend: .4}, EditReport{}, animcore.FrameTimes(1, 10), func(t float64) float64 { return t })
	v := out.Channels[0].Values
	if math.Abs(float64((v[20]-v[18])-(v[2]-v[0]))) > 1e-5 {
		t.Errorf("morph velocity jumped: %v", v)
	}
	for _, x := range v {
		if x < 0 || x > 1 {
			t.Errorf("overshot morph weights: %v", v)
		}
	}
}

func TestLoopVelocityLimits(t *testing.T) {
	for _, tc := range []struct{ duration, blend float64 }{{.04, .04}, {.2, .2}, {1, .05}, {1, .1}} {
		times := animcore.FrameTimes(tc.duration, 10)
		if tail, _ := loopTail(times, tc.blend); len(tail) > 0 {
			t.Errorf("unexpected correction for %v: %v", tc, tail)
		}
	}
	c := animcore.SampledClip{Times: animcore.FrameTimes(1, 10)}
	for i := range c.Times {
		s := float32(1)
		if i == 1 {
			s = 4
		}
		c.Frames = append(c.Frames, []math3d.Transform{{Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: s, Y: -s, Z: 1}}})
	}
	new(RigPose).loop(c, .5, -1)
	for i, f := range c.Frames {
		if f[0].Scale.X <= 0 || f[0].Scale.Y >= 0 {
			t.Errorf("frame %d changed handedness: %v", i, f[0].Scale)
		}
	}
}

func TestMirrorJointPartners(t *testing.T) {
	names := []string{"Hips", "LeftUpperArm", "RightUpperArm", "thigh.L", "thigh.R", "foot_l", "foot_r", "Spine", "Left Eye"}
	partner, pairs := MirrorJointPartners(names)
	want := []int{0, 2, 1, 4, 3, 6, 5, 7, 8}
	for j, p := range partner {
		if p != want[j] {
			t.Errorf("partner[%s] = %d, want %d", names[j], p, want[j])
		}
	}
	if len(pairs) != 3 || pairs[0] != (MirrorPair{Left: "LeftUpperArm", Right: "RightUpperArm"}) {
		t.Errorf("pairs = %v, want 3 starting with LeftUpperArm/RightUpperArm", pairs)
	}
}
