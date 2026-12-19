package animimport

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// makeMotionMatchTestDoc creates a humanoid rig (Hips, Spine, LeftFoot, RightFoot) with three clips:
//   - walk: 1.0s straight forward (+Z) at 1.2 m/s, left foot planted [0, 0.5], right foot planted [0.5, 1.0].
//   - run: 1.0s straight forward (+Z) at 2.4 m/s, same left/right foot phase as walk so transitions align by phase.
//   - turn: 1.0s walking forward while turning +90 deg around Y.
//
// yawOffset rotates the entire clip's world motion around Y to test root-facing invariance.
func makeMotionMatchTestDoc(t *testing.T, yawOffset float64) *gltf.Document {
	t.Helper()
	nodes := []gltf.Node{
		{Name: "Hips", Children: []int{1, 2, 3}, Translation: math3d.Vec3{Y: 0.9}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
		{Name: "Spine", Translation: math3d.Vec3{Y: 0.3}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
		{Name: "LeftFoot", Translation: math3d.Vec3{X: -0.15, Y: -0.85, Z: 0}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
		{Name: "RightFoot", Translation: math3d.Vec3{X: 0.15, Y: -0.85, Z: 0}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
	}

	buildGaitClip := func(name string, speed, turnRad float64) gltf.Animation {
		const steps = 30
		dur := 1.0
		times := make([]float32, steps+1)
		var hipsPos, hipsRot, leftPos, rightPos []float32
		for k := 0; k <= steps; k++ {
			tSec := dur * float64(k) / float64(steps)
			times[k] = float32(tSec)
			yaw := yawOffset + turnRad*(tSec/dur)
			qHips := animcore.RotY(yaw)

			// Hips moves along its rotated forward (+Z) axis.
			var hx, hz float64
			if math.Abs(turnRad) < 1e-6 {
				dist := speed * tSec
				hx = dist * math.Sin(yaw)
				hz = dist * math.Cos(yaw)
			} else {
				// Circular arc of constant forward speed and constant yaw rate.
				omega := turnRad / dur
				r := speed / omega
				hx = r * (math.Cos(yawOffset) - math.Cos(yaw))
				hz = r * (math.Sin(yaw) - math.Sin(yawOffset))
			}
			hy := 0.9
			hipsPos = append(hipsPos, float32(hx), float32(hy), float32(hz))
			hipsRot = append(hipsRot, qHips.X, qHips.Y, qHips.Z, qHips.W)

			// Feet in local space of Hips:
			// First half [0, 0.5]: Left foot planted in world (local Z drifts backward at -speed), Right foot swings forward and lifts +0.18m.
			// Second half [0.5, 1.0]: Right foot planted in world, Left foot swings forward and lifts +0.18m.
			var ly, lz, ry, rz float64
			if tSec <= 0.5 {
				u := tSec / 0.5
				// Left planted: world pos stays near (0, 0.05, 0.25*speed) -> local Z goes from +0.25*speed to -0.25*speed.
				ly = -0.85
				lz = (0.25 - 0.5*u) * speed
				// Right swinging: lifts in arc and moves forward.
				ry = -0.85 + 0.18*math.Sin(u*math.Pi)
				rz = (-0.25 + 0.5*u) * speed
			} else {
				u := (tSec - 0.5) / 0.5
				// Left swinging.
				ly = -0.85 + 0.18*math.Sin(u*math.Pi)
				lz = (-0.25 + 0.5*u) * speed
				// Right planted.
				ry = -0.85
				rz = (0.25 - 0.5*u) * speed
			}
			leftPos = append(leftPos, -0.15, float32(ly), float32(lz))
			rightPos = append(rightPos, 0.15, float32(ry), float32(rz))
		}
		return gltf.Animation{
			Name:     name,
			Duration: float32(dur),
			Channels: []gltf.AnimationChannel{
				{TargetNode: 0, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: hipsPos, Stride: 3},
				{TargetNode: 0, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: hipsRot, Stride: 4},
				{TargetNode: 2, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: leftPos, Stride: 3},
				{TargetNode: 3, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: rightPos, Stride: 3},
			},
		}
	}

	return &gltf.Document{
		Nodes: nodes,
		Skins: []gltf.Skin{{Joints: []int{0, 1, 2, 3}}},
		Animations: []gltf.Animation{
			buildGaitClip("walk", 1.2, 0),
			buildGaitClip("run", 2.4, 0),
			buildGaitClip("turn", 1.2, math.Pi/2),
		},
	}
}

func TestMotionMatchBuildDatabase(t *testing.T) {
	doc := makeMotionMatchTestDoc(t, 0)
	db, rep, err := animrootmotion.BuildMotionDatabase(doc, animclipedit.MotionDatabaseOptions{
		Clips: []string{"walk", "run", "turn"},
		FPS:   30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if db.Version != 1 || db.FPS != 30 {
		t.Fatalf("unexpected db header: version=%d fps=%d", db.Version, db.FPS)
	}
	if db.HipsBone != "Hips" || db.LeftFootBone != "LeftFoot" || db.RightFootBone != "RightFoot" {
		t.Fatalf("unexpected resolved bones: hips=%q left=%q right=%q", db.HipsBone, db.LeftFootBone, db.RightFootBone)
	}
	if len(db.Clips) != 3 || rep.TotalFrames != len(db.Frames) || rep.FeatureDim != animclipedit.MotionFeatureDim {
		t.Fatalf("unexpected clip/frame counts: clips=%d frames=%d rep=%+v", len(db.Clips), len(db.Frames), rep)
	}
	if len(db.Normalization.Mean) != animclipedit.MotionFeatureDim || len(db.Normalization.Std) != animclipedit.MotionFeatureDim || len(db.Normalization.Features) != animclipedit.MotionFeatureDim {
		t.Fatalf("normalization length mismatch: mean=%d std=%d names=%d", len(db.Normalization.Mean), len(db.Normalization.Std), len(db.Normalization.Features))
	}
	for i, s := range db.Normalization.Std {
		if s <= 0 || math.IsNaN(s) || math.IsInf(s, 0) {
			t.Fatalf("invalid std[%d]=%g", i, s)
		}
	}

	// Inspect walk frames: at t=0.25 (frame ~7-8), left foot is planted and right foot is lifted & swinging.
	walkStart := db.Clips[0].StartIndex
	fLeftPlant := db.Frames[walkStart+7]
	if !fLeftPlant.LeftContact || fLeftPlant.RightContact {
		t.Errorf("walk@%.3fs expected LeftContact=true RightContact=false, got L=%v R=%v (lPos=%v rPos=%v lVel=%v rVel=%v)",
			fLeftPlant.Time, fLeftPlant.LeftContact, fLeftPlant.RightContact,
			fLeftPlant.LeftFootPos, fLeftPlant.RightFootPos, fLeftPlant.LeftFootVel, fLeftPlant.RightFootVel)
	}
	if math.Abs(fLeftPlant.HipVel.Linear[2]-1.2) > 0.05 {
		t.Errorf("walk@%.3fs expected hip forward vel ~1.2 m/s, got %v", fLeftPlant.Time, fLeftPlant.HipVel.Linear)
	}
	// Future trajectory at +0.2s, +0.4s, +0.6s should move forward along +Z at 1.2 m/s.
	for i, dt := range []float64{0.2, 0.4, 0.6} {
		tr := fLeftPlant.FutureTrajectory[i]
		if tr.DT != dt {
			t.Errorf("traj[%d].DT=%g, want %g", i, tr.DT, dt)
		}
		wantZ := 1.2 * dt
		if math.Abs(tr.Offset[1]-wantZ) > 0.05 || math.Abs(tr.Offset[0]) > 0.02 {
			t.Errorf("walk traj[%d] (+%.1fs) offset=%v, want ~[0, %.3f]", i, dt, tr.Offset, wantZ)
		}
	}

	// At t=0.75 (frame ~22-23), right foot is planted and left foot is swinging.
	fRightPlant := db.Frames[walkStart+22]
	if fRightPlant.LeftContact || !fRightPlant.RightContact {
		t.Errorf("walk@%.3fs expected LeftContact=false RightContact=true, got L=%v R=%v",
			fRightPlant.Time, fRightPlant.LeftContact, fRightPlant.RightContact)
	}

	// Turn clip should have positive yaw angular velocity (~pi/2 rad/s) and positive future yaw deltas.
	turnStart := db.Clips[2].StartIndex
	fTurn := db.Frames[turnStart+5]
	if math.Abs(fTurn.HipVel.Yaw-math.Pi/2) > 0.1 {
		t.Errorf("turn@%.3fs expected yawVel ~%.3f rad/s, got %g", fTurn.Time, math.Pi/2, fTurn.HipVel.Yaw)
	}
	if fTurn.FutureTrajectory[2].YawDelta <= fTurn.FutureTrajectory[0].YawDelta || fTurn.FutureTrajectory[0].YawDelta <= 0.2 {
		t.Errorf("turn future yaw deltas should increase positively: %+v", fTurn.FutureTrajectory)
	}
}

func TestMotionMatchRotationInvariance(t *testing.T) {
	doc0 := makeMotionMatchTestDoc(t, 0)
	doc90 := makeMotionMatchTestDoc(t, math.Pi/2)

	db0, _, err := animrootmotion.BuildMotionDatabase(doc0, animclipedit.MotionDatabaseOptions{Clips: []string{"walk"}, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	db90, _, err := animrootmotion.BuildMotionDatabase(doc90, animclipedit.MotionDatabaseOptions{Clips: []string{"walk"}, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	if len(db0.Frames) != len(db90.Frames) {
		t.Fatalf("frame count mismatch: %d vs %d", len(db0.Frames), len(db90.Frames))
	}
	for k := range db0.Frames {
		v0 := db0.Frames[k].FeatureVector()
		v90 := db90.Frames[k].FeatureVector()
		for i := range v0 {
			if math.Abs(v0[i]-v90[i]) > 1e-3 {
				t.Fatalf("frame %d feature %s not rotation-invariant: %g vs %g", k, animclipedit.MotionFeatureNames[i], v0[i], v90[i])
			}
		}
		if db0.Frames[k].LeftContact != db90.Frames[k].LeftContact || db0.Frames[k].RightContact != db90.Frames[k].RightContact {
			t.Fatalf("frame %d contact mismatch across yaw rotation", k)
		}
	}
}

func TestMotionMatchSearchSelfAndCrossClip(t *testing.T) {
	doc := makeMotionMatchTestDoc(t, 0)

	// 1. Self-query at exact sampled frame (frame 9 of 30fps = 0.3s) must return cost == 0.
	selfRep, err := animrootmotion.SearchMotionTransitions(doc, animclipedit.MotionSearchOptions{
		FromClip: "walk",
		At:       0.3,
		ToClips:  []string{"walk"},
		Top:      5,
		FPS:      30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(selfRep.Matches) != 5 {
		t.Fatalf("expected 5 matches, got %d", len(selfRep.Matches))
	}
	best := selfRep.Matches[0]
	if best.Clip != "walk" || best.Frame != 9 || best.Cost != 0 || best.PoseCost != 0 || best.VelCost != 0 || !best.ContactMatch {
		t.Fatalf("expected exact self-match at frame 9 with zero cost, got %+v", best)
	}

	// 2. Cross-clip query walk@0.25s (left foot planted) -> run should pick a left-foot-planted frame in run.
	crossRep, err := animrootmotion.SearchMotionTransitions(doc, animclipedit.MotionSearchOptions{
		FromClip: "walk",
		At:       0.25,
		ToClips:  []string{"run"},
		Top:      3,
		FPS:      30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(crossRep.Matches) != 3 {
		t.Fatalf("expected 3 matches, got %d", len(crossRep.Matches))
	}
	topRun := crossRep.Matches[0]
	if topRun.Clip != "run" || !topRun.ContactMatch || !topRun.LeftContact || topRun.RightContact {
		t.Fatalf("expected left-planted contact match in run, got %+v (query: L=%v R=%v)", topRun, crossRep.Query.LeftContact, crossRep.Query.RightContact)
	}
	if topRun.Time < 0.05 || topRun.Time > 0.5 {
		t.Errorf("expected transition into run's left-stance phase [0.05, 0.5], got t=%.3fs", topRun.Time)
	}
	// Matches must be sorted by non-decreasing cost.
	for i := 1; i < len(crossRep.Matches); i++ {
		if crossRep.Matches[i].Cost < crossRep.Matches[i-1].Cost {
			t.Errorf("matches not sorted: %+v", crossRep.Matches)
		}
	}

	// 3. Pre-built database JSON round-trip and deterministic repeat search.
	db, _, err := animrootmotion.BuildMotionDatabase(doc, animclipedit.MotionDatabaseOptions{Clips: []string{"all"}, FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(db)
	if err != nil {
		t.Fatal(err)
	}
	var loaded animclipedit.MotionDatabase
	if err := json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	rep1, err := animrootmotion.SearchMotionTransitions(doc, animclipedit.MotionSearchOptions{
		FromClip: "walk",
		At:       0.25,
		ToClips:  []string{"run", "turn"},
		Top:      5,
		Database: &loaded,
	})
	if err != nil {
		t.Fatal(err)
	}
	rep2, err := animrootmotion.SearchMotionTransitions(doc, animclipedit.MotionSearchOptions{
		FromClip: "walk",
		At:       0.25,
		ToClips:  []string{"run", "turn"},
		Top:      5,
		Database: &loaded,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rep1, rep2) {
		t.Fatal("motion matching search is not deterministic across identical runs")
	}
}

func TestMotionMatchErrors(t *testing.T) {
	doc := makeMotionMatchTestDoc(t, 0)
	if _, _, err := animrootmotion.BuildMotionDatabase(doc, animclipedit.MotionDatabaseOptions{FPS: -1}); err == nil {
		t.Error("expected error for negative fps")
	}
	if _, _, err := animrootmotion.BuildMotionDatabase(doc, animclipedit.MotionDatabaseOptions{Clips: []string{"missing"}, FPS: 30}); err == nil {
		t.Error("expected error for missing clip")
	}
	if _, err := animrootmotion.SearchMotionTransitions(doc, animclipedit.MotionSearchOptions{FromClip: "walk", At: -0.1, ToClips: []string{"run"}, FPS: 30}); err == nil {
		t.Error("expected error for negative -at")
	}
	if _, err := animrootmotion.SearchMotionTransitions(doc, animclipedit.MotionSearchOptions{FromClip: "walk", At: 5.0, ToClips: []string{"run"}, FPS: 30}); err == nil {
		t.Error("expected error for -at past duration")
	}
	if _, err := animrootmotion.SearchMotionTransitions(doc, animclipedit.MotionSearchOptions{FromClip: "walk", At: 0.2, ToClips: []string{"run"}, Top: -1, FPS: 30}); err == nil {
		t.Error("expected error for invalid -top")
	}
}
