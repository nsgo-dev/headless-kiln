package animconstraints

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func assertLoopSeam(t *testing.T, name string, rp *animclipedit.RigPose, frames [][]math3d.Transform) {
	t.Helper()
	first := rp.Globals(frames[0])
	last := rp.Globals(frames[len(frames)-1])
	for j := range first {
		posErr, rotErr, _ := animbvh.TransformDelta(first[j], last[j])
		if posErr > 1e-4 || rotErr > 1e-2 {
			t.Errorf("%s loop seam on bone %s: posErr=%.5f rotErr=%.4f deg", name, rp.Rig.BoneName(j), posErr, rotErr)
		}
	}
}

func assertEventOnFrame(t *testing.T, name string, ev animcore.GaitEvent, fps int, totalFrames int) int {
	t.Helper()
	exact := ev.Time * float64(fps)
	idx := int(math.Round(exact))
	if math.Abs(exact-float64(idx)) > 1e-3 {
		t.Errorf("%s event %q at %.6f s is not aligned to %d fps (frame %.4f)", name, ev.Name, ev.Time, fps, exact)
	}
	if idx < 0 || idx >= totalFrames {
		t.Fatalf("%s event %q frame %d out of range [0, %d)", name, ev.Name, idx, totalFrames)
	}
	return idx
}

func TestAmbientActionStand(t *testing.T) {
	doc := vrmRig(t)
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	rp := animclipedit.NewRigPose(rig)
	for _, side := range []string{"", "left", "right"} {
		an, rep, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: animbvh.GaitStand, FPS: 30, Side: side})
		if err != nil {
			t.Fatal(err)
		}
		if rep.PlantError > 1e-5 || len(rep.Events) != 0 {
			t.Errorf("stand %q report = %+v, want planted feet and no events", side, rep)
		}
		if want := map[string]string{"": "right", "left": "left", "right": "right"}[side]; rep.Side != want {
			t.Errorf("stand %q side = %q, want %q", side, rep.Side, want)
		}
		frames, err := animbvh.ClipFrames(rp, an)
		if err != nil {
			t.Fatal(err)
		}
		assertLoopSeam(t, "stand "+side, rp, frames)
		on, off, s := "Right", "Left", float32(-1)
		if side == "left" {
			on, off, s = "Left", "Right", 1
		}
		at := func(gl []math3d.Transform, name string) math3d.Vec3 { return gl[boneOf(t, rp, name)].Pos }
		angle := func(gl []math3d.Transform, side string) float64 {
			u, k, f := at(gl, side+"UpperLeg"), at(gl, side+"LowerLeg"), at(gl, side+"Foot")
			return math.Acos(min(1, float64(k.Sub(u).Norm().Dot(f.Sub(k).Norm())))) * 180 / math.Pi
		}
		for i, frame := range frames {
			gl := rp.Globals(frame)
			if d := s * (at(gl, "Hips").X - rp.RestG[boneOf(t, rp, "Hips")].Pos.X); d < 0.02 {
				t.Errorf("stand %q frame %d: hips are %.3f m over the leg the weight is on, want at least 0.02", side, i, d)
			}
			if a, b := angle(gl, on), angle(gl, off); a > 12 || b < a+4 {
				t.Errorf("stand %q frame %d: knees bend %.1f degrees under the weight and %.1f loose, want nearly straight and more", side, i, a, b)
			}
			if at(gl, on+"UpperLeg").Y <= at(gl, off+"UpperLeg").Y || at(gl, on+"UpperArm").Y >= at(gl, off+"UpperArm").Y {
				t.Errorf("stand %q frame %d: want the hip up and the shoulder down on the side of the weight", side, i)
			}
			if !(at(gl, off+"Foot").Z > at(gl, on+"Foot").Z+0.03) {
				t.Errorf("stand %q frame %d: want the loose foot ahead", side, i)
			}
		}
	}
	if _, _, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: animbvh.GaitStand, FPS: 30, Side: "both"}); err == nil {
		t.Error("stand on side both: want an error")
	}
}

