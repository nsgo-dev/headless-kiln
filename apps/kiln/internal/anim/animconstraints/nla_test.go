package animconstraints

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// makeNLATestDoc builds a minimal rigged humanoid gltf.Document with two animations ("base" and "over"), clip events and a morph target mesh.
func makeNLATestDoc(t *testing.T) *gltf.Document {
	t.Helper()
	type boneSpec struct {
		name   string
		parent int
		pos    math3d.Vec3
	}
	specs := []boneSpec{
		{"Hips", -1, math3d.Vec3{Y: 1.0}},          // 0
		{"Spine", 0, math3d.Vec3{Y: 0.2}},          // 1
		{"Chest", 1, math3d.Vec3{Y: 0.2}},          // 2
		{"Neck", 2, math3d.Vec3{Y: 0.2}},           // 3
		{"Head", 3, math3d.Vec3{Y: 0.1}},           // 4
		{"LeftUpperArm", 2, math3d.Vec3{X: 0.2}},   // 5
		{"LeftLowerArm", 5, math3d.Vec3{X: 0.25}},  // 6
		{"LeftHand", 6, math3d.Vec3{X: 0.25}},      // 7
		{"RightUpperArm", 2, math3d.Vec3{X: -0.2}}, // 8
		{"RightLowerArm", 8, math3d.Vec3{X: -0.25}},
		{"RightHand", 9, math3d.Vec3{X: -0.25}},
		{"LeftUpperLeg", 0, math3d.Vec3{X: 0.1, Y: -0.05}},   // 11
		{"LeftLowerLeg", 11, math3d.Vec3{Y: -0.45}},          // 12
		{"LeftFoot", 12, math3d.Vec3{Y: -0.45}},              // 13
		{"RightUpperLeg", 0, math3d.Vec3{X: -0.1, Y: -0.05}}, // 14
		{"RightLowerLeg", 14, math3d.Vec3{Y: -0.45}},         // 15
		{"RightFoot", 15, math3d.Vec3{Y: -0.45}},             // 16
	}
	nodes := make([]gltf.Node, len(specs))
	joints := make([]int, len(specs))
	for i, s := range specs {
		nodes[i] = gltf.Node{
			Name:        s.name,
			Translation: s.pos,
			Rotation:    math3d.QuatIdentity(),
			Scale:       math3d.Vec3{X: 1, Y: 1, Z: 1},
			Mesh:        -1,
			Skin:        -1,
		}
		if s.parent >= 0 {
			nodes[s.parent].Children = append(nodes[s.parent].Children, i)
		}
		joints[i] = i
	}
	// Attach a morph target mesh on Head (node 4).
	nodes[4].Mesh = 0
	meshes := []gltf.Mesh{{
		Name:    "HeadMesh",
		Weights: []float32{0.1, 0.0},
		Primitives: []gltf.Primitive{{
			Targets: make([]gltf.MorphTarget, 2),
		}},
	}}

	rotChan := func(node int, times []float32, quats []math3d.Quat) gltf.AnimationChannel {
		vals := make([]float32, 0, len(quats)*4)
		for _, q := range quats {
			q = q.Norm()
			vals = append(vals, q.X, q.Y, q.Z, q.W)
		}
		return gltf.AnimationChannel{
			TargetNode:    node,
			Path:          gltf.PathRotation,
			Interpolation: gltf.InterpolationLinear,
			Times:         times,
			Values:        vals,
			Stride:        4,
		}
	}
	posChan := func(node int, times []float32, pts []math3d.Vec3) gltf.AnimationChannel {
		vals := make([]float32, 0, len(pts)*3)
		for _, p := range pts {
			vals = append(vals, p.X, p.Y, p.Z)
		}
		return gltf.AnimationChannel{
			TargetNode:    node,
			Path:          gltf.PathTranslation,
			Interpolation: gltf.InterpolationLinear,
			Times:         times,
			Values:        vals,
			Stride:        3,
		}
	}
	eventExtras := func(evs ...scenecore2.GLBClipEvent) json.RawMessage {
		b, err := json.Marshal(map[string]any{"events": evs})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	// Base clip: 1.0s. Hips translates X: 0 -> 1, LeftUpperLeg rotates X: 0 -> 40 deg, Spine rotates Y: 20 deg constant.
	qBaseLeg0 := math3d.QuatIdentity()
	qBaseLeg1 := animcore.RotX(40 * math.Pi / 180)
	qBaseSpine := animcore.RotY(20 * math.Pi / 180)
	baseAnim := gltf.Animation{
		Name:     "base",
		Duration: 1.0,
		Extras:   eventExtras(scenecore2.GLBClipEvent{Time: 0.25, Name: "step_l"}),
		Channels: []gltf.AnimationChannel{
			posChan(0, []float32{0, 1}, []math3d.Vec3{{X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}),
			rotChan(1, []float32{0, 1}, []math3d.Quat{qBaseSpine, qBaseSpine}),
			rotChan(11, []float32{0, 1}, []math3d.Quat{qBaseLeg0, qBaseLeg1}),
			{
				TargetNode:    4,
				Path:          gltf.PathWeights,
				Interpolation: gltf.InterpolationLinear,
				Times:         []float32{0, 1},
				Values:        []float32{0.2, 0.0, 0.2, 0.0},
				Stride:        2,
			},
		},
	}

	// Overlay clip: 0.5s. Spine rotates Y: 10 deg -> 40 deg, LeftUpperArm rotates Z: 0 -> 60 deg, LeftUpperLeg rotates X: -30 deg.
	qOverSpine0 := animcore.RotY(10 * math.Pi / 180)
	qOverSpine1 := animcore.RotY(40 * math.Pi / 180)
	qOverArm0 := math3d.QuatIdentity()
	qOverArm1 := animcore.RotZ(60 * math.Pi / 180)
	qOverLeg := animcore.RotX(-30 * math.Pi / 180)
	overAnim := gltf.Animation{
		Name:     "over",
		Duration: 0.5,
		Extras:   eventExtras(scenecore2.GLBClipEvent{Time: 0.2, Name: "hit"}),
		Channels: []gltf.AnimationChannel{
			rotChan(1, []float32{0, 0.5}, []math3d.Quat{qOverSpine0, qOverSpine1}),
			rotChan(5, []float32{0, 0.5}, []math3d.Quat{qOverArm0, qOverArm1}),
			rotChan(11, []float32{0, 0.5}, []math3d.Quat{qOverLeg, qOverLeg}),
			{
				TargetNode:    4,
				Path:          gltf.PathWeights,
				Interpolation: gltf.InterpolationLinear,
				Times:         []float32{0, 0.5},
				Values:        []float32{0.1, 0.0, 0.6, 0.5},
				Stride:        2,
			},
		},
	}

	return &gltf.Document{
		Nodes:      nodes,
		Meshes:     meshes,
		Skins:      []gltf.Skin{{Name: "Body", Joints: joints}},
		Animations: []gltf.Animation{baseAnim, overAnim},
	}
}

func assertHemisphereContinuity(t *testing.T, an scenecore4.GLBNodeAnimation) {
	t.Helper()
	for _, ch := range an.Channels {
		if ch.Path != "rotation" {
			continue
		}
		n := len(ch.Values) / 4
		for k := 1; k < n; k++ {
			prev := animbvh.ReadQuat(ch.Values, k-1)
			curr := animbvh.ReadQuat(ch.Values, k)
			if prev.Dot(curr) < -1e-5 {
				t.Errorf("node %d rotation hemisphere flip at key %d: dot=%g", ch.Node, k, prev.Dot(curr))
			}
		}
	}
}

func findChannel(an scenecore4.GLBNodeAnimation, node int, path string) (scenecore2.GLBNodeChannel, bool) {
	for _, ch := range an.Channels {
		if ch.Node == node && ch.Path == path {
			return ch, true
		}
	}
	return scenecore2.GLBNodeChannel{}, false
}

func quatAngleDeg(a, b math3d.Quat) float64 {
	dot := min(1.0, math.Abs(float64(a.Norm().Dot(b.Norm()))))
	return 2.0 * math.Acos(dot) * 180.0 / math.Pi
}

func TestNLAResolveBoneMask(t *testing.T) {
	doc := makeNLATestDoc(t)
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}

	upper, names, err := animcore.ResolveBoneMask(doc, rig, nil, "upper_body", true)
	if err != nil {
		t.Fatal(err)
	}
	if upper[0] || upper[11] || upper[14] {
		t.Fatalf("upper_body should not include hips or legs: %v", names)
	}
	if !upper[1] || !upper[4] || !upper[5] || !upper[7] {
		t.Fatalf("upper_body missing expected bones: %v", names)
	}

	lower, names, err := animcore.ResolveBoneMask(doc, rig, nil, "lower_body", true)
	if err != nil {
		t.Fatal(err)
	}
	if !lower[0] || !lower[11] || !lower[13] || !lower[14] || !lower[16] {
		t.Fatalf("lower_body missing hips or legs: %v", names)
	}
	if lower[1] || lower[4] || lower[5] {
		t.Fatalf("lower_body must not bleed into spine/upper body: %v", names)
	}

	arms, _, err := animcore.ResolveBoneMask(doc, rig, nil, "arms", true)
	if err != nil {
		t.Fatal(err)
	}
	if !arms[5] || !arms[7] || !arms[8] || arms[1] || arms[11] {
		t.Fatalf("arms mask unexpected: %v", arms)
	}

	spine, _, err := animcore.ResolveBoneMask(doc, rig, nil, "spine", true)
	if err != nil {
		t.Fatal(err)
	}
	if !spine[1] || !spine[2] || spine[4] || spine[5] {
		t.Fatalf("spine mask should match Spine and Chest only: %v", spine)
	}

	noChildren, _, err := animcore.ResolveBoneMask(doc, rig, nil, "LeftUpperArm", false)
	if err != nil {
		t.Fatal(err)
	}
	if !noChildren[5] || noChildren[6] || noChildren[7] {
		t.Fatalf("mask-children=false should not expand LeftUpperArm: %v", noChildren)
	}

	withChildren, _, err := animcore.ResolveBoneMask(doc, rig, nil, "LeftUpperArm", true)
	if err != nil {
		t.Fatal(err)
	}
	if !withChildren[5] || !withChildren[6] || !withChildren[7] || withChildren[1] {
		t.Fatalf("mask-children=true should expand LeftUpperArm descendants: %v", withChildren)
	}

	if _, _, err := animcore.ResolveBoneMask(doc, rig, nil, "nonexistent_bone", true); err == nil {
		t.Fatal("expected error for unknown bone name")
	}
}

func TestNLAReplaceWithMask(t *testing.T) {
	doc := makeNLATestDoc(t)
	an, rep, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{
		Base:         "base",
		Overlay:      "over",
		Mode:         animcore.NLAModeReplace,
		Mask:         "upper_body",
		MaskChildren: true,
		FPS:          20,
		Weight:       1,
		Repeat:       2,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertHemisphereContinuity(t, an)
	if rep.Duration != 1.0 || rep.Mode != animcore.NLAModeReplace {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if !slices.Contains(rep.MaskedBones, "Spine") || slices.Contains(rep.MaskedBones, "LeftUpperLeg") {
		t.Fatalf("unexpected masked bones: %v", rep.MaskedBones)
	}

	// LeftUpperLeg (node 11) is unmasked -> must stay on base clip (0 -> 40 deg X).
	legCh, ok := findChannel(an, 11, "rotation")
	if !ok {
		t.Fatal("missing LeftUpperLeg rotation channel")
	}
	lastKey := len(an.Times) - 1
	if errDeg := quatAngleDeg(animbvh.ReadQuat(legCh.Values, lastKey), animcore.RotX(40*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("unmasked leg changed: got %g deg error", errDeg)
	}

	// LeftUpperArm (node 5) is masked -> must follow overlay (0 -> 60 deg Z over each 0.5s repeat).
	armCh, ok := findChannel(an, 5, "rotation")
	if !ok {
		t.Fatal("missing LeftUpperArm rotation channel")
	}
	if errDeg := quatAngleDeg(animbvh.ReadQuat(armCh.Values, lastKey), animcore.RotZ(60*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("masked arm did not follow overlay: got %g deg error", errDeg)
	}
}

func TestNLAAdditiveMode(t *testing.T) {
	doc := makeNLATestDoc(t)

	// AddRefFirst: Spine in base is 20 deg Y. Overlay Spine goes 10 deg -> 40 deg Y (+30 deg delta relative to frame 0).
	// At t=0.5s with weight=1, Spine should be 20 + 30 = 50 deg Y.
	anFirst, repFirst, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{
		Base:         "base",
		Overlay:      "over",
		Mode:         animcore.NLAModeAdd,
		AddRef:       animcore.NLAAddRefFirst,
		Mask:         "spine",
		MaskChildren: true,
		FPS:          20,
		Weight:       1,
		Repeat:       1,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertHemisphereContinuity(t, anFirst)
	if repFirst.AddRef != animcore.NLAAddRefFirst {
		t.Fatalf("expected addRef=first, got %q", repFirst.AddRef)
	}
	spineCh, ok := findChannel(anFirst, 1, "rotation")
	if !ok {
		t.Fatal("missing Spine rotation channel")
	}
	// At t=0 (key 0), delta is 0 -> Spine = 20 deg Y.
	if errDeg := quatAngleDeg(animbvh.ReadQuat(spineCh.Values, 0), animcore.RotY(20*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("additive(first) at t=0 should preserve base (20 deg): error=%g deg", errDeg)
	}
	// At t=0.5s (key 10 at 20fps), delta is +30 deg -> Spine = 50 deg Y.
	if errDeg := quatAngleDeg(animbvh.ReadQuat(spineCh.Values, 10), animcore.RotY(50*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("additive(first) at t=0.5s expected 50 deg Y: error=%g deg", errDeg)
	}

	// AddRefRest: Overlay Spine at t=0.5s is 40 deg Y relative to rest (identity) -> base (20) + 40 = 60 deg Y.
	// With weight=0.5 -> base (20) + 20 = 40 deg Y.
	anRest, _, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{
		Base:         "base",
		Overlay:      "over",
		Mode:         animcore.NLAModeAdd,
		AddRef:       animcore.NLAAddRefRest,
		Mask:         "spine",
		MaskChildren: true,
		FPS:          20,
		Weight:       0.5,
		Repeat:       1,
	})
	if err != nil {
		t.Fatal(err)
	}
	spineRestCh, ok := findChannel(anRest, 1, "rotation")
	if !ok {
		t.Fatal("missing Spine rotation channel")
	}
	if errDeg := quatAngleDeg(animbvh.ReadQuat(spineRestCh.Values, 10), animcore.RotY(40*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("additive(rest, weight=0.5) at t=0.5s expected 40 deg Y: error=%g deg", errDeg)
	}
}

func TestNLATimingEaseRepeatEvents(t *testing.T) {
	doc := makeNLATestDoc(t)
	// Base is 1.0s, overlay is 0.5s, offset=0.5s, repeat=2 -> span=1.0s, total duration=1.5s.
	an, rep, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{
		Base:         "base",
		Overlay:      "over",
		Mode:         animcore.NLAModeReplace,
		Mask:         "arms",
		MaskChildren: true,
		FPS:          20,
		Offset:       0.5,
		Weight:       1,
		EaseIn:       0.25,
		EaseOut:      0.25,
		Repeat:       2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(rep.Duration-1.5) > 1e-6 {
		t.Fatalf("expected duration 1.5s, got %g", rep.Duration)
	}
	armCh, ok := findChannel(an, 5, "rotation")
	if !ok {
		t.Fatal("missing LeftUpperArm rotation channel")
	}
	// Before offset (t=0.25s, key 5), arm must remain at base (identity).
	if errDeg := quatAngleDeg(animbvh.ReadQuat(armCh.Values, 5), math3d.QuatIdentity()); errDeg > 0.1 {
		t.Errorf("before offset, arm moved: %g deg", errDeg)
	}
	// At end of span (t=1.5s, key 30), ease-out brings influence back to 0 -> identity.
	if errDeg := quatAngleDeg(animbvh.ReadQuat(armCh.Values, 30), math3d.QuatIdentity()); errDeg > 0.1 {
		t.Errorf("at ease-out end, arm should return to base: %g deg", errDeg)
	}
	// Events: step_l at 0.25, hit at 0.5+0.2=0.7, hit at 0.5+0.5+0.2=1.2.
	if len(an.Events) != 3 {
		t.Fatalf("expected 3 events, got %+v", an.Events)
	}
	wantTimes := []float32{0.25, 0.7, 1.2}
	wantNames := []string{"step_l", "hit", "hit"}
	for i := range wantTimes {
		if math.Abs(float64(an.Events[i].Time-wantTimes[i])) > 1e-4 || an.Events[i].Name != wantNames[i] {
			t.Errorf("event %d: got (%g, %q), want (%g, %q)", i, an.Events[i].Time, an.Events[i].Name, wantTimes[i], wantNames[i])
		}
	}
}

// TestNLALoopHoldAndBaseEvents layers a clip half as long as the base: looped it goes on until the base ends, held it keeps its last pose until then, and with BaseEventsOnly its events stay out.
func TestNLALoopHoldAndBaseEvents(t *testing.T) {
	doc := makeNLATestDoc(t)
	layer := func(o animcore.NLAOptions) (func(key int) float64, []string, animcore.NLAReport) {
		t.Helper()
		o.Base, o.Overlay, o.Mask, o.MaskChildren, o.FPS, o.Weight = "base", "over", "arms", true, 20, 1
		an, rep, err := animrootmotion.LayerClips(doc, o)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Duration != 1 {
			t.Fatalf("%+v: %g s, want the base's 1 s", o, rep.Duration)
		}
		arm, ok := findChannel(an, 5, "rotation")
		if !ok {
			t.Fatal("missing LeftUpperArm rotation channel")
		}
		var events []string
		for _, e := range an.Events {
			events = append(events, fmt.Sprintf("%s %.2f", e.Name, e.Time))
		}
		// The overlay turns the arm from 0 to 60 degrees about Z.
		return func(key int) float64 { return quatAngleDeg(animbvh.ReadQuat(arm.Values, key), math3d.QuatIdentity()) }, events, rep
	}
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.1 {
			t.Errorf("%s: arm at %g degrees, want %g", what, got, want)
		}
	}

	turn, events, rep := layer(animcore.NLAOptions{Offset: 0.2, Loop: true})
	near("looped, before the second cycle", turn(13), 54)
	near("looped, in the second cycle", turn(18), 24)
	near("looped, at the base's end", turn(20), 36)
	if rep.Repeat != 2 || !slices.Equal(events, []string{"step_l 0.25", "hit 0.40", "hit 0.90"}) {
		t.Errorf("looped %d times with events %v", rep.Repeat, events)
	}

	turn, _, _ = layer(animcore.NLAOptions{})
	near("not held, after the overlay", turn(20), 0)
	turn, events, _ = layer(animcore.NLAOptions{Hold: true, BaseEventsOnly: true})
	near("held, in the overlay", turn(5), 30)
	near("held, at the base's end", turn(20), 60)
	if !slices.Equal(events, []string{"step_l 0.25"}) {
		t.Errorf("events %v, want the base's alone", events)
	}

	for _, o := range []animcore.NLAOptions{{Hold: true, Loop: true}, {Hold: true, EaseOut: 0.1}, {Loop: true, Offset: 1}, {AddRef: animcore.NLAAddRefDelta}} {
		o.Base, o.Overlay, o.FPS, o.Weight = "base", "over", 20, 1
		if _, _, err := animrootmotion.LayerClips(doc, o); err == nil {
			t.Errorf("%+v did not fail", o)
		}
	}
}

func TestNLAMorphBlending(t *testing.T) {
	doc := makeNLATestDoc(t)
	an, _, err := animrootmotion.LayerClips(doc, animcore.NLAOptions{
		Base:    "base",
		Overlay: "over",
		Mode:    animcore.NLAModeAdd,
		AddRef:  animcore.NLAAddRefFirst,
		FPS:     10,
		Weight:  1,
		Repeat:  1,
	})
	if err != nil {
		t.Fatal(err)
	}
	wCh, ok := findChannel(an, 4, "weights")
	if !ok {
		t.Fatal("missing morph weights channel")
	}
	// At t=0.5s (key 5): base=(0.2, 0.0), over=(0.6, 0.5), ref(frame 0)=(0.1, 0.0) -> (0.2+0.5, 0.0+0.5) = (0.7, 0.5).
	got0, got1 := wCh.Values[5*2], wCh.Values[5*2+1]
	if math.Abs(float64(got0-0.7)) > 1e-4 || math.Abs(float64(got1-0.5)) > 1e-4 {
		t.Errorf("additive morph weights at t=0.5s: got (%g, %g), want (0.7, 0.5)", got0, got1)
	}
}
