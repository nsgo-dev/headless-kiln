package anim

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Anatomical head/torso look-at aim-IK limits in degrees.
const (
	rigIKMaxLookYawDeg   = 65.0
	rigIKMaxLookPitchDeg = 40.0
	// An eye turns about as far as a person's comfortably do before the head follows.
	rigIKMaxEyeYawDeg   = 30.0
	rigIKMaxEyePitchDeg = 25.0
)

// RigIKOptions configures ApplyRigIK.
type RigIKOptions struct {
	// Clip names the animation clip in the document to post-process; empty selects the first animation.
	Clip string
	// FPS is the output sample rate in frames per second; 0 defaults to 30.
	FPS int
	// LockFeet enables stance/contact window detection and two-bone leg IK foot pinning.
	LockFeet bool
	// HeightThresh is the maximum foot height above FloorY (metres) for stance contact detection.
	HeightThresh float64
	// SpeedThresh is the maximum foot speed (m/s) for stance contact detection.
	SpeedThresh float64
	// FloorY is the floor plane Y coordinate in metres.
	FloorY float64
	// BlendFrames is the number of frames used for Hermite ease-in/out around each contact window.
	BlendFrames int
	// ClampFloor prevents either foot from dipping below FloorY on any frame.
	ClampFloor bool
	// LookAt is an optional world-space target [x, y, z] for head and upper-body aim-IK.
	LookAt *[3]float64
	// LookWeight blends the look-at aim-IK rotation in [0, 1].
	LookWeight float64
}

// FootLockWindow describes one detected stance/contact window for a foot.
type FootLockWindow struct {
	StartFrame int        `json:"startFrame"`
	EndFrame   int        `json:"endFrame"`
	StartTime  float64    `json:"startTime"`
	EndTime    float64    `json:"endTime"`
	Anchor     [3]float64 `json:"anchor"`
}

// RigIKReport summarizes the foot-locking, floor clamping and aim-IK post-processing pass.
type RigIKReport struct {
	Source                 string           `json:"source"`
	Duration               float64          `json:"duration"`
	FramesProcessed        int              `json:"framesProcessed"`
	LeftLockWindows        []FootLockWindow `json:"leftLockWindows"`
	RightLockWindows       []FootLockWindow `json:"rightLockWindows"`
	FootSlideBeforeMeters  float64          `json:"footSlideBeforeMeters"`
	FootSlideAfterMeters   float64          `json:"footSlideAfterMeters"`
	SlideReductionPercent  float64          `json:"slideReductionPercent"`
	FloorPenetrationsFixed int              `json:"floorPenetrationsFixed"`
	LookAtApplied          bool             `json:"lookAtApplied,omitempty"`
	// EyesAimed names the eye joints the look-at turned toward the target after the head, as kiln rig -face-bones adds them.
	EyesAimed []string `json:"eyesAimed,omitempty"`
}

type rigIKLeg struct {
	upper  int
	lower  int
	foot   int
	length float32
	valid  bool
}

type rigIKAimBone struct {
	joint int
	share float64
}