func TestAmbientActionSit(t *testing.T) {
	doc := vrmRig(t)
	_, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitSit)
	if rep.PlantError > 1e-5 {
		t.Fatalf("sit plant error = %g, want <= 1e-5", rep.PlantError)
	}
	if len(rep.Events) != 0 {
		t.Errorf("sit events = %+v, want none", rep.Events)
	}
	hips := boneOf(t, rp, "Hips")
	lk := boneOf(t, rp, "LeftLowerLeg")
	lf := boneOf(t, rp, "LeftFoot")
	restHipsY := rp.RestG[hips].Pos.Y
	g0 := rp.Globals(frames[0])
	if g0[hips].Pos.Y >= restHipsY-0.25 {
		t.Errorf("sit hips Y = %.4f, want lowered to seat height well below rest %.4f", g0[hips].Pos.Y, restHipsY)
	}
	if g0[hips].Pos.Y <= 0.25 {
		t.Errorf("sit hips Y = %.4f, want safely above floor", g0[hips].Pos.Y)
	}
	// Seated knee sits clearly ahead of hips with feet planted forward on the floor.
	if g0[lk].Pos.Z <= g0[hips].Pos.Z+0.20 {
		t.Errorf("sit left knee Z = %.4f, want forward of hips Z = %.4f", g0[lk].Pos.Z, g0[hips].Pos.Z)
	}
	if g0[lf].Pos.Z <= rp.RestG[lf].Pos.Z+0.15 {
		t.Errorf("sit left foot Z = %.4f, want planted forward of rest %.4f", g0[lf].Pos.Z, rp.RestG[lf].Pos.Z)
	}
	assertLoopSeam(t, "sit", rp, frames)
}

func TestAmbientActionWave(t *testing.T) {
	doc := vrmRig(t)
	for _, side := range []string{"right", "left"} {
		an, rep, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: animbvh.GaitWave, FPS: 30, Side: side})
		if err != nil {
			t.Fatalf("wave %s: %v", side, err)
		}
		if rep.PlantError > 1e-5 || rep.Side != side {
			t.Fatalf("wave %s report = %+v", side, rep)
		}
		if len(rep.Events) != 1 || rep.Events[0].Name != "wave_peak" || rep.Events[0].Payload != side {
			t.Fatalf("wave %s events = %+v, want wave_peak with payload %q", side, rep.Events, side)
		}
		if len(an.Events) != 1 || an.Events[0].Name != "wave_peak" {
			t.Fatalf("wave %s GLB events = %+v, want wave_peak", side, an.Events)
		}
		rig, err := anim3d.NewRigAllSkins(doc)
		if err != nil {
			t.Fatal(err)
		}
		rp := animclipedit.NewRigPose(rig)
		frames, err := animbvh.ClipFrames(rp, an)
		if err != nil {
			t.Fatal(err)
		}
		peakFrame := assertEventOnFrame(t, "wave "+side, rep.Events[0], 30, len(frames))
		handName := "RightHand"
		if side == "left" {
			handName = "LeftHand"
		}
		hand := boneOf(t, rp, handName)
		head := boneOf(t, rp, "Head")
		gPeak := rp.Globals(frames[peakFrame])
		if gPeak[hand].Pos.Y <= gPeak[head].Pos.Y-0.05 {
			t.Errorf("wave %s peak hand Y = %.4f, want raised overhead near/above head Y = %.4f", side, gPeak[hand].Pos.Y, gPeak[head].Pos.Y)
		}
		// The palm, which faces the thigh of a hanging arm, faces the front, and the other hand stays down.
		inward := math3d.Vec3{X: 1}
		other := boneOf(t, rp, "LeftHand")
		if side == "left" {
			inward.X = -1
			other = boneOf(t, rp, "RightHand")
		}
		if palm := gPeak[hand].Rot.Mul(rp.RestG[hand].Rot.Inverse()).RotateVec3(inward); palm.Z < 0.7 {
			t.Errorf("wave %s: the palm faces %v at the peak, want the front", side, palm)
		}
		if y := gPeak[other].Pos.Y; y > rp.RestG[other].Pos.Y+0.05 {
			t.Errorf("wave %s: the other hand is at %.3f m, want it down as at rest, %.3f", side, y, rp.RestG[other].Pos.Y)
		}
		// Hand oscillates laterally during the wave window.
		minX, maxX := gPeak[hand].Pos.X, gPeak[hand].Pos.X
		for f := len(frames) / 4; f < 3*len(frames)/4; f++ {
			x := rp.Globals(frames[f])[hand].Pos.X
			minX, maxX = min(minX, x), max(maxX, x)
		}
		if maxX-minX < 0.08 {
			t.Errorf("wave %s lateral oscillation = %.4f m, want >= 0.08 m", side, maxX-minX)
		}
		// Returns cleanly to standing.
		assertLoopSeam(t, "wave "+side, rp, frames)
	}
}

