package animimport

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func makeEventBlendTestDoc(t *testing.T) *gltf.Document {
	t.Helper()
	doc := makeMotionMatchTestDoc(t, 0)

	// Attach initial gameplay events to walk and run clips.
	doc.Animations[0].Extras = json.RawMessage(`{"events":[{"time":0.05,"name":"footstep_l"},{"time":0.55,"name":"footstep_r"}]}`)
	// Make run 0.6s long by scaling its channel timestamps so weighted-average duration is distinct from 1.0s.
	doc.Animations[1].Duration = 0.6
	for i := range doc.Animations[1].Channels {
		times := append([]float32(nil), doc.Animations[1].Channels[i].Times...)
		for k := range times {
			times[k] *= 0.6
		}
		doc.Animations[1].Channels[i].Times = times
	}
	doc.Animations[1].Extras = json.RawMessage(`{"events":[{"time":0.03,"name":"footstep_l"},{"time":0.33,"name":"footstep_r"},{"time":0.45,"name":"whoosh","payload":"fast"}]}`)

	// Add a static idle clip (1.2s, feet never lift) and a 4th strafe clip (0.8s).
	idleTimes := []float32{0, 0.6, 1.2}
	idleHips := []float32{
		0, 0.9, 0,
		0, 0.91, 0,
		0, 0.9, 0,
	}
	doc.Animations = append(doc.Animations, gltf.Animation{
		Name:     "idle",
		Duration: 1.2,
		Channels: []gltf.AnimationChannel{
			{TargetNode: 0, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: idleTimes, Values: idleHips, Stride: 3},
		},
	})

	strafeTimes := []float32{0, 0.4, 0.8}
	strafeHips := []float32{
		0, 0.9, 0,
		0.4, 0.9, 0,
		0.8, 0.9, 0,
	}
	doc.Animations = append(doc.Animations, gltf.Animation{
		Name:     "strafe",
		Duration: 0.8,
		Channels: []gltf.AnimationChannel{
			{TargetNode: 0, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: strafeTimes, Values: strafeHips, Stride: 3},
		},
		Extras: json.RawMessage(`{"events":[{"time":0.2,"name":"strafe_mark"}]}`),
	})
	return doc
}

func TestClipEventsParseAndEdit(t *testing.T) {
	specs, err := ParseEventSpecs("0.25:hit_start, 0.40:hit_end:heavy", 30)
	if err != nil {
		t.Fatalf("ParseEventSpecs: %v", err)
	}
	if len(specs) != 2 || specs[0].Time != 0.25 || specs[0].Name != "hit_start" || specs[1].Payload != "heavy" {
		t.Fatalf("unexpected specs: %+v", specs)
	}
	for _, bad := range []string{"", "0.25", "-0.1:neg", "abc:hit", "0.2:"} {
		if _, err := ParseEventSpecs(bad, 30); err == nil {
			t.Errorf("ParseEventSpecs(%q) unexpectedly succeeded", bad)
		}
	}

	doc := makeEventBlendTestDoc(t)

	// 1. Read-only inspection.
	_, roRep, err := EditClipEvents(doc, ClipEventsOptions{Clip: "walk", ReadOnly: true})
	if err != nil {
		t.Fatalf("EditClipEvents read-only: %v", err)
	}
	if roRep.BeforeCount != 2 || roRep.AfterCount != 2 || len(roRep.Events) != 2 {
		t.Fatalf("unexpected read-only report: %+v", roRep)
	}
	if roRep.Events[0].Name != "footstep_l" || roRep.Events[1].Name != "footstep_r" {
		t.Fatalf("unexpected read-only events: %+v", roRep.Events)
	}

	// 2. Add, remove, and shift (with clamping to [0, duration]).
	an, rep, err := EditClipEvents(doc, ClipEventsOptions{
		Clip:   "walk",
		Remove: []string{"footstep_r"},
		Shift:  0.10,
		Add: []ClipEventSpec{
			{Time: 0.25, Name: "hit_start"},
			{Time: 5.00, Name: "clamped_end"},
		},
		FPS: 30,
	})
	if err != nil {
		t.Fatalf("EditClipEvents mutate: %v", err)
	}
	if rep.BeforeCount != 2 || rep.Removed != 1 || rep.Added != 2 || rep.AfterCount != 3 {
		t.Fatalf("unexpected mutate counts: %+v", rep)
	}
	if len(an.Events) != 3 {
		t.Fatalf("want 3 events, got %+v", an.Events)
	}
	// footstep_l shifted from 0.05 -> 0.15; hit_start at 0.25; clamped_end clamped to 1.0.
	if math.Abs(float64(an.Events[0].Time)-0.15) > 1e-4 || an.Events[0].Name != "footstep_l" {
		t.Errorf("event[0] = %+v, want footstep_l@0.15", an.Events[0])
	}
	if math.Abs(float64(an.Events[1].Time)-0.25) > 1e-4 || an.Events[1].Name != "hit_start" {
		t.Errorf("event[1] = %+v, want hit_start@0.25", an.Events[1])
	}
	if math.Abs(float64(an.Events[2].Time)-1.0) > 1e-4 || an.Events[2].Name != "clamped_end" {
		t.Errorf("event[2] = %+v, want clamped_end@1.0", an.Events[2])
	}

	// 3. Clear all events.
	anClear, clearRep, err := EditClipEvents(doc, ClipEventsOptions{Clip: "walk", Clear: true, FPS: 30})
	if err != nil {
		t.Fatalf("EditClipEvents clear: %v", err)
	}
	if clearRep.BeforeCount != 2 || clearRep.Removed != 2 || clearRep.AfterCount != 0 || len(anClear.Events) != 0 {
		t.Fatalf("unexpected clear report: %+v", clearRep)
	}
}