// ApplyRigIK runs composable foot-locking, floor-height clamping and head/torso look-at aim-IK on an animated humanoid glTF document.
func ApplyRigIK(doc *gltf.Document, o RigIKOptions) (scene.GLBNodeAnimation, RigIKReport, error) {
	rep := RigIKReport{
		LeftLockWindows:  []FootLockWindow{},
		RightLockWindows: []FootLockWindow{},
	}
	var none scene.GLBNodeAnimation
	if doc == nil {
		return none, rep, errors.New("rigik: nil glTF document")
	}
	if len(doc.Animations) == 0 {
		return none, rep, errors.New("rigik: the model has no animations")
	}
	if o.FPS == 0 {
		o.FPS = 30
	}
	if o.FPS < 1 || o.FPS > MaxFPS {
		return none, rep, fmt.Errorf("rigik: fps must be between 1 and %d, got %d", MaxFPS, o.FPS)
	}
	if math.IsNaN(o.HeightThresh) || math.IsInf(o.HeightThresh, 0) || o.HeightThresh < 0 {
		return none, rep, fmt.Errorf("rigik: height-thresh must be finite and nonnegative, got %g", o.HeightThresh)
	}
	if math.IsNaN(o.SpeedThresh) || math.IsInf(o.SpeedThresh, 0) || o.SpeedThresh < 0 {
		return none, rep, fmt.Errorf("rigik: speed-thresh must be finite and nonnegative, got %g", o.SpeedThresh)
	}
	if math.IsNaN(o.FloorY) || math.IsInf(o.FloorY, 0) {
		return none, rep, fmt.Errorf("rigik: floor-y must be finite, got %g", o.FloorY)
	}
	if o.BlendFrames < 0 {
		return none, rep, fmt.Errorf("rigik: blend-frames must be nonnegative, got %d", o.BlendFrames)
	}
	if o.LookAt != nil {
		for _, v := range *o.LookAt {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return none, rep, errors.New("rigik: look-at coordinates must be finite")
			}
		}
		if math.IsNaN(o.LookWeight) || math.IsInf(o.LookWeight, 0) || o.LookWeight < 0 || o.LookWeight > 1 {
			return none, rep, fmt.Errorf("rigik: look-weight must be in [0, 1], got %g", o.LookWeight)
		}
	}

	ai := 0
	if o.Clip != "" {
		ai = findAnimationIndex(doc, o.Clip)
		if ai < 0 {
			return none, rep, fmt.Errorf("rigik: the model has no clip %q (it has %v)", o.Clip, availableClipNames(doc))
		}
	}
	rep.Source = doc.Animations[ai].Name

	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("rigik: %w", err)
	}
	rp := newRigPose(rig)

	boneMap, err := DetectRigBoneMap(doc)
	if err != nil {
		return none, rep, fmt.Errorf("rigik: %w", err)
	}
	resolveSlot := func(slot string) int {
		name, ok := boneMap.Bones[slot]
		if !ok || name == "" {
			return -1
		}
		idx, ok := rig.BoneIndex(name)
		if !ok {
			return -1
		}
		return idx
	}

	hips := resolveSlot("hips")
	legs := [2]rigIKLeg{
		resolveRigIKLeg(rp, resolveSlot("upper_leg_l"), resolveSlot("lower_leg_l"), resolveSlot("foot_l")),
		resolveRigIKLeg(rp, resolveSlot("upper_leg_r"), resolveSlot("lower_leg_r"), resolveSlot("foot_r")),
	}
	if (o.LockFeet || o.ClampFloor) && !legs[0].valid && !legs[1].valid {
		return none, rep, errors.New("rigik: could not detect humanoid leg chains (upper_leg_l/r -> lower_leg_l/r -> foot_l/r)")
	}

	var aimChain []rigIKAimBone
	if o.LookAt != nil && o.LookWeight > 0 {
		aimChain = buildAimChain(rig, resolveSlot("chest"), resolveSlot("upper_chest"), resolveSlot("spine"), resolveSlot("neck"), resolveSlot("head"))
		if len(aimChain) == 0 {
			return none, rep, errors.New("rigik: -look-at requires a detected head, neck or chest bone")
		}
	}

	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return none, rep, fmt.Errorf("rigik: %w", err)
	}
	player.SetLoop(false)
	srcClip, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return none, rep, fmt.Errorf("rigik: %w", err)
	}

	dur := player.Duration().Seconds()
	if dur <= 0 {
		return none, rep, fmt.Errorf("rigik: clip %q has no length", rep.Source)
	}

	c := sampledClip{times: frameTimes(dur, o.FPS)}
	nFrames := len(c.times)
	c.frames = make([][]math3d.Transform, nFrames)
	for k, t := range c.times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		c.frames[k] = slices.Clone(player.LocalTransforms())
	}

	// Capture world-space foot positions before post-processing and detect contact windows.
	var windows [2][]FootLockWindow
	var slideBefore float64
	for side, leg := range legs {
		if !leg.valid {
			continue
		}
		origPos := sampleJointWorldPositions(rp, c.frames, leg.foot)
		wins := detectFootLockWindows(origPos, c.times, float64(rp.restG[leg.foot].Pos.Y), o.FloorY, o.HeightThresh, o.SpeedThresh)
		windows[side] = wins
		slideBefore += measureFootSlide(origPos, wins)
	}
	rep.LeftLockWindows = windows[0]
	rep.RightLockWindows = windows[1]
	rep.FootSlideBeforeMeters = r6(slideBefore)

	// Pass 1: Foot-slide elimination via contact pin windows + Hermite blend + analytical 2-bone leg IK.
	if o.LockFeet {
		for side, leg := range legs {
			if !leg.valid || len(windows[side]) == 0 {
				continue
			}
			applyFootLockPass(rp, c.frames, hips, leg, windows[side], o.BlendFrames)
		}
	}

	// Pass 2: Floor penetration clamping on every frame.
	if o.ClampFloor {
		for k := range nFrames {
			for _, leg := range legs {
				if !leg.valid {
					continue
				}
				if clampFootToFloor(rp, c.frames[k], hips, leg, o.FloorY) {
					rep.FloorPenetrationsFixed++
				}
			}
		}
	}

	// Pass 3: Head and upper-body look-at aim-IK.
	if o.LookAt != nil && o.LookWeight > 0 && len(aimChain) > 0 {
		target := math3d.Vec3{X: float32(o.LookAt[0]), Y: float32(o.LookAt[1]), Z: float32(o.LookAt[2])}
		for k := range nFrames {
			applyLookAtAimIK(rp, c.frames[k], aimChain, target, o.LookWeight)
		}
		rep.LookAtApplied = true
		// The eyes then take up what the head's limits and weight left of the turn.
		for _, slot := range []string{"eye_l", "eye_r"} {
			eye := resolveSlot(slot)
			if eye < 0 || !rig.IsDescendant(aimChain[len(aimChain)-1].joint, eye) {
				continue
			}
			for k := range nFrames {
				aimEye(rp, c.frames[k], eye, target, o.LookWeight)
			}
			rep.EyesAimed = append(rep.EyesAimed, boneMap.Bones[slot])
		}
	}

	// Measure post-IK foot slide over the same detected contact windows.
	var slideAfter float64
	for side, leg := range legs {
		if !leg.valid || len(windows[side]) == 0 {
			continue
		}
		afterPos := sampleJointWorldPositions(rp, c.frames, leg.foot)
		slideAfter += measureFootSlide(afterPos, windows[side])
	}
	rep.FootSlideAfterMeters = r6(slideAfter)
	if slideBefore > 1e-9 {
		rep.SlideReductionPercent = r6((slideBefore - slideAfter) / slideBefore * 100.0)
	}
	rep.Duration = r6(dur)
	rep.FramesProcessed = nFrames

	an := rp.animation(rep.Source, c)
	// Preserve morph target weight channels from the source clip.
	sampleMorphsForCurve(&an, doc, ai, c.times, false, 0, 0)

	// Preserve clip events.
	for _, ev := range srcClip.Events {
		t := float64(ev.Time)
		if t >= -1e-6 && t <= dur+1e-6 {
			an.Events = append(an.Events, scene.GLBClipEvent{
				Time:    float32(r6(min(dur, max(0, t)))),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
	}
	slices.SortStableFunc(an.Events, func(a, b scene.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })

	return an, rep, nil
}

func resolveRigIKLeg(rp *rigPose, upper, lower, foot int) rigIKLeg {
	if upper < 0 || lower < 0 || foot < 0 {
		return rigIKLeg{}
	}
	if !rp.rig.IsDescendant(upper, lower) || !rp.rig.IsDescendant(lower, foot) {
		return rigIKLeg{}
	}
	u, k, f := rp.restG[upper].Pos, rp.restG[lower].Pos, rp.restG[foot].Pos
	l1, l2 := k.Sub(u).Len(), f.Sub(k).Len()
	if l1 < 1e-5 || l2 < 1e-5 {
		return rigIKLeg{}
	}
	return rigIKLeg{
		upper:  upper,
		lower:  lower,
		foot:   foot,
		length: l1 + l2,
		valid:  true,
	}
}

func buildAimChain(rig *anim3d.Rig, chest, upperChest, spine, neck, head int) []rigIKAimBone {
	torso := chest
	if torso < 0 {
		torso = upperChest
	}
	if torso < 0 {
		torso = spine
	}
	// Ensure torso and neck are valid ancestors of head when head is present.
	if head >= 0 {
		if neck >= 0 && !rig.IsDescendant(neck, head) {
			neck = -1
		}
		if torso >= 0 && !rig.IsDescendant(torso, head) {
			torso = -1
		}
		if torso >= 0 && neck >= 0 && !rig.IsDescendant(torso, neck) {
			torso = -1
		}
		var chain []rigIKAimBone
		switch {
		case torso >= 0 && neck >= 0:
			chain = []rigIKAimBone{{torso, 0.15}, {neck, 0.15}, {head, 0.70}}
		case neck >= 0:
			chain = []rigIKAimBone{{neck, 0.30}, {head, 0.70}}
		case torso >= 0:
			chain = []rigIKAimBone{{torso, 0.30}, {head, 0.70}}
		default:
			chain = []rigIKAimBone{{head, 1.0}}
		}
		return chain
	}
	if torso >= 0 && neck >= 0 && rig.IsDescendant(torso, neck) {
		return []rigIKAimBone{{torso, 0.5}, {neck, 0.5}}
	}
	if neck >= 0 {
		return []rigIKAimBone{{neck, 1.0}}
	}
	if torso >= 0 {
		return []rigIKAimBone{{torso, 1.0}}
	}
	return nil
}

func sampleJointWorldPositions(rp *rigPose, frames [][]math3d.Transform, joint int) []math3d.Vec3 {
	out := make([]math3d.Vec3, len(frames))
	for k, local := range frames {
		out[k] = rp.globals(local)[joint].Pos
	}
	return out
}

func detectFootLockWindows(pos []math3d.Vec3, times []float64, restFootY, floorY, heightThresh, speedThresh float64) []FootLockWindow {
	n := len(pos)
	if n < 2 {
		return []FootLockWindow{}
	}
	contact := make([]bool, n)
	for k := range n {
		k0, k1 := max(0, k-1), min(n-1, k+1)
		dt := times[k1] - times[k0]
		speed := 0.0
		if dt > 1e-9 {
			speed = float64(pos[k1].Sub(pos[k0]).Len()) / dt
		}
		if float64(pos[k].Y) <= floorY+heightThresh+1e-6 && speed <= speedThresh+1e-6 {
			contact[k] = true
		}
	}

	windows := []FootLockWindow{}
	for k := 0; k < n; {
		if !contact[k] {
			k++
			continue
		}
		start := k
		for k < n && contact[k] {
			k++
		}
		end := k - 1
		if end <= start {
			continue
		}

		var sumX, sumZ, sumH float64
		count := float64(end - start + 1)
		for f := start; f <= end; f++ {
			sumX += float64(pos[f].X)
			sumZ += float64(pos[f].Z)
			sumH += max(0.0, float64(pos[f].Y)-floorY)
		}
		anchorX := sumX / count
		anchorZ := sumZ / count

		var footHeight float64
		if restFootY >= floorY && restFootY-floorY <= heightThresh {
			footHeight = restFootY - floorY
		} else {
			footHeight = min(heightThresh, sumH/count)
		}
		anchorY := floorY + footHeight

		windows = append(windows, FootLockWindow{
			StartFrame: start,
			EndFrame:   end,
			StartTime:  r6(times[start]),
			EndTime:    r6(times[end]),
			Anchor:     [3]float64{r6(anchorX), r6(anchorY), r6(anchorZ)},
		})
	}
	return windows
}

func measureFootSlide(pos []math3d.Vec3, windows []FootLockWindow) float64 {
	var total float64
	for _, w := range windows {
		for k := w.StartFrame; k < w.EndFrame && k+1 < len(pos); k++ {
			dx := float64(pos[k+1].X - pos[k].X)
			dz := float64(pos[k+1].Z - pos[k].Z)
			total += math.Hypot(dx, dz)
		}
	}
	return total
}

func hermiteSmoothstep(u float64) float64 {
	if u <= 0 {
		return 0
	}
	if u >= 1 {
		return 1
	}
	return u * u * (3 - 2*u)
}

func applyFootLockPass(rp *rigPose, frames [][]math3d.Transform, hips int, leg rigIKLeg, windows []FootLockWindow, blendFrames int) {
	for k := range frames {
		bestW, wi := footLockWeight(k, windows, blendFrames)
		if bestW <= 0 {
			continue
		}
		w := windows[wi]
		bestAnchor := math3d.Vec3{X: float32(w.Anchor[0]), Y: float32(w.Anchor[1]), Z: float32(w.Anchor[2])}
		gl := rp.globals(frames[k])
		curPos := gl[leg.foot].Pos
		target := curPos.Lerp(bestAnchor, float32(bestW))
		solveLegTwoBoneIK(rp, frames[k], hips, leg, target)
	}
}

// footLockWeight returns how strongly frame k is pinned by windows, 1 inside a window and a Hermite ease over blendFrames frames around it, and the index of the window that pins it hardest; the weight is 0 when none does.
func footLockWeight(k int, windows []FootLockWindow, blendFrames int) (float64, int) {
	bestW, best := 0.0, -1
	for wi, w := range windows {
		var weight float64
		switch {
		case k >= w.StartFrame && k <= w.EndFrame:
			weight = 1.0
		case blendFrames > 0 && k < w.StartFrame && w.StartFrame-k <= blendFrames:
			// Do not blend past the midpoint with the previous window.
			if wi > 0 && k <= (windows[wi-1].EndFrame+w.StartFrame)/2 {
				continue
			}
			u := 1.0 - float64(w.StartFrame-k)/float64(blendFrames+1)
			weight = hermiteSmoothstep(u)
		case blendFrames > 0 && k > w.EndFrame && k-w.EndFrame <= blendFrames:
			// Do not blend past the midpoint with the next window.
			if wi+1 < len(windows) && k > (w.EndFrame+windows[wi+1].StartFrame)/2 {
				continue
			}
			u := 1.0 - float64(k-w.EndFrame)/float64(blendFrames+1)
			weight = hermiteSmoothstep(u)
		}
		if weight > bestW {
			bestW, best = weight, wi
		}
	}
	return bestW, best
}

func clampFootToFloor(rp *rigPose, local []math3d.Transform, hips int, leg rigIKLeg, floorY float64) bool {
	gl := rp.globals(local)
	fp := gl[leg.foot].Pos
	if float64(fp.Y) >= floorY-1e-5 {
		return false
	}
	target := math3d.Vec3{X: fp.X, Y: float32(floorY), Z: fp.Z}
	solveLegTwoBoneIK(rp, local, hips, leg, target)

	// Guarantee the invariant even if the hip itself dropped below leg reach.
	gl = rp.globals(local)
	if float64(gl[leg.foot].Pos.Y) < floorY-1e-4 {
		fixedWorld := math3d.Vec3{X: gl[leg.foot].Pos.X, Y: float32(floorY), Z: gl[leg.foot].Pos.Z}
		local[leg.foot].Pos = rp.parentG(gl, leg.foot).Inverse().TransformPoint(fixedWorld)
	}
	return true
}

func solveLegTwoBoneIK(rp *rigPose, local []math3d.Transform, hips int, leg rigIKLeg, target math3d.Vec3) {
	gl := rp.globals(local)
	// Compute anatomical forward knee pole vector from hips (or +Z fallback).
	fwd := math3d.Vec3{Z: 1}
	if hips >= 0 {
		hipsRot := gl[hips].Rot.Mul(rp.restG[hips].Rot.Inverse())
		fwd = hipsRot.RotateVec3(math3d.Vec3{Z: 1})
	}
	if fwd.LenSq() < 1e-10 {
		fwd = math3d.Vec3{Z: 1}
	} else {
		fwd = fwd.Norm()
	}
	pole := gl[leg.lower].Pos.Add(fwd.Scale(leg.length))
	solveTwoBoneChain(rp, local, leg, target, pole, gl[leg.foot].Rot.Norm())
}

// solveTwoBoneChain turns chain's upper and lower joints so its end reaches target, bending towards pole, and gives the end the model-space rotation endRot.
func solveTwoBoneChain(rp *rigPose, local []math3d.Transform, chain rigIKLeg, target, pole math3d.Vec3, endRot math3d.Quat) {
	gl := rp.globals(local)
	u, k, f := gl[chain.upper].Pos, gl[chain.lower].Pos, gl[chain.foot].Pos
	_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(u, k, f, target, pole)
	upperWorld := rootRot.Mul(gl[chain.upper].Rot).Norm()
	lowerWorld := midRot.Mul(rootRot).Mul(gl[chain.lower].Rot).Norm()

	local[chain.upper].Rot = rp.parentG(gl, chain.upper).Rot.Inverse().Mul(upperWorld).Norm()
	gl = rp.globals(local)
	local[chain.lower].Rot = rp.parentG(gl, chain.lower).Rot.Inverse().Mul(lowerWorld).Norm()
	gl = rp.globals(local)
	local[chain.foot].Rot = rp.parentG(gl, chain.foot).Rot.Inverse().Mul(endRot).Norm()
}

func applyLookAtAimIK(rp *rigPose, local []math3d.Transform, chain []rigIKAimBone, target math3d.Vec3, weight float64) {
	gl := rp.globals(local)
	refBone := chain[len(chain)-1].joint
	toTarget := target.Sub(gl[refBone].Pos)
	if toTarget.LenSq() < 1e-10 {
		return
	}

	// Measure target direction in the torso frame below the aim chain so yaw/pitch clamps are anatomical.
	baseAnimRot := aimChainBase(rp, gl, chain)

	localDir := baseAnimRot.Inverse().RotateVec3(toTarget.Norm())
	yaw := math.Atan2(float64(localDir.X), float64(localDir.Z))
	horiz := math.Hypot(float64(localDir.X), float64(localDir.Z))
	pitch := math.Atan2(float64(localDir.Y), horiz)

	const deg2rad = math.Pi / 180.0
	maxYaw := rigIKMaxLookYawDeg * deg2rad
	maxPitch := rigIKMaxLookPitchDeg * deg2rad
	yaw = min(maxYaw, max(-maxYaw, yaw))
	pitch = min(maxPitch, max(-maxPitch, pitch))

	turnAimChain(rp, local, chain, nil, func(share float64) math3d.Quat {
		return aimTurn(baseAnimRot, yaw*weight*share, pitch*weight*share)
	})
}

// aimEye turns an eye joint, whose +Z looks out of the pupil at rest, toward target within the eyes' limits, blended by weight.
func aimEye(rp *rigPose, local []math3d.Transform, eye int, target math3d.Vec3, weight float64) {
	gl := rp.globals(local)
	to := target.Sub(gl[eye].Pos)
	if to.LenSq() < 1e-10 {
		return
	}
	base := rp.parentG(gl, eye).Rot.Mul(rp.restLocal[eye].Rot).Norm()
	d := base.Inverse().RotateVec3(to.Norm())
	const deg2rad = math.Pi / 180.0
	yaw := min(rigIKMaxEyeYawDeg*deg2rad, max(-rigIKMaxEyeYawDeg*deg2rad, math.Atan2(float64(d.X), float64(d.Z))))
	pitch := min(rigIKMaxEyePitchDeg*deg2rad, max(-rigIKMaxEyePitchDeg*deg2rad, math.Atan2(float64(d.Y), math.Hypot(float64(d.X), float64(d.Z)))))
	local[eye].Rot = rp.restLocal[eye].Rot.Mul(rotY(yaw * weight).Mul(rotX(-pitch * weight))).Norm()
}

// aimChainBase is the torso frame an aim chain turns in: the rotation of the bone below the chain away from its rest, the identity when the chain starts at a root.
func aimChainBase(rp *rigPose, gl []math3d.Transform, chain []rigIKAimBone) math3d.Quat {
	if p := rp.parents[chain[0].joint]; p >= 0 {
		return gl[p].Rot.Mul(rp.restG[p].Rot.Inverse()).Norm()
	}
	return math3d.QuatIdentity()
}

// aimTurn is the model-space rotation of turning yaw radians about base's up axis and pitch radians about its right axis, pitch first, so a positive pitch raises a forward direction.
func aimTurn(base math3d.Quat, yaw, pitch float64) math3d.Quat {
	return base.Mul(rotY(yaw).Mul(rotX(-pitch))).Mul(base.Inverse()).Norm()
}

// turnAimChain turns chain in model space, each bone by turn of its cumulative share of the turn, so the last bone, with shares summing to 1, takes the whole turn. Each of followers, bones that ride the chain such as an upper arm holding a weapon, is then given the whole turn as well, keeping it rigid with the last bone.
func turnAimChain(rp *rigPose, local []math3d.Transform, chain []rigIKAimBone, followers []int, turn func(share float64) math3d.Quat) {
	gl := rp.globals(local)
	origWorlds := make([]math3d.Quat, len(chain))
	for i, b := range chain {
		origWorlds[i] = gl[b.joint].Rot.Norm()
	}
	origFollowers := make([]math3d.Quat, len(followers))
	for i, f := range followers {
		origFollowers[i] = gl[f].Rot.Norm()
	}

	cumShare := 0.0
	for i, b := range chain {
		cumShare += b.share
		desiredWorld := turn(cumShare).Mul(origWorlds[i]).Norm()
		local[b.joint].Rot = rp.parentG(gl, b.joint).Rot.Inverse().Mul(desiredWorld).Norm()
		gl = rp.globals(local)
	}
	whole := turn(cumShare)
	for i, f := range followers {
		desiredWorld := whole.Mul(origFollowers[i]).Norm()
		local[f].Rot = rp.parentG(gl, f).Rot.Inverse().Mul(desiredWorld).Norm()
		gl = rp.globals(local)
	}
}