// TestAmbientActionWaveArmed waves with a sword in the right hand: the free left one waves unless the right is asked for.
func TestAmbientActionWaveArmed(t *testing.T) {
	doc := vrmRig(t)
	hold(t, doc, "RightHand", 0.1, 0.75, 1)
	for _, c := range [][2]string{{"", "left"}, {"right", "right"}} {
		_, rep, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: animbvh.GaitWave, FPS: 30, Side: c[0]})
		if err != nil {
			t.Fatal(err)
		}
		if rep.Side != c[1] {
			t.Errorf("-side %q: the %s hand waves, want the %s", c[0], rep.Side, c[1])
		}
	}
}

func TestAmbientActionCheer(t *testing.T) {
	doc := vrmRig(t)
	an, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitCheer)
	if rep.PlantError > 1e-5 {
		t.Fatalf("cheer plant error = %g, want <= 1e-5", rep.PlantError)
	}
	if len(rep.Events) != 1 || rep.Events[0].Name != "cheer_peak" || len(an.Events) != 1 {
		t.Fatalf("cheer events = %+v (GLB %+v), want cheer_peak", rep.Events, an.Events)
	}
	peakFrame := assertEventOnFrame(t, "cheer", rep.Events[0], 30, len(frames))
	lh, rh := boneOf(t, rp, "LeftHand"), boneOf(t, rp, "RightHand")
	head := boneOf(t, rp, "Head")
	gPeak := rp.Globals(frames[peakFrame])
	if gPeak[lh].Pos.Y <= gPeak[head].Pos.Y || gPeak[rh].Pos.Y <= gPeak[head].Pos.Y {
		t.Errorf("cheer peak hands Y=(%.4f, %.4f), want both raised above head Y=%.4f", gPeak[lh].Pos.Y, gPeak[rh].Pos.Y, gPeak[head].Pos.Y)
	}
	assertLoopSeam(t, "cheer", rp, frames)
}

func TestAmbientActionTalk(t *testing.T) {
	doc := vrmRig(t)
	_, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitTalk)
	if rep.PlantError > 1e-5 {
		t.Fatalf("talk plant error = %g, want <= 1e-5", rep.PlantError)
	}
	if len(rep.Events) != 0 {
		t.Errorf("talk events = %+v, want none", rep.Events)
	}
	lh, rh := boneOf(t, rp, "LeftHand"), boneOf(t, rp, "RightHand")
	minLY, maxLY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	minRY, maxRY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for _, fr := range frames {
		gl := rp.Globals(fr)
		minLY, maxLY = min(minLY, gl[lh].Pos.Y), max(maxLY, gl[lh].Pos.Y)
		minRY, maxRY = min(minRY, gl[rh].Pos.Y), max(maxRY, gl[rh].Pos.Y)
	}
	if maxLY-minLY < 0.05 || maxRY-minRY < 0.05 {
		t.Errorf("talk hand vertical gesture range L=%.4f R=%.4f, want >= 0.05 m on both hands", maxLY-minLY, maxRY-minRY)
	}
	assertLoopSeam(t, "talk", rp, frames)
}