func TestAutoFootstepsWalkRunIdle(t *testing.T) {
	doc := makeEventBlendTestDoc(t)

	// Walk clip: clear existing events and auto-detect footsteps.
	anWalk, walkRep, err := EditClipEvents(doc, ClipEventsOptions{
		Clip:          "walk",
		Clear:         true,
		AutoFootsteps: true,
		FPS:           30,
	})
	if err != nil {
		t.Fatalf("auto-footsteps walk: %v", err)
	}
	if walkRep.LeftFootBone != "LeftFoot" || walkRep.RightFootBone != "RightFoot" {
		t.Fatalf("unexpected foot bones: L=%q R=%q", walkRep.LeftFootBone, walkRep.RightFootBone)
	}
	if walkRep.DetectedFootsteps == 0 || len(anWalk.Events) == 0 {
		t.Fatalf("expected detected footsteps on walk, got %+v", walkRep)
	}
	// In makeMotionMatchTestDoc, RightFoot swings during [0, 0.5] and plants at t=0.5.
	var foundRight bool
	for _, ev := range anWalk.Events {
		if ev.Name == "footstep_r" && math.Abs(float64(ev.Time)-0.5) <= 0.12 {
			foundRight = true
		}
	}
	if !foundRight {
		t.Errorf("expected footstep_r near 0.5s, got %+v", anWalk.Events)
	}

	// Idle clip: feet never lift, so auto-footsteps must detect 0 footsteps.
	anIdle, idleRep, err := EditClipEvents(doc, ClipEventsOptions{
		Clip:          "idle",
		AutoFootsteps: true,
		FPS:           30,
	})
	if err != nil {
		t.Fatalf("auto-footsteps idle: %v", err)
	}
	if idleRep.DetectedFootsteps != 0 || len(anIdle.Events) != 0 {
		t.Errorf("expected 0 footsteps on idle, got %+v", anIdle.Events)
	}
}

func TestBlend2DWeightedQuatMarkley(t *testing.T) {
	// 1. Hemisphere invariance: averaging q and -q must yield ±q, not zero.
	q := animcore.RotY(math.Pi / 3)
	qNeg := math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
	avg := weightedAvgQuatMarkley([]math3d.Quat{q, qNeg}, []float64{0.5, 0.5})
	if math.Abs(float64(avg.Dot(q))) < 0.9999 {
		t.Fatalf("Markley antipodal invariance failed: got %+v, want ±%+v", avg, q)
	}

	// 2. Two-quaternion blend at 50/50 matches midpoint rotation (45 deg between 0 and 90 deg).
	q0 := math3d.QuatIdentity()
	q90 := animcore.RotY(math.Pi / 2)
	qMid := weightedAvgQuatMarkley([]math3d.Quat{q0, q90}, []float64{0.5, 0.5})
	wantMid := animcore.RotY(math.Pi / 4)
	if math.Abs(float64(qMid.Dot(wantMid))) < 0.9999 {
		t.Fatalf("Markley 50/50 midpoint = %+v, want %+v", qMid, wantMid)
	}

	// 3. Four-quaternion symmetric blend around Y (-30, -10, +10, +30 deg) averages to identity.
	qSym := weightedAvgQuatMarkley(
		[]math3d.Quat{animcore.RotY(-math.Pi / 6), animcore.RotY(-math.Pi / 18), animcore.RotY(math.Pi / 18), animcore.RotY(math.Pi / 6)},
		[]float64{0.25, 0.25, 0.25, 0.25},
	)
	if math.Abs(float64(qSym.Dot(math3d.QuatIdentity()))) < 0.9999 {
		t.Fatalf("Markley symmetric 4-quat average = %+v, want identity", qSym)
	}
}

