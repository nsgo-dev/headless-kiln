package animconstraints

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const nlaModeEps = 1e-4

// makeNLAModesDoc turns makeNLATestDoc's base Spine to a constant 25 deg about X, so it does not commute with the overlay's Y turn, and gives the overlay Spine translation keys (0, 0.2, 0) -> (0.1, 0.3, 0) and scale keys (1, 1, 1) -> (2, 0.5, 1) over 0.5 s. Spine rests at (0, 0.2, 0) with identity rotation and unit scale.
func makeNLAModesDoc(t *testing.T) *gltf.Document {
	t.Helper()
	doc := makeNLATestDoc(t)
	q := baseSpineRot()
	for i, ch := range doc.Animations[0].Channels {
		if ch.TargetNode == 1 && ch.Path == gltf.PathRotation {
			doc.Animations[0].Channels[i].Values = []float32{q.X, q.Y, q.Z, q.W, q.X, q.Y, q.Z, q.W}
		}
	}
	over := &doc.Animations[1]
	over.Channels = append(over.Channels,
		gltf.AnimationChannel{TargetNode: 1, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: []float32{0, 0.5}, Values: []float32{0, 0.2, 0, 0.1, 0.3, 0}, Stride: 3},
		gltf.AnimationChannel{TargetNode: 1, Path: gltf.PathScale, Interpolation: gltf.InterpolationLinear, Times: []float32{0, 0.5}, Values: []float32{1, 1, 1, 2, 0.5, 1}, Stride: 3},
	)
	return doc
}

func baseSpineRot() math3d.Quat { return animcore.RotX(25 * math.Pi / 180) }

func mustChannel(t *testing.T, an scenecore4.GLBNodeAnimation, node int, path string) scenecore2.GLBNodeChannel {
	t.Helper()
	ch, ok := findChannel(an, node, path)
	if !ok {
		t.Fatalf("missing node %d %s channel", node, path)
	}
	return ch
}

func quatClose(a, b math3d.Quat) bool {
	return a.ApproxEqual(b, nlaModeEps) || a.ApproxEqual(math3d.Quat{X: -b.X, Y: -b.Y, Z: -b.Z, W: -b.W}, nlaModeEps)
}

// overSpineAt is the overlay's Spine pose at overlay time u in [0, 0.5].
func overSpineAt(u float64) (math3d.Vec3, math3d.Vec3, math3d.Quat) {
	s := float32(u / 0.5)
	pos := math3d.Vec3{Y: 0.2}.Lerp(math3d.Vec3{X: 0.1, Y: 0.3}, s)
	scale := math3d.Vec3{X: 1, Y: 1, Z: 1}.Lerp(math3d.Vec3{X: 2, Y: 0.5, Z: 1}, s)
	return pos, scale, animcore.RotY((10 + 60*u) * math.Pi / 180)
}