func TestAmbientActionSleep(t *testing.T) {
	doc := vrmRig(t)
	_, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitSleep)
	if rep.PlantError > 1e-5 {
		t.Fatalf("sleep plant error = %g, want <= 1e-5", rep.PlantError)
	}
	if len(rep.Events) != 0 {
		t.Errorf("sleep events = %+v, want none", rep.Events)
	}
	hips := boneOf(t, rp, "Hips")
	head := boneOf(t, rp, "Head")
	chest := boneOf(t, rp, "Chest")
	restHipsY := rp.RestG[hips].Pos.Y
	restHeadY := rp.RestG[head].Pos.Y
	minChestY, maxChestY := float32(math.MaxFloat32), float32(-math.MaxFloat32)
	for f, fr := range frames {
		gl := rp.Globals(fr)
		if gl[hips].Pos.Y <= 0.05 || gl[hips].Pos.Y >= restHipsY*0.4 {
			t.Fatalf("sleep frame %d: hips Y = %.4f (rest %.4f), want lying cleanly above floor", f, gl[hips].Pos.Y, restHipsY)
		}
		if gl[head].Pos.Y <= 0.0 || gl[head].Pos.Y >= restHeadY*0.4 {
			t.Fatalf("sleep frame %d: head Y = %.4f (rest %.4f), want lying near floor without clipping", f, gl[head].Pos.Y, restHeadY)
		}
		minChestY, maxChestY = min(minChestY, gl[chest].Pos.Y), max(maxChestY, gl[chest].Pos.Y)
	}
	if maxChestY-minChestY < 0.002 {
		t.Errorf("sleep chest breathing rise = %.5f m, want gentle breathing motion", maxChestY-minChestY)
	}
	assertLoopSeam(t, "sleep", rp, frames)
}

func TestAmbientActionPatrolLook(t *testing.T) {
	doc := vrmRig(t)
	_, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitPatrolLook)
	if rep.PlantError > 1e-5 {
		t.Fatalf("patrol_look plant error = %g, want <= 1e-5", rep.PlantError)
	}
	if len(rep.Events) != 0 {
		t.Errorf("patrol_look events = %+v, want none", rep.Events)
	}
	head := boneOf(t, rp, "Head")
	minYaw, maxYaw := 0.0, 0.0
	for _, fr := range frames {
		gl := rp.Globals(fr)
		q := gl[head].Rot.Mul(rp.RestG[head].Rot.Inverse())
		fwd := q.RotateVec3(math3d.Vec3{Z: 1})
		yaw := math.Atan2(float64(fwd.X), float64(fwd.Z)) * 180 / math.Pi
		minYaw, maxYaw = min(minYaw, yaw), max(maxYaw, yaw)
	}
	if maxYaw < 20 || minYaw > -20 {
		t.Errorf("patrol_look head yaw range = [%.1f, %.1f] deg, want left >= 20 and right <= -20", minYaw, maxYaw)
	}
	assertLoopSeam(t, "patrol_look", rp, frames)
}

func TestAmbientActionGuardSalute(t *testing.T) {
	doc := vrmRig(t)
	for _, side := range []string{"right", "left"} {
		an, rep, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: animbvh.GaitGuardSalute, FPS: 30, Side: side})
		if err != nil {
			t.Fatalf("guard_salute %s: %v", side, err)
		}
		if rep.PlantError > 1e-5 || rep.Side != side {
			t.Fatalf("guard_salute %s report = %+v", side, rep)
		}
		if len(rep.Events) != 1 || rep.Events[0].Name != "salute_hold" || rep.Events[0].Payload != side {
			t.Fatalf("guard_salute %s events = %+v, want salute_hold with payload %q", side, rep.Events, side)
		}
		rig, err := anim3d.NewRigAllSkins(doc)
		if err != nil {
			t.Fatal(err)
		}
		rp := animclipedit.NewRigPose(rig)
		frames, err := animbvh.ClipFrames(rp, an)
		if err != nil {
			t.Fatal(err)
		}
		holdFrame := assertEventOnFrame(t, "guard_salute "+side, rep.Events[0], 30, len(frames))
		handName := "RightHand"
		if side == "left" {
			handName = "LeftHand"
		}
		hand := boneOf(t, rp, handName)
		head := boneOf(t, rp, "Head")
		gHold := rp.Globals(frames[holdFrame])
		dist := gHold[hand].Pos.Sub(gHold[head].Pos).Len()
		if dist > 0.35 || gHold[hand].Pos.Y < rp.RestG[hand].Pos.Y+0.40 {
			t.Errorf("guard_salute %s hold hand at %v (head %v, dist %.3f m), want raised cleanly to brow/head", side, gHold[hand].Pos, gHold[head].Pos, dist)
		}
		assertLoopSeam(t, "guard_salute "+side, rp, frames)
	}
}

