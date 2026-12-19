package animrootmotion

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func rmBakeChannel(t *testing.T, doc *gltf.Document, node string, path gltf.TargetPath) *gltf.AnimationChannel {
	t.Helper()
	for i := range doc.Animations[0].Channels {
		ch := &doc.Animations[0].Channels[i]
		if doc.Nodes[ch.TargetNode].Name == node && ch.Path == path {
			return ch
		}
	}
	t.Fatalf("missing %s %s channel", node, path)
	return nil
}

// Stripping a walk in place and baking its velocity back must reproduce the source hips keys.
func TestRootMotionBakeRoundTrip(t *testing.T) {
	src := buildRootMotionTestGLB(t, "Hips", false, true, 1.5, 3.0, 0.12, 0, 1.0, 11)
	inplace, m0, err := ProcessGLBRootMotion(src, RootMotionExtOptions{Mode: RootMotionExtInPlace, LockXZ: true})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(m0)
	if strings.Contains(string(raw), `"bake`) {
		t.Fatalf("in-place manifest must not carry bake fields: %s", raw)
	}
	baked, m, err := ProcessGLBRootMotion(inplace, RootMotionExtOptions{Mode: RootMotionExtBake, BakeVelocity: [3]float64{1.5, 0, 3}})
	if err != nil {
		t.Fatal(err)
	}
	if m.BakedBone != "Hips" || m.BakedDisplacement == nil || math.Abs(m.BakedDisplacement[0]-1.5) > 1e-4 || math.Abs(m.BakedDisplacement[2]-3) > 1e-4 {
		t.Fatalf("unexpected bake manifest: bone=%q disp=%v", m.BakedBone, m.BakedDisplacement)
	}
	want, err := gltf.Load(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := gltf.Load(baked, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		node string
		path gltf.TargetPath
	}{{"Hips", gltf.PathTranslation}, {"Hips", gltf.PathRotation}, {"Spine", gltf.PathRotation}} {
		w, g := rmBakeChannel(t, want, c.node, c.path), rmBakeChannel(t, got, c.node, c.path)
		if len(w.Values) != len(g.Values) {
			t.Fatalf("%s %s: %d values, want %d", c.node, c.path, len(g.Values), len(w.Values))
		}
		for i := range w.Values {
			if math.Abs(float64(g.Values[i]-w.Values[i])) > 1e-4 {
				t.Fatalf("%s %s value %d = %g, want %g", c.node, c.path, i, g.Values[i], w.Values[i])
			}
		}
	}
}

// A turning bake moves the Root ancestor along the integrated arc and leaves the hips keys alone.
func TestRootMotionBakeYawOntoRoot(t *testing.T) {
	src := buildRootMotionTestGLB(t, "Hips", true, true, 0, 0, 0.12, 0, 1.0, 11)
	baked, m, err := ProcessGLBRootMotion(src, RootMotionExtOptions{Mode: RootMotionExtBake, BakeVelocity: [3]float64{0, 0, 1}, BakeYawRateDegPerSec: 90})
	if err != nil {
		t.Fatal(err)
	}
	r := 2 / math.Pi // 1 m/s at 90 deg/s turns on a circle of radius 2/pi.
	if m.BakedBone != "Root" || math.Abs(m.BakedDisplacement[0]-r) > 1e-4 || math.Abs(m.BakedDisplacement[2]-r) > 1e-4 {
		t.Fatalf("unexpected bake manifest: bone=%q disp=%v", m.BakedBone, m.BakedDisplacement)
	}
	got, err := gltf.Load(baked, nil)
	if err != nil {
		t.Fatal(err)
	}
	pos := rmBakeChannel(t, got, "Root", gltf.PathTranslation)
	rot := rmBakeChannel(t, got, "Root", gltf.PathRotation)
	for k, tk := range pos.Times {
		th := math.Pi / 2 * float64(tk)
		wx, wz := r*(1-math.Cos(th)), r*math.Sin(th)
		if math.Abs(float64(pos.Values[k*3])-wx) > 1e-4 || math.Abs(float64(pos.Values[k*3+1])) > 1e-4 || math.Abs(float64(pos.Values[k*3+2])-wz) > 1e-4 {
			t.Fatalf("frame %d: Root at (%g, %g, %g), want (%g, 0, %g)", k, pos.Values[k*3], pos.Values[k*3+1], pos.Values[k*3+2], wx, wz)
		}
		if yaw := ExtractYaw(animbvh.ReadQuat(rot.Values, k)); math.Abs(yaw-th) > 1e-4 {
			t.Fatalf("frame %d: Root yaw %g rad, want %g", k, yaw, th)
		}
	}
	want, err := gltf.Load(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	w, g := rmBakeChannel(t, want, "Hips", gltf.PathTranslation), rmBakeChannel(t, got, "Hips", gltf.PathTranslation)
	for i := range w.Values {
		if math.Abs(float64(g.Values[i]-w.Values[i])) > 1e-4 {
			t.Fatalf("Hips translation value %d = %g, want %g", i, g.Values[i], w.Values[i])
		}
	}
}

func TestRootMotionBakeRejectsNonFinite(t *testing.T) {
	src := buildRootMotionTestGLB(t, "Hips", false, true, 0, 0, 0, 0, 1.0, 5)
	if _, _, err := ProcessGLBRootMotion(src, RootMotionExtOptions{Mode: RootMotionExtBake, BakeYawRateDegPerSec: math.Inf(1)}); err == nil {
		t.Fatal("want error for infinite yaw rate")
	}
}