func TestNLACombine(t *testing.T) {
	doc := makeNLAModesDoc(t)
	const w = 0.6
	an, rep, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{Base: "base", Overlay: "over", Mode: animcore.NLAModeCombine, Mask: "spine", MaskChildren: true, FPS: 20, Weight: w, Repeat: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.AddRef != animcore.NLAAddRefRest {
		t.Fatalf("combine should measure from the rest pose by default, got add-ref %q", rep.AddRef)
	}
	assertHemisphereContinuity(t, an)
	rot := mustChannel(t, an, 1, "rotation")
	pos := mustChannel(t, an, 1, "translation")
	scl := mustChannel(t, an, 1, "scale")
	baseRot := baseSpineRot()
	rest := math3d.Vec3{Y: 0.2}
	for k, t32 := range an.Times {
		tm := float64(t32)
		if tm > 0.5+1e-9 {
			// Past the overlay span Spine is the base pose.
			if !quatClose(animbvh.ReadQuat(rot.Values, k), baseRot) || !animbvh.ReadVec3(pos.Values, k).ApproxEqual(rest, nlaModeEps) {
				t.Errorf("t=%g: combine leaked past the overlay span", tm)
			}
			continue
		}
		ovPos, ovScale, ovRot := overSpineAt(tm)
		wantRot := baseRot.Mul(math3d.QuatIdentity().Slerp(ovRot, w)).Norm()
		if got := animbvh.ReadQuat(rot.Values, k); !quatClose(got, wantRot) {
			t.Errorf("t=%g: rotation %v, want base*slerp(identity, layer, w) = %v", tm, got, wantRot)
		}
		// Location adds the overlay's offset from rest.
		wantPos := rest.Add(ovPos.Sub(rest).Scale(w))
		if got := animbvh.ReadVec3(pos.Values, k); !got.ApproxEqual(wantPos, nlaModeEps) {
			t.Errorf("t=%g: translation %v, want %v", tm, got, wantPos)
		}
		// Scale multiplies by the overlay's scale raised to the influence.
		wantScale := math3d.Vec3{X: float32(math.Pow(float64(ovScale.X), w)), Y: float32(math.Pow(float64(ovScale.Y), w)), Z: 1}
		if got := animbvh.ReadVec3(scl.Values, k); !got.ApproxEqual(wantScale, nlaModeEps) {
			t.Errorf("t=%g: scale %v, want %v", tm, got, wantScale)
		}
	}
	// At full influence scale multiplies outright: base 1 x overlay (2, 0.5, 1) at t=0.5.
	full, _, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{Base: "base", Overlay: "over", Mode: animcore.NLAModeCombine, Mask: "spine", FPS: 20, Weight: 1, Repeat: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := animbvh.ReadVec3(mustChannel(t, full, 1, "scale").Values, 10); !got.ApproxEqual(math3d.Vec3{X: 2, Y: 0.5, Z: 1}, nlaModeEps) {
		t.Errorf("combine weight 1 scale at t=0.5: got %v, want (2, 0.5, 1)", got)
	}
	// Morph weights add from the rest weights (0.1, 0): base (0.2, 0) + over (0.6, 0.5) - rest at t=0.5.
	mw := mustChannel(t, full, 4, "weights")
	if math.Abs(float64(mw.Values[20]-0.7)) > nlaModeEps || math.Abs(float64(mw.Values[21]-0.5)) > nlaModeEps {
		t.Errorf("combine morph weights at t=0.5: got (%g, %g), want (0.7, 0.5)", mw.Values[20], mw.Values[21])
	}
}

func TestNLASubtractUndoesAdd(t *testing.T) {
	b := math3d.Transform{Pos: math3d.Vec3{X: 0.3, Y: 1, Z: -0.2}, Rot: animcore.RotY(0.4).Mul(animcore.RotX(0.3)), Scale: math3d.Vec3{X: 1.2, Y: 0.9, Z: 1}}
	ov := math3d.Transform{Pos: math3d.Vec3{X: 0.5, Y: 0.1, Z: 0}, Rot: animcore.RotZ(0.8).Mul(animcore.RotY(-0.2)), Scale: math3d.Vec3{X: 1.5, Y: 1, Z: 0.7}}
	ref := math3d.Transform{Pos: math3d.Vec3{Y: 0.2}, Rot: animcore.RotZ(0.1), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
	for _, w := range []float32{0, 0.25, 0.7, 1} {
		// LayerClips' add arithmetic.
		added := b
		added.Pos = b.Pos.Add(ov.Pos.Sub(ref.Pos).Scale(w))
		added.Scale = b.Scale.Add(ov.Scale.Sub(ref.Scale).Scale(w))
		delta := animcore.PositiveHemisphere(ov.Rot.Norm().Mul(ref.Rot.Norm().Inverse()).Norm())
		added.Rot = math3d.QuatIdentity().Slerp(delta, w).Norm().Mul(b.Rot.Norm()).Norm()

		back := animcore.BlendNLAExtra(animcore.NLAModeSubtract, added, ov, ref, w)
		if !back.Pos.ApproxEqual(b.Pos, nlaModeEps) || !back.Scale.ApproxEqual(b.Scale, nlaModeEps) || !quatClose(back.Rot, b.Rot.Norm()) {
			t.Errorf("w=%g: subtract(add(b)) = %+v, want %+v", w, back, b)
		}
	}
}

func TestNLAMultiply(t *testing.T) {
	doc := makeNLAModesDoc(t)
	const w = 0.5
	an, rep, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{Base: "base", Overlay: "over", Mode: animcore.NLAModeMultiply, Mask: "spine", FPS: 20, Weight: w, Repeat: 1})
	if err != nil {
		t.Fatal(err)
	}
	if rep.AddRef != "" {
		t.Fatalf("multiply takes no reference pose, got add-ref %q", rep.AddRef)
	}
	pos := mustChannel(t, an, 1, "translation")
	scl := mustChannel(t, an, 1, "scale")
	rot := mustChannel(t, an, 1, "rotation")
	one := math3d.Vec3{X: 1, Y: 1, Z: 1}
	for k, t32 := range an.Times {
		tm := float64(t32)
		if tm > 0.5+1e-9 {
			continue
		}
		ovPos, ovScale, ovRot := overSpineAt(tm)
		wantPos := math3d.Vec3{Y: 0.2}.Mul(one.Lerp(ovPos, w))
		if got := animbvh.ReadVec3(pos.Values, k); !got.ApproxEqual(wantPos, nlaModeEps) {
			t.Errorf("t=%g: translation %v, want %v", tm, got, wantPos)
		}
		if got := animbvh.ReadVec3(scl.Values, k); !got.ApproxEqual(one.Lerp(ovScale, w), nlaModeEps) {
			t.Errorf("t=%g: scale %v, want %v", tm, got, one.Lerp(ovScale, w))
		}
		wantRot := baseSpineRot().Mul(math3d.QuatIdentity().Slerp(ovRot, w))
		if got := animbvh.ReadQuat(rot.Values, k); !quatClose(got, wantRot) {
			t.Errorf("t=%g: rotation %v, want %v", tm, got, wantRot)
		}
	}
	// Morph weights at t=0.5: base (0.2, 0) x lerp(1, over (0.6, 0.5), 0.5) = (0.16, 0).
	mw := mustChannel(t, an, 4, "weights")
	if math.Abs(float64(mw.Values[20]-0.16)) > nlaModeEps || math.Abs(float64(mw.Values[21])) > nlaModeEps {
		t.Errorf("multiply morph weights at t=0.5: got (%g, %g), want (0.16, 0)", mw.Values[20], mw.Values[21])
	}
}

func TestNLAInfluenceCurve(t *testing.T) {
	doc := makeNLATestDoc(t)
	keys, err := animbvh.ParseNLAInfluence("0:0;0.25:1;0.5:0")
	if err != nil {
		t.Fatal(err)
	}
	if comma, err := animbvh.ParseNLAInfluence("0:0,0.25:1,0.5:0"); err != nil || !reflect.DeepEqual(comma, keys) {
		t.Fatalf("comma and semicolon keys differ: %v %v", comma, err)
	}
	an, rep, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{Base: "base", Overlay: "over", Mode: animcore.NLAModeReplace, Mask: "arms", FPS: 20, Weight: 1, Repeat: 1, Influence: keys})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Influence) != 3 || rep.Weight != 1 {
		t.Fatalf("report should carry the curve and its peak: %+v", rep)
	}
	arm := mustChannel(t, an, 5, "rotation")
	for k, t32 := range an.Times {
		tm := float64(t32)
		inf := 0.0
		switch {
		case tm <= 0.25:
			inf = tm / 0.25
		case tm <= 0.5:
			inf = (0.5 - tm) / 0.25
		}
		// The overlay arm turns 0 -> 60 deg about Z over 0.5 s; past it the base keeps identity.
		want := math3d.QuatIdentity()
		if tm <= 0.5+1e-9 {
			want = animcore.RotZ(120 * tm * inf * math.Pi / 180)
		}
		if got := animbvh.ReadQuat(arm.Values, k); !quatClose(got, want) {
			t.Errorf("t=%g: influence %g gives %v, want %v", tm, inf, got, want)
		}
	}

	// A one-key curve is a constant influence and matches -weight exactly.
	flat, _, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{Base: "base", Overlay: "over", Mode: animcore.NLAModeCombine, FPS: 20, Weight: 1, Repeat: 1, Influence: []animcore.NLAInfluenceKey{{Time: 0, Value: 0.7}}})
	if err != nil {
		t.Fatal(err)
	}
	weighted, _, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{Base: "base", Overlay: "over", Mode: animcore.NLAModeCombine, FPS: 20, Weight: 0.7, Repeat: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(flat.Channels, weighted.Channels) {
		t.Error("a constant influence curve differs from the same -weight")
	}

	// An all-zero curve leaves the base and drops the overlay's events.
	zero, _, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{Base: "base", Overlay: "over", FPS: 20, Weight: 1, Repeat: 1, Influence: []animcore.NLAInfluenceKey{{Time: 0, Value: 0}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(zero.Events) != 1 || zero.Events[0].Name != "step_l" {
		t.Errorf("zero influence should keep only base events, got %+v", zero.Events)
	}

	if _, _, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{Base: "base", Overlay: "over", FPS: 20, Weight: 1, Repeat: 1, EaseIn: 0.1, Influence: keys}); err == nil {
		t.Error("an influence curve with ease-in should be rejected")
	}
	for _, bad := range []string{"", "0:1.5", "0:-0.1", "1:0;0.5:1", "nope"} {
		if _, err := animbvh.ParseNLAInfluence(bad); err == nil {
			t.Errorf("ParseNLAInfluence(%q) should fail", bad)
		}
	}
}

func TestNLAModesDeterministic(t *testing.T) {
	keys := []animcore.NLAInfluenceKey{{Time: 0, Value: 0}, {Time: 0.3, Value: 1}, {Time: 0.5, Value: 0.2}}
	for _, mode := range []string{animcore.NLAModeCombine, animcore.NLAModeSubtract, animcore.NLAModeMultiply} {
		o := animcore.NLAOptions{Base: "base", Overlay: "over", Mode: mode, FPS: 24, Weight: 1, Repeat: 2, Offset: 0.1, Influence: keys}
		a, ra, err := animrootmotion.LayerClips(makeNLAModesDoc(t), o)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		b, rb, err := animrootmotion.LayerClips(makeNLAModesDoc(t), o)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(ra, rb) {
			t.Errorf("%s: two runs differ", mode)
		}
		assertHemisphereContinuity(t, a)
	}
	if _, _, err := animrootmotion.LayerClips(makeNLATestDoc(t), animcore.NLAOptions{Base: "base", Overlay: "over", Mode: "overlay", FPS: 20, Weight: 1}); err == nil || !strings.Contains(err.Error(), "combine") {
		t.Errorf("unknown mode error should list combine, got %v", err)
	}
}