func TestBlend2DMultiClipSynthesis(t *testing.T) {
	inputs, err := ParseBlend2DInputs("walk:0.5, run:0.5")
	if err != nil {
		t.Fatalf("ParseBlend2DInputs: %v", err)
	}
	if len(inputs) != 2 || inputs[0].Clip != "walk" || inputs[1].Weight != 0.5 {
		t.Fatalf("unexpected parsed inputs: %+v", inputs)
	}
	for _, bad := range []string{"", "walk:1", "a:1,b:1,c:1,d:1,e:1", "walk:0,run:0", "walk:-1,run:1", "walk"} {
		if _, err := ParseBlend2DInputs(bad); err == nil {
			t.Errorf("ParseBlend2DInputs(%q) unexpectedly succeeded", bad)
		}
	}

	doc := makeEventBlendTestDoc(t)

	// 1. Two-clip 50/50 blend of walk (1.0s) and run (0.6s) -> weighted duration 0.8s.
	an1, rep1, err := BlendClips2D(doc, Blend2DOptions{
		Inputs: []Blend2DInput{
			{Clip: "walk", Weight: 0.5},
			{Clip: "run", Weight: 0.5},
		},
		FPS: 30,
	})
	if err != nil {
		t.Fatalf("BlendClips2D 2-clip: %v", err)
	}
	if math.Abs(rep1.Duration-0.8) > 1e-5 {
		t.Fatalf("blended duration = %v, want 0.8", rep1.Duration)
	}
	if rep1.Frames != len(an1.Times) || rep1.Frames < 20 {
		t.Fatalf("unexpected frame count: %+v", rep1)
	}
	// Verify events merged and scaled: walk footstep_l (u=0.05) + run footstep_l (u=0.05) -> 0.04s;
	// footstep_r (u=0.55) -> 0.44s; whoosh (u=0.75) -> 0.60s.
	if len(an1.Events) != 3 {
		t.Fatalf("expected 3 merged events (footstep_l, footstep_r, whoosh), got %+v", an1.Events)
	}
	if an1.Events[0].Name != "footstep_l" || math.Abs(float64(an1.Events[0].Time)-0.04) > 1e-3 {
		t.Errorf("event[0] = %+v, want footstep_l@0.04", an1.Events[0])
	}
	if an1.Events[1].Name != "footstep_r" || math.Abs(float64(an1.Events[1].Time)-0.44) > 1e-3 {
		t.Errorf("event[1] = %+v, want footstep_r@0.44", an1.Events[1])
	}
	if an1.Events[2].Name != "whoosh" || math.Abs(float64(an1.Events[2].Time)-0.60) > 1e-3 {
		t.Errorf("event[2] = %+v, want whoosh@0.60", an1.Events[2])
	}

	// Verify quaternion hemisphere continuity on all rotation channels.
	for _, ch := range an1.Channels {
		if ch.Path != "rotation" {
			continue
		}
		for k := 1; k < len(ch.Values)/4; k++ {
			p := math3d.Quat{X: ch.Values[4*(k-1)], Y: ch.Values[4*(k-1)+1], Z: ch.Values[4*(k-1)+2], W: ch.Values[4*(k-1)+3]}
			c := math3d.Quat{X: ch.Values[4*k], Y: ch.Values[4*k+1], Z: ch.Values[4*k+2], W: ch.Values[4*k+3]}
			if p.Dot(c) < 0 {
				t.Errorf("rotation channel node %d has hemisphere flip at frame %d", ch.Node, k)
			}
		}
	}

	// 2. Determinism check: identical call must yield identical output.
	an2, rep2, err := BlendClips2D(doc, Blend2DOptions{
		Inputs: []Blend2DInput{
			{Clip: "walk", Weight: 0.5},
			{Clip: "run", Weight: 0.5},
		},
		FPS: 30,
	})
	if err != nil {
		t.Fatalf("BlendClips2D repeat: %v", err)
	}
	if !reflect.DeepEqual(an1, an2) || !reflect.DeepEqual(rep1, rep2) {
		t.Fatal("BlendClips2D output is not deterministic")
	}

	// 3. Four-clip blend with unnormalized weights (2, 1, 1, 1 -> 0.4, 0.2, 0.2, 0.2).
	// Expected duration: 0.4*1.0 + 0.2*0.6 + 0.2*1.2 + 0.2*0.8 = 0.4 + 0.12 + 0.24 + 0.16 = 0.92s.
	_, rep4, err := BlendClips2D(doc, Blend2DOptions{
		Inputs: []Blend2DInput{
			{Clip: "walk", Weight: 2},
			{Clip: "run", Weight: 1},
			{Clip: "idle", Weight: 1},
			{Clip: "strafe", Weight: 1},
		},
		FPS: 30,
	})
	if err != nil {
		t.Fatalf("BlendClips2D 4-clip: %v", err)
	}
	if math.Abs(rep4.Duration-0.92) > 1e-5 {
		t.Fatalf("4-clip blended duration = %v, want 0.92", rep4.Duration)
	}
	if math.Abs(rep4.Inputs[0].Weight-0.4) > 1e-5 || math.Abs(rep4.Inputs[3].Weight-0.2) > 1e-5 {
		t.Fatalf("unexpected normalized weights: %+v", rep4.Inputs)
	}
}
