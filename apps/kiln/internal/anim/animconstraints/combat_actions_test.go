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

func TestCombatActionCrouch(t *testing.T) {
	doc := vrmRig(t)
	_, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitCrouch)
	if rep.PlantError > 1e-5 {
		t.Fatalf("crouch plant error = %g, want <= 1e-5", rep.PlantError)
	}
	if len(rep.Events) != 0 {
		t.Errorf("crouch events = %+v, want none", rep.Events)
	}
	hips := boneOf(t, rp, "Hips")
	restY := rp.RestG[hips].Pos.Y
	first := rp.Globals(frames[0])
	last := rp.Globals(frames[len(frames)-1])
	if first[hips].Pos.Y >= restY-0.15 {
		t.Errorf("crouch hips Y = %.4f, want at least 0.15 m below rest %.4f", first[hips].Pos.Y, restY)
	}
	// Seamless loop: first and last frame match on every joint.
	for j := range first {
		posErr, rotErr, _ := animbvh.TransformDelta(first[j], last[j])
		if posErr > 1e-4 || rotErr > 1e-2 {
			t.Errorf("crouch loop seam on bone %s: posErr=%.5f rotErr=%.4f deg", rp.Rig.BoneName(j), posErr, rotErr)
		}
	}
	// Both feet stay planted on every frame.
	lf, rf := boneOf(t, rp, "LeftFoot"), boneOf(t, rp, "RightFoot")
	for f, fr := range frames {
		gl := rp.Globals(fr)
		for _, foot := range []int{lf, rf} {
			if !gl[foot].Pos.ApproxEqual(rp.RestG[foot].Pos, 1e-4) {
				t.Fatalf("crouch frame %d: %s at %v, want rest %v", f, rp.Rig.BoneName(foot), gl[foot].Pos, rp.RestG[foot].Pos)
			}
		}
	}
}

func TestCombatActionDodge(t *testing.T) {
	doc := vrmRig(t)
	an, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitDodge)
	if rep.PlantError > 1e-5 {
		t.Fatalf("dodge plant error = %g, want <= 1e-5", rep.PlantError)
	}
	if rep.Distance <= 0.4 || rep.Side != "right" {
		t.Fatalf("dodge report = %+v, want positive distance and right side", rep)
	}
	if len(rep.Events) != 2 || rep.Events[0].Name != "iframe_start" || rep.Events[1].Name != "iframe_end" || rep.Events[0].Time >= rep.Events[1].Time {
		t.Fatalf("dodge events = %+v, want iframe_start before iframe_end", rep.Events)
	}
	if len(an.Events) != 2 {
		t.Errorf("dodge GLB events = %+v, want 2", an.Events)
	}
	hips := boneOf(t, rp, "Hips")
	lf := boneOf(t, rp, "LeftFoot")
	startHips := rp.Globals(frames[0])[hips].Pos
	endHips := rp.Globals(frames[len(frames)-1])[hips].Pos
	if math.Abs(float64(endHips.Z-startHips.Z)-rep.Distance) > 1e-3 {
		t.Errorf("dodge Z travel = %.4f, want %.4f", endHips.Z-startHips.Z, rep.Distance)
	}
	minY := startHips.Y
	maxFootY := rp.RestG[lf].Pos.Y
	for _, fr := range frames {
		gl := rp.Globals(fr)
		minY = min(minY, gl[hips].Pos.Y)
		maxFootY = max(maxFootY, gl[lf].Pos.Y)
	}
	if minY >= startHips.Y-0.15 {
		t.Errorf("dodge min hips Y = %.4f, want low dip below %.4f", minY, startHips.Y)
	}
	if maxFootY <= rp.RestG[lf].Pos.Y+0.04 {
		t.Errorf("dodge max foot Y = %.4f, want feet to clear ground above %.4f", maxFootY, rp.RestG[lf].Pos.Y)
	}

	// In-place dodge stays over origin.
	_, ipRep, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: animbvh.GaitDodge, FPS: 30, InPlace: true, Side: "left"})
	if err != nil {
		t.Fatalf("dodge in-place: %v", err)
	}
	if !ipRep.InPlace || ipRep.Distance != 0 || ipRep.Side != "left" {
		t.Errorf("dodge in-place report = %+v", ipRep)
	}
}

