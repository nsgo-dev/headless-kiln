package animconstraints

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestFCurveStepped(t *testing.T) {
	doc := makeNLATestDoc(t)
	an, rep, err := animrootmotion.ApplyFCurve(doc, animbvh.FCurveOptions{
		Clip: "base",
		FPS:  30,
		Step: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Step != 3 || rep.Duration != 1.0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if len(an.Events) != 1 || an.Events[0].Name != "step_l" {
		t.Fatalf("events not preserved: %+v", an.Events)
	}
	if rep.KeysAfter >= rep.KeysBefore {
		t.Fatalf("expected stepped to reduce keys: before=%d after=%d", rep.KeysBefore, rep.KeysAfter)
	}
	for _, ch := range an.Channels {
		if ch.Interpolation != "STEP" {
			t.Errorf("channel node=%d path=%s expected STEP interpolation, got %q", ch.Node, ch.Path, ch.Interpolation)
		}
		if len(ch.Times) == 0 || math.Abs(float64(ch.Times[len(ch.Times)-1]-1.0)) > 1e-4 {
			t.Errorf("channel node=%d path=%s did not preserve end time 1.0: %v", ch.Node, ch.Path, ch.Times)
		}
	}
	assertHemisphereContinuity(t, an)
}

func TestFCurveNoiseDeterministic(t *testing.T) {
	doc := makeNLATestDoc(t)
	opts := animbvh.FCurveOptions{
		Clip:         "base",
		Mask:         "upper_body",
		MaskChildren: true,
		FPS:          20,
		Noise:        5.0,
		NoiseFreq:    3.0,
		NoiseSeed:    42,
	}
	a1, rep1, err := animrootmotion.ApplyFCurve(doc, opts)
	if err != nil {
		t.Fatal(err)
	}
	a2, _, err := animrootmotion.ApplyFCurve(doc, opts)
	if err != nil {
		t.Fatal(err)
	}
	// Bit-exact determinism for identical seed.
	if len(a1.Channels) != len(a2.Channels) {
		t.Fatalf("channel count mismatch: %d vs %d", len(a1.Channels), len(a2.Channels))
	}
	for i := range a1.Channels {
		if !slices.Equal(a1.Channels[i].Values, a2.Channels[i].Values) {
			t.Fatalf("noise not deterministic on channel %d (%s)", a1.Channels[i].Node, a1.Channels[i].Path)
		}
	}
	if rep1.Noise != 5.0 || rep1.NoiseFreq != 3.0 || rep1.NoiseSeed != 42 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	assertHemisphereContinuity(t, a1)

	// Different seed must produce different output.
	opts.NoiseSeed = 99
	a3, _, err := animrootmotion.ApplyFCurve(doc, opts)
	if err != nil {
		t.Fatal(err)
	}
	s1, ok1 := findChannel(a1, 1, "rotation")
	s3, ok3 := findChannel(a3, 1, "rotation")
	if !ok1 || !ok3 || slices.Equal(s1.Values, s3.Values) {
		t.Fatal("different noise seeds should produce different spine rotation curves")
	}

	// Unmasked LeftUpperLeg (node 11) must remain identical to base (0 -> 40 deg X).
	legCh, ok := findChannel(a1, 11, "rotation")
	if !ok {
		t.Fatal("missing LeftUpperLeg rotation channel")
	}
	last := len(a1.Times) - 1
	if errDeg := quatAngleDeg(animbvh.ReadQuat(legCh.Values, last), animcore.RotX(40*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("unmasked leg perturbed by noise: %g deg", errDeg)
	}
}

func TestFCurveSmooth(t *testing.T) {
	doc := makeNLATestDoc(t)
	// Build a noisy 1s clip at 30fps with alternating +/-15 deg rotation and +/-0.2m translation jitter.
	times := make([]float32, 31)
	posVals := make([]float32, 0, 31*3)
	rotVals := make([]float32, 0, 31*4)
	for k := range 31 {
		times[k] = float32(k) / 30.0
		sign := 1.0
		if k%2 == 1 {
			sign = -1.0
		}
		if k == 0 || k == 30 {
			sign = 0
		}
		posVals = append(posVals, float32(0.2*sign), 1.0, 0)
		q := animcore.RotY(sign * 15 * math.Pi / 180).Norm()
		rotVals = append(rotVals, q.X, q.Y, q.Z, q.W)
	}
	doc.Animations = append(doc.Animations, gltf.Animation{
		Name:     "noisy",
		Duration: 1.0,
		Channels: []gltf.AnimationChannel{
			{TargetNode: 0, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: posVals, Stride: 3},
			{TargetNode: 1, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: rotVals, Stride: 4},
		},
	})

	an, rep, err := animrootmotion.ApplyFCurve(doc, animbvh.FCurveOptions{
		Clip:         "noisy",
		FPS:          30,
		Smooth:       3,
		SmoothWindow: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Smooth != 3 || rep.SmoothWindow != 5 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	assertHemisphereContinuity(t, an)

	// Measure max frame-to-frame jump before vs after smoothing.
	posCh, ok := findChannel(an, 0, "translation")
	if !ok {
		t.Fatal("missing Hips translation channel")
	}
	var maxPosJump float64
	for k := 1; k < len(an.Times); k++ {
		d := float64(animbvh.ReadVec3(posCh.Values, k).Sub(animbvh.ReadVec3(posCh.Values, k-1)).Len())
		maxPosJump = max(maxPosJump, d)
	}
	if maxPosJump >= 0.1 {
		t.Errorf("smoothing did not reduce translation jitter enough: maxJump=%g (raw was 0.4)", maxPosJump)
	}

	rotCh, ok := findChannel(an, 1, "rotation")
	if !ok {
		t.Fatal("missing Spine rotation channel")
	}
	var maxRotJump float64
	for k := 1; k < len(an.Times); k++ {
		d := quatAngleDeg(animbvh.ReadQuat(rotCh.Values, k), animbvh.ReadQuat(rotCh.Values, k-1))
		maxRotJump = max(maxRotJump, d)
	}
	if maxRotJump >= 5.0 {
		t.Errorf("smoothing did not reduce rotation jitter enough: maxJump=%g deg (raw was 30 deg)", maxRotJump)
	}

	// Endpoints preserved.
	if animbvh.ReadVec3(posCh.Values, 0).X != 0 || animbvh.ReadVec3(posCh.Values, len(an.Times)-1).X != 0 {
		t.Errorf("smoothing drifted endpoints")
	}
}

func TestFCurveSimplifyRDP(t *testing.T) {
	doc := makeNLATestDoc(t)

	// 1. Pure linear clip ("base") sampled at 30fps (31 keys/channel) should decimate to 2 keys per channel!
	anLin, repLin, err := animrootmotion.ApplyFCurve(doc, animbvh.FCurveOptions{
		Clip:     "base",
		FPS:      30,
		Simplify: 0.05,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertHemisphereContinuity(t, anLin)
	for _, ch := range anLin.Channels {
		if len(ch.Times) != 2 {
			t.Errorf("linear channel node=%d path=%s expected 2 keys after RDP, got %d", ch.Node, ch.Path, len(ch.Times))
		}
	}
	if repLin.KeysAfter >= repLin.KeysBefore/5 {
		t.Errorf("expected dramatic key reduction on linear clip: before=%d after=%d", repLin.KeysBefore, repLin.KeysAfter)
	}

	// 2. Curved sinusoidal clip: decimate with tol=1.0 (deg for rotation, units for translation) and verify max error <= tol.
	times := make([]float32, 61)
	rotVals := make([]float32, 0, 61*4)
	for k := range 61 {
		tf := float64(k) / 30.0
		times[k] = float32(tf)
		ang := 45.0 * math.Sin(math.Pi*tf) * math.Pi / 180.0
		q := animcore.RotX(ang).Norm()
		rotVals = append(rotVals, q.X, q.Y, q.Z, q.W)
	}
	doc.Animations = append(doc.Animations, gltf.Animation{
		Name:     "sine",
		Duration: 2.0,
		Channels: []gltf.AnimationChannel{
			{TargetNode: 1, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: rotVals, Stride: 4},
		},
	})

	const tol = 1.0
	anSin, repSin, err := animrootmotion.ApplyFCurve(doc, animbvh.FCurveOptions{
		Clip:     "sine",
		FPS:      30,
		Simplify: tol,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertHemisphereContinuity(t, anSin)
	if repSin.KeysAfter >= repSin.KeysBefore/2 {
		t.Errorf("expected at least 50%% key reduction on smooth sine wave: before=%d after=%d", repSin.KeysBefore, repSin.KeysAfter)
	}
	ch, ok := findChannel(anSin, 1, "rotation")
	if !ok {
		t.Fatal("missing simplified spine rotation channel")
	}
	// Evaluate decimated linear/SLERP curve at every original time and verify error <= tol + epsilon.
	for k := range 61 {
		tf := float32(k) / 30.0
		expected := animcore.RotX(45.0 * math.Sin(math.Pi*float64(tf)) * math.Pi / 180.0).Norm()
		// Find bracket in ch.Times
		idx := 0
		for idx+1 < len(ch.Times) && ch.Times[idx+1] < tf {
			idx++
		}
		var got math3d.Quat
		if idx+1 >= len(ch.Times) || ch.Times[idx+1] == ch.Times[idx] {
			got = animbvh.ReadQuat(ch.Values, idx)
		} else {
			u := (tf - ch.Times[idx]) / (ch.Times[idx+1] - ch.Times[idx])
			qa := animbvh.ReadQuat(ch.Values, idx).Norm()
			qb := animbvh.ReadQuat(ch.Values, idx+1).Norm()
			if qa.Dot(qb) < 0 {
				qb = math3d.Quat{X: -qb.X, Y: -qb.Y, Z: -qb.Z, W: -qb.W}
			}
			got = qa.Slerp(qb, u).Norm()
		}
		if errDeg := quatAngleDeg(got, expected); errDeg > tol+1e-2 {
			t.Errorf("t=%g: RDP error %g deg exceeds tolerance %g deg", tf, errDeg, tol)
		}
	}
}

func TestFCurveLimitRot(t *testing.T) {
	doc := makeNLATestDoc(t)
	lim, err := animbvh.ParseRotLimits("-10,10,-15,15,-20,20")
	if err != nil {
		t.Fatal(err)
	}
	// Apply rotation limits only to upper_body: Spine (20 deg Y in base) should clamp to 15 deg Y; LeftUpperLeg (40 deg X in base) stays 40 deg X.
	an, rep, err := animrootmotion.ApplyFCurve(doc, animbvh.FCurveOptions{
		Clip:         "base",
		Mask:         "upper_body",
		MaskChildren: true,
		FPS:          20,
		LimitRot:     &lim,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.LimitRot == nil || *rep.LimitRot != lim {
		t.Fatalf("unexpected limitRot in report: %+v", rep.LimitRot)
	}
	spineCh, ok := findChannel(an, 1, "rotation")
	if !ok {
		t.Fatal("missing Spine rotation channel")
	}
	const rad2deg = 180.0 / math.Pi
	for k := range len(an.Times) {
		rx, ry, rz := animbvh.ReadQuat(spineCh.Values, k).ToEulerXYZ()
		if math.Abs(float64(rx)*rad2deg) > 10.05 || math.Abs(float64(ry)*rad2deg) > 15.05 || math.Abs(float64(rz)*rad2deg) > 20.05 {
			t.Errorf("spine key %d exceeded limits: (%g, %g, %g) deg", k, rx*rad2deg, ry*rad2deg, rz*rad2deg)
		}
	}
	if errDeg := quatAngleDeg(animbvh.ReadQuat(spineCh.Values, 0), animcore.RotY(15*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("expected spine clamped to 15 deg Y, error=%g deg", errDeg)
	}

	// Unmasked LeftUpperLeg must remain 40 deg X at end.
	legCh, ok := findChannel(an, 11, "rotation")
	if !ok {
		t.Fatal("missing LeftUpperLeg rotation channel")
	}
	if errDeg := quatAngleDeg(animbvh.ReadQuat(legCh.Values, len(an.Times)-1), animcore.RotX(40*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("unmasked leg should not be clamped: error=%g deg", errDeg)
	}

	if _, err := animbvh.ParseRotLimits("10,-10,0,0,0,0"); err == nil {
		t.Error("expected error when min > max")
	}
	if _, err := animbvh.ParseRotLimits("0,10,0"); err == nil {
		t.Error("expected error when fewer than 6 values")
	}
}
