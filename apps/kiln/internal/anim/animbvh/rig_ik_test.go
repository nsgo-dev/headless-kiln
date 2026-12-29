package animbvh

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// makeRigIKTestDoc builds a humanoid rigged gltf.Document with a synthetic sliding walk animation.
// During 0..0.5s, the left foot stays near floorY=0 while sliding forward with the hips (0.12 m/s),
// and the right foot lifts in swing; during 0.5..1.0s they swap. If dipBelowFloor is true, the hips
// dip at t=0.25s and t=0.75s so the stance foot penetrates below Y=0.
func makeRigIKTestDoc(t *testing.T, dipBelowFloor bool) *gltf.Document {
	t.Helper()
	type boneSpec struct {
		name   string
		parent int
		pos    math3d.Vec3
	}
	specs := []boneSpec{
		{"Hips", -1, math3d.Vec3{Y: 0.92}},                    // 0
		{"Spine", 0, math3d.Vec3{Y: 0.16}},                    // 1
		{"Chest", 1, math3d.Vec3{Y: 0.18}},                    // 2
		{"Neck", 2, math3d.Vec3{Y: 0.22}},                     // 3
		{"Head", 3, math3d.Vec3{Y: 0.14}},                     // 4
		{"LeftUpperLeg", 0, math3d.Vec3{X: 0.10, Y: -0.02}},   // 5 (world Y=0.90)
		{"LeftLowerLeg", 5, math3d.Vec3{Y: -0.43}},            // 6 (world Y=0.47)
		{"LeftFoot", 6, math3d.Vec3{Y: -0.43}},                // 7 (world Y=0.04)
		{"RightUpperLeg", 0, math3d.Vec3{X: -0.10, Y: -0.02}}, // 8
		{"RightLowerLeg", 8, math3d.Vec3{Y: -0.43}},           // 9
		{"RightFoot", 9, math3d.Vec3{Y: -0.43}},               // 10
	}
	nodes := make([]gltf.Node, len(specs))
	joints := make([]int, len(specs))
	for i, s := range specs {
		nodes[i] = gltf.Node{
			Name:        s.name,
			Parent:      s.parent,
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

	const nKeys = 31 // 0..1s at 30fps
	times := make([]float32, nKeys)
	hipsPos := make([]float32, 0, nKeys*3)
	lUpperRot := make([]float32, 0, nKeys*4)
	lLowerRot := make([]float32, 0, nKeys*4)
	rUpperRot := make([]float32, 0, nKeys*4)
	rLowerRot := make([]float32, 0, nKeys*4)

	for k := range nKeys {
		tm := float64(k) / float64(nKeys-1)
		times[k] = float32(tm)

		// Hips slide slowly forward along +Z (0.14 m/s < 0.35 m/s) so stance feet slide cleanly.
		hy := 0.90
		if dipBelowFloor {
			// Dip hips low enough that stance foot penetrates below Y=0 around t=0.25 and t=0.75.
			dip := math.Sin(2 * math.Pi * tm)
			hy = 0.90 - 0.12*math.Abs(dip)
		}
		hz := 0.14 * tm
		hipsPos = append(hipsPos, 0, float32(hy), float32(hz))

		// Left leg: stance 0..0.45s (slight knee bend so ankle stays near floor), swing 0.5..1.0s (thigh lifts + knee bends).
		var lHipPitch, lKneePitch float64
		if tm > 0.5 {
			s := (tm - 0.5) / 0.5
			lift := math.Sin(math.Pi * s)
			lHipPitch = -0.65 * lift // thigh lifts forward
			lKneePitch = 1.15 * lift // shin bends back -> foot rises well above 0.08m
		} else {
			lHipPitch = -0.10
			lKneePitch = 0.20
		}

		// Right leg: swing 0..0.45s, stance 0.5..1.0s.
		var rHipPitch, rKneePitch float64
		if tm < 0.5 {
			s := tm / 0.5
			lift := math.Sin(math.Pi * s)
			rHipPitch = -0.65 * lift
			rKneePitch = 1.15 * lift
		} else {
			rHipPitch = -0.10
			rKneePitch = 0.20
		}

		qlu := animcore.RotX(lHipPitch)
		qll := animcore.RotX(lKneePitch)
		qru := animcore.RotX(rHipPitch)
		qrl := animcore.RotX(rKneePitch)
		lUpperRot = append(lUpperRot, qlu.X, qlu.Y, qlu.Z, qlu.W)
		lLowerRot = append(lLowerRot, qll.X, qll.Y, qll.Z, qll.W)
		rUpperRot = append(rUpperRot, qru.X, qru.Y, qru.Z, qru.W)
		rLowerRot = append(rLowerRot, qrl.X, qrl.Y, qrl.Z, qrl.W)
	}

	doc := &gltf.Document{
		Nodes: nodes,
		Skins: []gltf.Skin{{
			Name:   "HumanoidSkin",
			Joints: joints,
		}},
		Animations: []gltf.Animation{{
			Name:     "walk_slide",
			Duration: 1.0,
			Channels: []gltf.AnimationChannel{
				{TargetNode: 0, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: hipsPos, Stride: 3},
				{TargetNode: 5, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: lUpperRot, Stride: 4},
				{TargetNode: 6, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: lLowerRot, Stride: 4},
				{TargetNode: 8, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: rUpperRot, Stride: 4},
				{TargetNode: 9, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: rLowerRot, Stride: 4},
			},
		}},
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return doc
}

// reconstructFrames rebuilds per-frame local transforms from a baked GLBNodeAnimation.
func reconstructFrames(t *testing.T, doc *gltf.Document, an *gltf.Animation) ([][]math3d.Transform, *animclipedit.RigPose) {
	t.Helper()
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	rp := animclipedit.NewRigPose(rig)
	nFrames := len(an.Channels[0].Times)
	frames := make([][]math3d.Transform, nFrames)
	for k := range nFrames {
		frames[k] = make([]math3d.Transform, len(rp.RestLocal))
		copy(frames[k], rp.RestLocal)
	}
	for _, ch := range an.Channels {
		for k := range nFrames {
			switch ch.Path {
			case gltf.PathTranslation:
				i := k * 3
				frames[k][ch.TargetNode].Pos = math3d.Vec3{X: ch.Values[i], Y: ch.Values[i+1], Z: ch.Values[i+2]}
			case gltf.PathRotation:
				i := k * 4
				frames[k][ch.TargetNode].Rot = math3d.Quat{X: ch.Values[i], Y: ch.Values[i+1], Z: ch.Values[i+2], W: ch.Values[i+3]}.Norm()
			case gltf.PathScale:
				i := k * 3
				frames[k][ch.TargetNode].Scale = math3d.Vec3{X: ch.Values[i], Y: ch.Values[i+1], Z: ch.Values[i+2]}
			}
		}
	}
	return frames, rp
}

func TestApplyRigIKFootLockingReducesSlide(t *testing.T) {
	doc := makeRigIKTestDoc(t, false)
	an, rep, err := ApplyRigIK(doc, RigIKOptions{
		Clip:         "walk_slide",
		FPS:          30,
		LockFeet:     true,
		HeightThresh: 0.08,
		SpeedThresh:  0.35,
		FloorY:       0.0,
		BlendFrames:  3,
		ClampFloor:   true,
	})
	if err != nil {
		t.Fatalf("ApplyRigIK failed: %v", err)
	}
	if rep.FramesProcessed != 31 {
		t.Fatalf("expected 31 frames processed, got %d", rep.FramesProcessed)
	}
	if len(rep.LeftLockWindows) == 0 || len(rep.RightLockWindows) == 0 {
		t.Fatalf("expected lock windows on both feet, got L=%d R=%d", len(rep.LeftLockWindows), len(rep.RightLockWindows))
	}
	if rep.FootSlideBeforeMeters <= 0.05 {
		t.Fatalf("expected measurable initial foot slide > 0.05m, got %f", rep.FootSlideBeforeMeters)
	}
	if !(rep.FootSlideAfterMeters < rep.FootSlideBeforeMeters) {
		t.Fatalf("expected footSlideAfterMeters (%f) < footSlideBeforeMeters (%f)", rep.FootSlideAfterMeters, rep.FootSlideBeforeMeters)
	}
	if rep.SlideReductionPercent < 80.0 {
		t.Fatalf("expected >= 80%% slide reduction, got %.2f%% (before=%.4f after=%.4f)", rep.SlideReductionPercent, rep.FootSlideBeforeMeters, rep.FootSlideAfterMeters)
	}
	if len(an.Times) != 31 || len(an.Channels) == 0 {
		t.Fatalf("expected baked animation channels, got times=%d channels=%d", len(an.Times), len(an.Channels))
	}
}

func TestApplyRigIKFloorClampPreventsPenetration(t *testing.T) {
	doc := makeRigIKTestDoc(t, true)
	const floorY = 0.0
	an, rep, err := ApplyRigIK(doc, RigIKOptions{
		Clip:         "walk_slide",
		FPS:          30,
		LockFeet:     false,
		HeightThresh: 0.08,
		SpeedThresh:  0.35,
		FloorY:       floorY,
		BlendFrames:  3,
		ClampFloor:   true,
	})
	if err != nil {
		t.Fatalf("ApplyRigIK failed: %v", err)
	}
	if rep.FloorPenetrationsFixed == 0 {
		t.Fatalf("expected floor penetrations to be detected and fixed, got 0")
	}

	// Rebuild animation and verify neither foot ever dips below floorY.
	gltfAnim := gltf.Animation{Name: an.Name, Duration: an.Times[len(an.Times)-1]}
	for _, ch := range an.Channels {
		var path gltf.TargetPath
		stride := 3
		switch ch.Path {
		case "translation":
			path = gltf.PathTranslation
		case "rotation":
			path = gltf.PathRotation
			stride = 4
		case "scale":
			path = gltf.PathScale
		default:
			continue
		}
		gltfAnim.Channels = append(gltfAnim.Channels, gltf.AnimationChannel{
			TargetNode:    ch.Node,
			Path:          path,
			Interpolation: gltf.InterpolationLinear,
			Times:         an.Times,
			Values:        ch.Values,
			Stride:        stride,
		})
	}
	frames, rp := reconstructFrames(t, doc, &gltfAnim)
	for k := range frames {
		gl := rp.Globals(frames[k])
		for _, footIdx := range []int{7, 10} {
			if y := float64(gl[footIdx].Pos.Y); y < floorY-1e-4 {
				t.Fatalf("frame %d joint %d dipped below floorY=%.3f: got Y=%.6f", k, footIdx, floorY, y)
			}
		}
	}
}

func TestApplyRigIKLookAtAimAndClamps(t *testing.T) {
	// Case 1: Target at +45 deg yaw left, slight upward pitch -> head should turn toward target.
	doc := makeRigIKTestDoc(t, false)
	target := [3]float64{1.0, 1.85, 1.0}
	an, rep, err := ApplyRigIK(doc, RigIKOptions{
		Clip:         "walk_slide",
		FPS:          30,
		LockFeet:     false,
		ClampFloor:   false,
		LookAt:       &target,
		LookWeight:   1.0,
		HeightThresh: 0.08,
		SpeedThresh:  0.35,
	})
	if err != nil {
		t.Fatalf("ApplyRigIK look-at failed: %v", err)
	}
	if !rep.LookAtApplied {
		t.Fatal("expected LookAtApplied to be true")
	}

	toGLTFAnim := func() gltf.Animation {
		ga := gltf.Animation{Name: an.Name, Duration: an.Times[len(an.Times)-1]}
		for _, ch := range an.Channels {
			var p gltf.TargetPath
			stride := 3
			switch ch.Path {
			case "translation":
				p = gltf.PathTranslation
			case "rotation":
				p = gltf.PathRotation
				stride = 4
			case "scale":
				p = gltf.PathScale
			default:
				continue
			}
			ga.Channels = append(ga.Channels, gltf.AnimationChannel{
				TargetNode: ch.Node, Path: p, Interpolation: gltf.InterpolationLinear, Times: an.Times, Values: ch.Values, Stride: stride,
			})
		}
		return ga
	}

	ga := toGLTFAnim()
	frames, rp := reconstructFrames(t, doc, &ga)
	gl0 := rp.Globals(frames[0])
	headFwd := gl0[4].Rot.RotateVec3(math3d.Vec3{Z: 1}).Norm()
	desired := math3d.Vec3{X: float32(target[0]), Y: float32(target[1]), Z: float32(target[2])}.Sub(gl0[4].Pos).Norm()
	if dot := headFwd.Dot(desired); dot < 0.95 {
		t.Fatalf("expected head forward %v to align closely with target direction %v (dot=%.4f)", headFwd, desired, dot)
	}
	// Verify neck and chest also rotated partially (non-identity).
	if gl0[2].Rot.ApproxEqual(rp.RestG[2].Rot, 1e-3) {
		t.Fatal("expected chest to contribute to look-at aim-IK")
	}
	if gl0[3].Rot.ApproxEqual(rp.RestG[3].Rot, 1e-3) {
		t.Fatal("expected neck to contribute to look-at aim-IK")
	}

	// Case 2: Extreme target behind-left (+135 deg yaw) and high up (+80 deg pitch) -> clamped to ±65 deg yaw and ±40 deg pitch.
	extremeTarget := [3]float64{5.0, 20.0, -5.0}
	an2, _, err := ApplyRigIK(doc, RigIKOptions{
		Clip:       "walk_slide",
		FPS:        30,
		LockFeet:   false,
		ClampFloor: false,
		LookAt:     &extremeTarget,
		LookWeight: 1.0,
	})
	if err != nil {
		t.Fatalf("ApplyRigIK extreme look-at failed: %v", err)
	}
	an = an2
	ga2 := toGLTFAnim()
	frames2, rp2 := reconstructFrames(t, doc, &ga2)
	gl2 := rp2.Globals(frames2[0])
	fwd2 := gl2[4].Rot.RotateVec3(math3d.Vec3{Z: 1}).Norm()
	yawDeg := math.Abs(math.Atan2(float64(fwd2.X), float64(fwd2.Z)) * 180 / math.Pi)
	pitchDeg := math.Abs(math.Atan2(float64(fwd2.Y), math.Hypot(float64(fwd2.X), float64(fwd2.Z))) * 180 / math.Pi)
	if yawDeg > rigIKMaxLookYawDeg+0.5 {
		t.Fatalf("expected head yaw <= %.1f deg, got %.2f deg", rigIKMaxLookYawDeg, yawDeg)
	}
	if pitchDeg > rigIKMaxLookPitchDeg+0.5 {
		t.Fatalf("expected head pitch <= %.1f deg, got %.2f deg", rigIKMaxLookPitchDeg, pitchDeg)
	}
}

func TestApplyRigIKDeterministic(t *testing.T) {
	doc := makeRigIKTestDoc(t, true)
	target := [3]float64{0.8, 1.7, 2.0}
	opts := RigIKOptions{
		Clip:         "walk_slide",
		FPS:          30,
		LockFeet:     true,
		HeightThresh: 0.08,
		SpeedThresh:  0.35,
		FloorY:       0.0,
		BlendFrames:  3,
		ClampFloor:   true,
		LookAt:       &target,
		LookWeight:   0.8,
	}
	an1, rep1, err := ApplyRigIK(doc, opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	an2, rep2, err := ApplyRigIK(doc, opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !reflect.DeepEqual(rep1, rep2) {
		t.Fatalf("reports differ between identical runs:\n1: %+v\n2: %+v", rep1, rep2)
	}
	if !reflect.DeepEqual(an1, an2) {
		t.Fatal("baked animations differ between identical runs")
	}
}

// TestLoopLockWindowsRepeat checks that a contact near either end of a looping clip pins its first and last frames alike, wherever the windows lie.
func TestLoopLockWindowsRepeat(t *testing.T) {
	const last = 31
	times := animcore.FrameTimes(last/30., 30)
	travel := math3d.Vec3{Z: 1}
	for start := range 5 {
		for gap := range 6 {
			wins := []animcore.FootLockWindow{
				{StartFrame: start, EndFrame: start + 2, StartTime: times[start], EndTime: times[start+2]},
				{StartFrame: 15, EndFrame: last - gap, StartTime: times[15], EndTime: times[last-gap], Anchor: [3]float64{0, 0, 1}},
			}
			looped := loopLockWindows(wins, times, travel, math3d.Vec3{})
			w0, i0 := footLockWeight(0, looped, 3)
			w1, i1 := footLockWeight(last, looped, 3)
			if math.Abs(w0-w1) > 1e-12 {
				t.Errorf("contacts from frame %d and to %d: frame 0 is pinned by %g and frame %d by %g", start, last-gap, w0, last, w1)
				continue
			}
			if w0 > 0 && math.Abs(looped[i1].Anchor[2]-looped[i0].Anchor[2]-1) > 1e-6 {
				t.Errorf("contacts from frame %d and to %d: the anchors of frames 0 and %d are %g and %g m along, want the clip's travel of 1 m between them", start, last-gap, last, looped[i0].Anchor[2], looped[i1].Anchor[2])
			}
		}
	}
}