func TestCombatActionBlock(t *testing.T) {
	doc := vrmRig(t)
	for _, side := range []string{"right", "left"} {
		an, rep, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: animbvh.GaitBlock, FPS: 30, Side: side})
		if err != nil {
			t.Fatalf("block %s: %v", side, err)
		}
		if rep.PlantError > 1e-5 || rep.Side != side {
			t.Fatalf("block %s report = %+v", side, rep)
		}
		if len(rep.Events) != 2 || rep.Events[0].Name != "block_start" || rep.Events[1].Name != "block_end" || rep.Events[0].Time >= rep.Events[1].Time {
			t.Fatalf("block %s events = %+v, want block_start before block_end", side, rep.Events)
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
		handName := "RightHand"
		if side == "left" {
			handName = "LeftHand"
		}
		hand := boneOf(t, rp, handName)
		mid := rp.Globals(frames[len(frames)/2])[hand].Pos
		rest := rp.RestG[hand].Pos
		if mid.Y <= rest.Y+0.2 || mid.Z <= rest.Z+0.15 {
			t.Errorf("block %s mid hand at %v, want raised and forward from rest %v", side, mid, rest)
		}
	}
}

func TestCombatActionStrafe(t *testing.T) {
	doc := vrmRig(t)
	for _, tc := range []struct {
		kind string
		dir  float32
	}{{animbvh.GaitStrafeL, 1}, {animbvh.GaitStrafeR, -1}} {
		_, rep, rp, frames := gaitFrames(t, doc, tc.kind)
		if rep.PlantError > 1e-5 || rep.Stride <= 0 {
			t.Fatalf("%s report = %+v, want positive stride and plant error <= 1e-5", tc.kind, rep)
		}
		if len(rep.Events) != 2 || rep.Events[0].Name != "footstep_l" || rep.Events[1].Name != "footstep_r" {
			t.Fatalf("%s events = %+v, want footstep_l and footstep_r", tc.kind, rep.Events)
		}
		hips := boneOf(t, rp, "Hips")
		lf, rf := boneOf(t, rp, "LeftFoot"), boneOf(t, rp, "RightFoot")
		startX := rp.Globals(frames[0])[hips].Pos.X
		endX := rp.Globals(frames[len(frames)-1])[hips].Pos.X
		dx := (endX - startX) * tc.dir
		if math.Abs(float64(dx)-rep.Stride) > 1e-3 {
			t.Errorf("%s lateral travel = %.4f (dir %.0f), want %.4f", tc.kind, dx, tc.dir, rep.Stride)
		}
		for f, fr := range frames {
			gl := rp.Globals(fr)
			if gl[lf].Pos.X <= gl[rf].Pos.X {
				t.Errorf("%s frame %d: feet crossed (left X=%.4f <= right X=%.4f)", tc.kind, f, gl[lf].Pos.X, gl[rf].Pos.X)
			}
		}

		// In-place strafe loops seamlessly with zero net lateral travel.
		anIP, repIP, err := animbvh.Gait(doc, animcore.GaitOptions{Kind: tc.kind, FPS: 30, InPlace: true})
		if err != nil {
			t.Fatalf("%s in-place: %v", tc.kind, err)
		}
		if !repIP.InPlace || repIP.PlantError > 1e-5 {
			t.Errorf("%s in-place report = %+v", tc.kind, repIP)
		}
		ipFrames, err := animbvh.ClipFrames(rp, anIP)
		if err != nil {
			t.Fatal(err)
		}
		g0, gEnd := rp.Globals(ipFrames[0]), rp.Globals(ipFrames[len(ipFrames)-1])
		for j := range g0 {
			posErr, rotErr, _ := animbvh.TransformDelta(g0[j], gEnd[j])
			if posErr > 1e-4 || rotErr > 1e-2 {
				t.Errorf("%s in-place loop seam on %s: posErr=%.5f rotErr=%.4f deg", tc.kind, rp.Rig.BoneName(j), posErr, rotErr)
			}
		}
	}
}

func TestCombatActionDeath(t *testing.T) {
	doc := vrmRig(t)
	_, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitDeath)
	if rep.PlantError > 1e-5 {
		t.Fatalf("death plant error = %g, want <= 1e-5", rep.PlantError)
	}
	if len(rep.Events) != 1 || rep.Events[0].Name != "fall_impact" || rep.Events[0].Time <= 0 {
		t.Fatalf("death events = %+v, want fall_impact", rep.Events)
	}
	hips := boneOf(t, rp, "Hips")
	head := boneOf(t, rp, "Head")
	start := rp.Globals(frames[0])
	end := rp.Globals(frames[len(frames)-1])
	if end[hips].Pos.Y >= start[hips].Pos.Y*0.4 || end[hips].Pos.Y <= 0.05 {
		t.Errorf("death final hips Y = %.4f (start %.4f), want settled cleanly near floor", end[hips].Pos.Y, start[hips].Pos.Y)
	}
	if end[head].Pos.Y >= start[head].Pos.Y*0.4 {
		t.Errorf("death final head Y = %.4f (start %.4f), want collapsed to ground", end[head].Pos.Y, start[head].Pos.Y)
	}
	// Non-looping: final pose stays on the ground and does not return to standing.
	if end[hips].Pos.ApproxEqual(start[hips].Pos, 0.2) {
		t.Errorf("death should not loop back to standing")
	}
}