func TestAmbientActionPickupGround(t *testing.T) {
	doc := vrmRig(t)
	for _, side := range []string{"right", "left"} {
		an, rep, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: animbvh.GaitPickupGround, FPS: 30, Side: side})
		if err != nil {
			t.Fatalf("pickup_ground %s: %v", side, err)
		}
		if rep.PlantError > 1e-5 || rep.Side != side {
			t.Fatalf("pickup_ground %s report = %+v", side, rep)
		}
		if len(rep.Events) != 1 || rep.Events[0].Name != "pickup_grab" || rep.Events[0].Payload != side {
			t.Fatalf("pickup_ground %s events = %+v, want pickup_grab with payload %q", side, rep.Events, side)
		}
		rig, err := anim3d.NewRigAllSkins(doc)
		if err != nil {
			t.Fatal(err)
		}
		rp := animclipedit.NewRigPose(rig)
		frames, err := animbvh.ClipFrames(rp, an)
		if err != nil {
			t.Fatal(err)
		}
		grabFrame := assertEventOnFrame(t, "pickup_ground "+side, rep.Events[0], 30, len(frames))
		handName := "RightHand"
		if side == "left" {
			handName = "LeftHand"
		}
		hand := boneOf(t, rp, handName)
		hips := boneOf(t, rp, "Hips")
		gGrab := rp.Globals(frames[grabFrame])
		if gGrab[hips].Pos.Y >= rp.RestG[hips].Pos.Y-0.25 {
			t.Errorf("pickup_ground %s grab hips Y = %.4f, want knees bent well below rest %.4f", side, gGrab[hips].Pos.Y, rp.RestG[hips].Pos.Y)
		}
		// Grab frame should be at or near the lowest hand height in the clip.
		minHandY := gGrab[hand].Pos.Y
		for _, fr := range frames {
			minHandY = min(minHandY, rp.Globals(fr)[hand].Pos.Y)
		}
		if gGrab[hand].Pos.Y > minHandY+0.03 {
			t.Errorf("pickup_ground %s grab hand Y = %.4f, want within 3 cm of lowest reach %.4f", side, gGrab[hand].Pos.Y, minHandY)
		}
		if gGrab[hand].Pos.Y >= rp.RestG[hand].Pos.Y-0.30 {
			t.Errorf("pickup_ground %s grab hand Y = %.4f, want lowered well below rest %.4f", side, gGrab[hand].Pos.Y, rp.RestG[hand].Pos.Y)
		}
		assertLoopSeam(t, "pickup_ground "+side, rp, frames)
	}
}

func TestAmbientActionDeterminism(t *testing.T) {
	doc := vrmRig(t)
	kinds := []string{animbvh.GaitStand, animbvh.GaitSit, animbvh.GaitWave, animbvh.GaitCheer, animbvh.GaitTalk, animbvh.GaitSleep, animbvh.GaitPatrolLook, animbvh.GaitGuardSalute, animbvh.GaitPickupGround}
	for _, kind := range kinds {
		a1, r1, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: kind, FPS: 30})
		if err != nil {
			t.Fatalf("%s run 1: %v", kind, err)
		}
		a2, r2, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: kind, FPS: 30})
		if err != nil {
			t.Fatalf("%s run 2: %v", kind, err)
		}
		if r1.Frames != r2.Frames || r1.Duration != r2.Duration || len(a1.Channels) != len(a2.Channels) || len(a1.Events) != len(a2.Events) {
			t.Fatalf("%s non-deterministic metadata: %+v vs %+v", kind, r1, r2)
		}
		for i := range a1.Channels {
			c1, c2 := a1.Channels[i], a2.Channels[i]
			if c1.Node != c2.Node || c1.Path != c2.Path || len(c1.Values) != len(c2.Values) {
				t.Fatalf("%s channel %d mismatch", kind, i)
			}
			for j := range c1.Values {
				if c1.Values[j] != c2.Values[j] {
					t.Fatalf("%s channel %d value %d differs: %v vs %v", kind, i, j, c1.Values[j], c2.Values[j])
				}
			}
		}
		for _, intensity := range []float64{0.5, 1.5} {
			_, ri, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: kind, FPS: 30, Intensity: intensity})
			if err != nil {
				t.Fatalf("%s intensity %.1f: %v", kind, intensity, err)
			}
			if ri.PlantError > 1e-5 {
				t.Errorf("%s intensity %.1f plant error = %g, want <= 1e-5", kind, intensity, ri.PlantError)
			}
		}
	}
}