func TestCombatActionInteract(t *testing.T) {
	doc := vrmRig(t)
	_, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitInteract)
	if rep.PlantError > 1e-5 || rep.Side != "right" {
		t.Fatalf("interact report = %+v", rep)
	}
	if len(rep.Events) != 1 || rep.Events[0].Name != "interact" || rep.Events[0].Payload != "right" {
		t.Fatalf("interact events = %+v, want interact event", rep.Events)
	}
	hand := boneOf(t, rp, "RightHand")
	restZ := rp.RestG[hand].Pos.Z
	peakFrame := int(math.Round(rep.Events[0].Time * 30))
	peak := rp.Globals(frames[peakFrame])[hand].Pos
	if peak.Z <= restZ+0.30 {
		t.Errorf("interact peak hand Z = %.4f, want forward reach well past rest %.4f", peak.Z, restZ)
	}
	// Ends back at standing.
	start := rp.Globals(frames[0])
	end := rp.Globals(frames[len(frames)-1])
	posErr, rotErr, _ := animbvh.TransformDelta(start[hand], end[hand])
	if posErr > 1e-4 || rotErr > 1e-2 {
		t.Errorf("interact end pose differs from start: posErr=%.5f rotErr=%.4f", posErr, rotErr)
	}
}

func TestCombatActionClimb(t *testing.T) {
	doc := vrmRig(t)
	_, rep, rp, frames := gaitFrames(t, doc, animbvh.GaitClimb)
	if rep.PlantError > 1e-5 {
		t.Fatalf("climb plant error = %g, want <= 1e-5", rep.PlantError)
	}
	if len(rep.Events) != 2 || rep.Events[0].Name != "hand_l" || rep.Events[1].Name != "hand_r" {
		t.Fatalf("climb events = %+v, want hand_l and hand_r", rep.Events)
	}
	lh, rh := boneOf(t, rp, "LeftHand"), boneOf(t, rp, "RightHand")
	lf, rf := boneOf(t, rp, "LeftFoot"), boneOf(t, rp, "RightFoot")
	g0 := rp.Globals(frames[0])
	gMid := rp.Globals(frames[len(frames)/2])
	// At t=0 left hand is high and right foot is high; at mid-cycle right hand is high and left foot is high.
	if g0[lh].Pos.Y <= g0[rh].Pos.Y+0.15 {
		t.Errorf("climb t=0: left hand Y=%.4f should be well above right hand Y=%.4f", g0[lh].Pos.Y, g0[rh].Pos.Y)
	}
	if g0[rf].Pos.Y <= g0[lf].Pos.Y+0.10 {
		t.Errorf("climb t=0: right foot Y=%.4f should be above left foot Y=%.4f", g0[rf].Pos.Y, g0[lf].Pos.Y)
	}
	if gMid[rh].Pos.Y <= gMid[lh].Pos.Y+0.15 {
		t.Errorf("climb mid: right hand Y=%.4f should be well above left hand Y=%.4f", gMid[rh].Pos.Y, gMid[lh].Pos.Y)
	}
	if gMid[lf].Pos.Y <= gMid[rf].Pos.Y+0.10 {
		t.Errorf("climb mid: left foot Y=%.4f should be above right foot Y=%.4f", gMid[lf].Pos.Y, gMid[rf].Pos.Y)
	}
	// Seamless loop.
	gEnd := rp.Globals(frames[len(frames)-1])
	for j := range g0 {
		posErr, rotErr, _ := animbvh.TransformDelta(g0[j], gEnd[j])
		if posErr > 1e-4 || rotErr > 1e-2 {
			t.Errorf("climb loop seam on %s: posErr=%.5f rotErr=%.4f deg", rp.Rig.BoneName(j), posErr, rotErr)
		}
	}
}

func TestCombatActionDeterminism(t *testing.T) {
	doc := vrmRig(t)
	kinds := []string{animbvh.GaitCrouch, animbvh.GaitDodge, animbvh.GaitBlock, animbvh.GaitStrafeL, animbvh.GaitStrafeR, animbvh.GaitDeath, animbvh.GaitInteract, animbvh.GaitClimb}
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
	}
	_ = math3d.Vec3{}
}
