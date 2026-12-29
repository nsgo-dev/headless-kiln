package animbvh

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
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
	// Clip names the animation clip in the document to post-process, by name or 0-based index; empty selects the only clip, and fails on a document of several.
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

// RigIKReport summarizes the foot-locking, floor clamping and aim-IK post-processing pass.
type RigIKReport struct {
	Source                 string                    `json:"source"`
	Duration               float64                   `json:"duration"`
	FramesProcessed        int                       `json:"framesProcessed"`
	LeftLockWindows        []animcore.FootLockWindow `json:"leftLockWindows"`
	RightLockWindows       []animcore.FootLockWindow `json:"rightLockWindows"`
	FootSlideBeforeMeters  float64                   `json:"footSlideBeforeMeters"`
	FootSlideAfterMeters   float64                   `json:"footSlideAfterMeters"`
	SlideReductionPercent  float64                   `json:"slideReductionPercent"`
	FloorPenetrationsFixed int                       `json:"floorPenetrationsFixed"`
	LookAtApplied          bool                      `json:"lookAtApplied,omitempty"`
	// EyesAimed names the eye joints the look-at turned toward the target after the head, as kiln rig -face-bones adds them.
	EyesAimed []string `json:"eyesAimed,omitempty"`
	// NoContact says why LockFeet found no foot planted, empty when it found one.
	NoContact string `json:"noContact,omitempty"`
}

type RigIKAimBone struct {
	Joint int     `json:"-" yaml:"-" xml:"-"`
	Share float64 `json:"-" yaml:"-" xml:"-"`
}

// ApplyRigIK runs composable foot-locking, floor-height clamping and head/torso look-at aim-IK on an animated humanoid glTF document.
func ApplyRigIK(doc *gltf.Document, o RigIKOptions) (scenecore4.GLBNodeAnimation, RigIKReport, error) {
	rep := RigIKReport{
		LeftLockWindows:  []animcore.FootLockWindow{},
		RightLockWindows: []animcore.FootLockWindow{},
	}
	var none scenecore4.GLBNodeAnimation
	if doc == nil {
		return none, rep, errors.New("rigik: nil glTF document")
	}
	if len(doc.Animations) == 0 {
		return none, rep, errors.New("rigik: the model has no animations")
	}
	if o.FPS == 0 {
		o.FPS = 30
	}
	if o.FPS < 1 || o.FPS > animcore.MaxFPS {
		return none, rep, fmt.Errorf("rigik: fps must be between 1 and %d, got %d", animcore.MaxFPS, o.FPS)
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

	ai, err := animcore.OneClip(doc, o.Clip)
	if err != nil {
		return none, rep, fmt.Errorf("rigik: %w", err)
	}
	rep.Source = doc.Animations[ai].Name

	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("rigik: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)

	boneMap, err := animcore.DetectRigBoneMap(doc)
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
	legs := [2]animcore.RigIKLeg{
		ResolveRigIKLeg(rp, resolveSlot("upper_leg_l"), resolveSlot("lower_leg_l"), resolveSlot("foot_l")),
		ResolveRigIKLeg(rp, resolveSlot("upper_leg_r"), resolveSlot("lower_leg_r"), resolveSlot("foot_r")),
	}
	if (o.LockFeet || o.ClampFloor) && !legs[0].Valid && !legs[1].Valid {
		return none, rep, errors.New("rigik: could not detect humanoid leg chains (upper_leg_l/r -> lower_leg_l/r -> foot_l/r)")
	}

	var aimChain []RigIKAimBone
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

	c := animcore.SampledClip{Times: animcore.FrameTimes(dur, o.FPS)}
	nFrames := len(c.Times)
	c.Frames = make([][]math3d.Transform, nFrames)
	for k, t := range c.Times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		c.Frames[k] = slices.Clone(player.LocalTransforms())
	}

	// Capture world-space foot positions before post-processing and detect contact windows.
	var windows [2][]animcore.FootLockWindow
	var slideBefore float64
	var missed []string
	for side, leg := range legs {
		if !leg.Valid {
			continue
		}
		origPos := sampleJointWorldPositions(rp, c.Frames, leg.Foot)
		wins := detectFootLockWindows(origPos, c.Times, float64(rp.RestG[leg.Foot].Pos.Y), o.FloorY, o.HeightThresh, o.SpeedThresh)
		windows[side] = wins
		slideBefore += measureFootSlide(origPos, wins)
		if len(wins) == 0 {
			missed = append(missed, footContactMiss(rig.BoneName(leg.Foot), origPos, c.Times, footContactHeight(origPos, float64(rp.RestG[leg.Foot].Pos.Y), o.FloorY, o.HeightThresh)))
		}
	}
	if o.LockFeet && len(windows[0])+len(windows[1]) == 0 {
		rep.NoContact = strings.Join(missed, "; ")
	}
	rep.LeftLockWindows = windows[0]
	rep.RightLockWindows = windows[1]
	rep.FootSlideBeforeMeters = animcore.R6(slideBefore)

	// Pass 1: Foot-slide elimination via contact pin windows + Hermite blend + analytical 2-bone leg IK.
	if o.LockFeet {
		for side, leg := range legs {
			if !leg.Valid || len(windows[side]) == 0 {
				continue
			}
			locks := windows[side]
			if travel, ok := loopTravel(rp, c.Frames, hips, legs); ok {
				locks = loopLockWindows(locks, c.Times, travel, math3d.Vec3{})
			}
			applyFootLockPass(rp, c.Frames, hips, leg, footSole(doc, rp, leg.Foot), locks, o.FloorY, o.BlendFrames)
		}
	}

	// Pass 2: Floor penetration clamping on every frame.
	if o.ClampFloor {
		for k := range nFrames {
			for _, leg := range legs {
				if !leg.Valid {
					continue
				}
				if clampFootToFloor(rp, c.Frames[k], hips, leg, o.FloorY) {
					rep.FloorPenetrationsFixed++
				}
			}
		}
	}

	// Pass 3: Head and upper-body look-at aim-IK.
	if o.LookAt != nil && o.LookWeight > 0 && len(aimChain) > 0 {
		target := math3d.Vec3{X: float32(o.LookAt[0]), Y: float32(o.LookAt[1]), Z: float32(o.LookAt[2])}
		for k := range nFrames {
			applyLookAtAimIK(rp, c.Frames[k], aimChain, target, o.LookWeight)
		}
		rep.LookAtApplied = true
		// The eyes then take up what the head's limits and weight left of the turn.
		for _, slot := range []string{"eye_l", "eye_r"} {
			eye := resolveSlot(slot)
			if eye < 0 || !rig.IsDescendant(aimChain[len(aimChain)-1].Joint, eye) {
				continue
			}
			for k := range nFrames {
				aimEye(rp, c.Frames[k], eye, target, o.LookWeight)
			}
			rep.EyesAimed = append(rep.EyesAimed, boneMap.Bones[slot])
		}
	}

	// Measure post-IK foot slide over the same detected contact windows.
	var slideAfter float64
	for side, leg := range legs {
		if !leg.Valid || len(windows[side]) == 0 {
			continue
		}
		afterPos := sampleJointWorldPositions(rp, c.Frames, leg.Foot)
		slideAfter += measureFootSlide(afterPos, windows[side])
	}
	rep.FootSlideAfterMeters = animcore.R6(slideAfter)
	if slideBefore > 1e-9 {
		rep.SlideReductionPercent = animcore.R6((slideBefore - slideAfter) / slideBefore * 100.0)
	}
	rep.Duration = animcore.R6(dur)
	rep.FramesProcessed = nFrames

	an := rp.Animation(rep.Source, c)
	// Preserve morph target weight channels from the source clip.
	SampleMorphsForCurve(&an, doc, ai, c.Times)

	// Preserve clip events.
	for _, ev := range srcClip.Events {
		t := float64(ev.Time)
		if t >= -1e-6 && t <= dur+1e-6 {
			an.Events = append(an.Events, scenecore2.GLBClipEvent{
				Time:    float32(animcore.R6(min(dur, max(0, t)))),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
	}
	slices.SortStableFunc(an.Events, func(a, b scenecore2.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })

	return an, rep, nil
}

// ResolveRigIKLeg returns the two-bone chain from upper through lower to foot, invalid when a joint is missing, out of hierarchy order or of no length.
func ResolveRigIKLeg(rp *animclipedit.RigPose, upper, lower, foot int) animcore.RigIKLeg {
	if upper < 0 || lower < 0 || foot < 0 {
		return animcore.RigIKLeg{}
	}
	if !rp.Rig.IsDescendant(upper, lower) || !rp.Rig.IsDescendant(lower, foot) {
		return animcore.RigIKLeg{}
	}
	u, k, f := rp.RestG[upper].Pos, rp.RestG[lower].Pos, rp.RestG[foot].Pos
	l1, l2 := k.Sub(u).Len(), f.Sub(k).Len()
	if l1 < 1e-5 || l2 < 1e-5 {
		return animcore.RigIKLeg{}
	}
	return animcore.RigIKLeg{
		Upper:  upper,
		Lower:  lower,
		Foot:   foot,
		Length: l1 + l2,
		Valid:  true,
	}
}

func buildAimChain(rig *anim3d.Rig, chest, upperChest, spine, neck, head int) []RigIKAimBone {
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
		var chain []RigIKAimBone
		switch {
		case torso >= 0 && neck >= 0:
			chain = []RigIKAimBone{{torso, 0.15}, {neck, 0.15}, {head, 0.70}}
		case neck >= 0:
			chain = []RigIKAimBone{{neck, 0.30}, {head, 0.70}}
		case torso >= 0:
			chain = []RigIKAimBone{{torso, 0.30}, {head, 0.70}}
		default:
			chain = []RigIKAimBone{{head, 1.0}}
		}
		return chain
	}
	if torso >= 0 && neck >= 0 && rig.IsDescendant(torso, neck) {
		return []RigIKAimBone{{torso, 0.5}, {neck, 0.5}}
	}
	if neck >= 0 {
		return []RigIKAimBone{{neck, 1.0}}
	}
	if torso >= 0 {
		return []RigIKAimBone{{torso, 1.0}}
	}
	return nil
}

func sampleJointWorldPositions(rp *animclipedit.RigPose, frames [][]math3d.Transform, joint int) []math3d.Vec3 {
	out := make([]math3d.Vec3, len(frames))
	for k, local := range frames {
		out[k] = rp.Globals(local)[joint].Pos
	}
	return out
}

// footContactHeight is the height at or below which a foot joint can be planted: thresh above where the joint stands, which for an ankle is its rest height rather than the floor, or its lowest height in the clip when that is lower, as on a clip that walks on its toes or crouches, and never under the floor.
func footContactHeight(pos []math3d.Vec3, restFootY, floorY, thresh float64) float64 {
	low := restFootY
	for _, p := range pos {
		low = min(low, float64(p.Y))
	}
	return max(floorY, low) + thresh
}

// footSpeed is how fast pos moves about key k.
func footSpeed(pos []math3d.Vec3, times []float64, k int) float64 {
	k0, k1 := max(0, k-1), min(len(pos)-1, k+1)
	dt := times[k1] - times[k0]
	if dt <= 1e-9 {
		return 0
	}
	return float64(pos[k1].Sub(pos[k0]).Len()) / dt
}

// footContactMiss says why the foot joint name, at pos, never counts as planted below height.
func footContactMiss(name string, pos []math3d.Vec3, times []float64, height float64) string {
	low, slow := math.Inf(1), math.Inf(1)
	for k, p := range pos {
		low = min(low, float64(p.Y))
		if float64(p.Y) <= height+1e-6 {
			slow = min(slow, footSpeed(pos, times, k))
		}
	}
	if math.IsInf(slow, 1) {
		return fmt.Sprintf("%s never comes below %.3g m (its lowest is %.3g m)", name, height, low)
	}
	return fmt.Sprintf("%s moves at %.3g m/s or faster while below %.3g m", name, slow, height)
}

func detectFootLockWindows(pos []math3d.Vec3, times []float64, restFootY, floorY, heightThresh, speedThresh float64) []animcore.FootLockWindow {
	n := len(pos)
	if n < 2 {
		return []animcore.FootLockWindow{}
	}
	height := footContactHeight(pos, restFootY, floorY, heightThresh)
	contact := make([]bool, n)
	for k := range n {
		contact[k] = float64(pos[k].Y) <= height+1e-6 && footSpeed(pos, times, k) <= speedThresh+1e-6
	}

	windows := []animcore.FootLockWindow{}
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
		if restFootY >= floorY && restFootY <= height {
			footHeight = restFootY - floorY
		} else {
			footHeight = min(height-floorY, sumH/count)
		}
		anchorY := floorY + footHeight

		windows = append(windows, animcore.FootLockWindow{
			StartFrame: start,
			EndFrame:   end,
			StartTime:  animcore.R6(times[start]),
			EndTime:    animcore.R6(times[end]),
			Anchor:     [3]float64{animcore.R6(anchorX), animcore.R6(anchorY), animcore.R6(anchorZ)},
		})
	}
	return windows
}

func measureFootSlide(pos []math3d.Vec3, windows []animcore.FootLockWindow) float64 {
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

// loopTravel reports whether a clip's last frame holds its first frame's pose from the hips down, moved over the ground by travel, so its frames can be played again from there.
func loopTravel(rp *animclipedit.RigPose, frames [][]math3d.Transform, hips int, legs [2]animcore.RigIKLeg) (travel math3d.Vec3, ok bool) {
	if len(frames) < 3 {
		return travel, false
	}
	first, last := rp.Globals(frames[0]), rp.Globals(frames[len(frames)-1])
	joints := []int{}
	size := 0.0
	if hips >= 0 {
		joints = append(joints, hips)
	}
	for _, l := range legs {
		if l.Valid {
			joints = append(joints, l.Upper, l.Lower, l.Foot)
			size = max(size, float64(l.Length))
		}
	}
	for i, j := range joints {
		d := last[j].Pos.Sub(first[j].Pos)
		if i == 0 {
			travel = d
		}
		if QuatAngle(first[j].Rot.Inverse().Mul(last[j].Rot)) > 0.5 || float64(d.Sub(travel).Len()) > 5e-3*size {
			return travel, false
		}
	}
	return travel, len(joints) > 0
}

// loopLockWindows returns wins, the lock windows of a clip that loops with travel, as the clip played over and over has them: a window that runs to the last frame and one that starts on the first are one contact with one anchor, and every window comes again a cycle before and after itself, its frames outside the clip's, so the weight at the last frame is the weight at the first. drift is the velocity the anchors move with.
func loopLockWindows(wins []animcore.FootLockWindow, times []float64, travel, drift math3d.Vec3) []animcore.FootLockWindow {
	if len(wins) == 0 {
		return wins
	}
	last := len(times) - 1
	cycle := times[last] - times[0]
	shift := func(w animcore.FootLockWindow, n int) animcore.FootLockWindow {
		w.StartFrame += n * last
		w.EndFrame += n * last
		w.StartTime += float64(n) * cycle
		w.EndTime += float64(n) * cycle
		for i, d := range [3]float32{travel.X, travel.Y, travel.Z} {
			w.Anchor[i] += float64(n) * float64(d)
		}
		return w
	}
	wins = slices.Clone(wins)
	if a, b := wins[0], wins[len(wins)-1]; len(wins) > 1 && a.StartFrame == 0 && b.EndFrame == last {
		next := shift(a, 1)
		na, nb := float64(a.EndFrame-a.StartFrame+1), float64(b.EndFrame-b.StartFrame+1)
		for i, d := range [3]float32{drift.X, drift.Y, drift.Z} {
			b.Anchor[i] = (nb*b.Anchor[i] + na*(next.Anchor[i]+float64(d)*(b.StartTime-next.StartTime))) / (na + nb)
		}
		b.EndFrame, b.EndTime = next.EndFrame, next.EndTime
		wins = append(wins[1:len(wins)-1], b)
	}
	out := make([]animcore.FootLockWindow, 0, 3*len(wins))
	for n := -1; n <= 1; n++ {
		for _, w := range wins {
			out = append(out, shift(w, n))
		}
	}
	return out
}

// footSole returns the skin of foot and of the joints below it, in the foot joint's rest space.
func footSole(doc *gltf.Document, rp *animclipedit.RigPose, foot int) []math3d.Vec3 {
	inv := rp.RestG[foot].Inverse()
	var sole []math3d.Vec3
	animclipedit.RestSkin(doc, rp, func(p math3d.Vec3, j int, _ float32) {
		if j == foot || rp.Rig.IsDescendant(foot, j) {
			sole = append(sole, inv.TransformPoint(p))
		}
	})
	return sole
}

// applyFootLockPass pins leg's foot to the anchors of windows. A foot that rolls onto its toe or heel lifts its joint, so the joint is not brought down to the anchor's height but only until sole, the foot's skin in the joint's space, stands on the floor.
func applyFootLockPass(rp *animclipedit.RigPose, frames [][]math3d.Transform, hips int, leg animcore.RigIKLeg, sole []math3d.Vec3, windows []animcore.FootLockWindow, floorY float64, blendFrames int) {
	for k := range frames {
		bestW, wi := footLockWeight(k, windows, blendFrames)
		if bestW <= 0 {
			continue
		}
		w := windows[wi]
		bestAnchor := math3d.Vec3{X: float32(w.Anchor[0]), Y: float32(w.Anchor[1]), Z: float32(w.Anchor[2])}
		gl := rp.Globals(frames[k])
		curPos := gl[leg.Foot].Pos
		stand := float32(math.Inf(-1))
		for _, v := range sole {
			stand = max(stand, float32(floorY)-(gl[leg.Foot].TransformPoint(v).Y-curPos.Y))
		}
		bestAnchor.Y = max(bestAnchor.Y, min(stand, curPos.Y))
		target := curPos.Lerp(bestAnchor, float32(bestW))
		solveLegTwoBoneIK(rp, frames[k], hips, leg, target)
	}
}

// footLockWeight returns how strongly frame k is pinned by windows, 1 inside a window and a Hermite ease over blendFrames frames around it, and the index of the window that pins it hardest; the weight is 0 when none does.
func footLockWeight(k int, windows []animcore.FootLockWindow, blendFrames int) (float64, int) {
	bestW, best := 0.0, -1
	for wi, w := range windows {
		var weight float64
		switch {
		case k >= w.StartFrame && k <= w.EndFrame:
			weight = 1.0
		case blendFrames > 0 && k < w.StartFrame && w.StartFrame-k <= blendFrames:
			// Do not blend past the midpoint with the previous window. The frames of a window a cycle back are negative, which halving would round the other way.
			if wi > 0 && 2*k <= windows[wi-1].EndFrame+w.StartFrame {
				continue
			}
			u := 1.0 - float64(w.StartFrame-k)/float64(blendFrames+1)
			weight = hermiteSmoothstep(u)
		case blendFrames > 0 && k > w.EndFrame && k-w.EndFrame <= blendFrames:
			// Do not blend past the midpoint with the next window.
			if wi+1 < len(windows) && 2*k > w.EndFrame+windows[wi+1].StartFrame {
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

func clampFootToFloor(rp *animclipedit.RigPose, local []math3d.Transform, hips int, leg animcore.RigIKLeg, floorY float64) bool {
	gl := rp.Globals(local)
	fp := gl[leg.Foot].Pos
	if float64(fp.Y) >= floorY-1e-5 {
		return false
	}
	target := math3d.Vec3{X: fp.X, Y: float32(floorY), Z: fp.Z}
	solveLegTwoBoneIK(rp, local, hips, leg, target)

	// Guarantee the invariant even if the hip itself dropped below leg reach.
	gl = rp.Globals(local)
	if float64(gl[leg.Foot].Pos.Y) < floorY-1e-4 {
		fixedWorld := math3d.Vec3{X: gl[leg.Foot].Pos.X, Y: float32(floorY), Z: gl[leg.Foot].Pos.Z}
		local[leg.Foot].Pos = rp.ParentG(gl, leg.Foot).Inverse().TransformPoint(fixedWorld)
	}
	return true
}

func solveLegTwoBoneIK(rp *animclipedit.RigPose, local []math3d.Transform, hips int, leg animcore.RigIKLeg, target math3d.Vec3) {
	gl := rp.Globals(local)
	// Compute anatomical forward knee pole vector from hips (or +Z fallback).
	fwd := math3d.Vec3{Z: 1}
	if hips >= 0 {
		hipsRot := gl[hips].Rot.Mul(rp.RestG[hips].Rot.Inverse())
		fwd = hipsRot.RotateVec3(math3d.Vec3{Z: 1})
	}
	if fwd.LenSq() < 1e-10 {
		fwd = math3d.Vec3{Z: 1}
	} else {
		fwd = fwd.Norm()
	}
	pole := gl[leg.Lower].Pos.Add(fwd.Scale(leg.Length))
	SolveTwoBoneChain(rp, local, leg, target, pole, gl[leg.Foot].Rot.Norm())
}

// SolveTwoBoneChain turns chain's upper and lower joints so its end reaches target, bending towards pole, and gives the end the model-space rotation endRot.
func SolveTwoBoneChain(rp *animclipedit.RigPose, local []math3d.Transform, chain animcore.RigIKLeg, target, pole math3d.Vec3, endRot math3d.Quat) {
	gl := rp.Globals(local)
	u, k, f := gl[chain.Upper].Pos, gl[chain.Lower].Pos, gl[chain.Foot].Pos
	_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(u, k, f, target, pole)
	upperWorld := rootRot.Mul(gl[chain.Upper].Rot).Norm()
	lowerWorld := midRot.Mul(rootRot).Mul(gl[chain.Lower].Rot).Norm()

	local[chain.Upper].Rot = rp.ParentG(gl, chain.Upper).Rot.Inverse().Mul(upperWorld).Norm()
	gl = rp.Globals(local)
	local[chain.Lower].Rot = rp.ParentG(gl, chain.Lower).Rot.Inverse().Mul(lowerWorld).Norm()
	gl = rp.Globals(local)
	local[chain.Foot].Rot = rp.ParentG(gl, chain.Foot).Rot.Inverse().Mul(endRot).Norm()
}

func applyLookAtAimIK(rp *animclipedit.RigPose, local []math3d.Transform, chain []RigIKAimBone, target math3d.Vec3, weight float64) {
	gl := rp.Globals(local)
	refBone := chain[len(chain)-1].Joint
	toTarget := target.Sub(gl[refBone].Pos)
	if toTarget.LenSq() < 1e-10 {
		return
	}

	// Measure target direction in the torso frame below the aim chain so yaw/pitch clamps are anatomical.
	baseAnimRot := AimChainBase(rp, gl, chain)

	localDir := baseAnimRot.Inverse().RotateVec3(toTarget.Norm())
	yaw := math.Atan2(float64(localDir.X), float64(localDir.Z))
	horiz := math.Hypot(float64(localDir.X), float64(localDir.Z))
	pitch := math.Atan2(float64(localDir.Y), horiz)

	const deg2rad = math.Pi / 180.0
	maxYaw := rigIKMaxLookYawDeg * deg2rad
	maxPitch := rigIKMaxLookPitchDeg * deg2rad
	yaw = min(maxYaw, max(-maxYaw, yaw))
	pitch = min(maxPitch, max(-maxPitch, pitch))

	TurnAimChain(rp, local, chain, nil, func(share float64) math3d.Quat {
		return aimTurn(baseAnimRot, yaw*weight*share, pitch*weight*share)
	})
}

// aimEye turns an eye joint, whose +Z looks out of the pupil at rest, toward target within the eyes' limits, blended by weight.
func aimEye(rp *animclipedit.RigPose, local []math3d.Transform, eye int, target math3d.Vec3, weight float64) {
	gl := rp.Globals(local)
	to := target.Sub(gl[eye].Pos)
	if to.LenSq() < 1e-10 {
		return
	}
	base := rp.ParentG(gl, eye).Rot.Mul(rp.RestLocal[eye].Rot).Norm()
	d := base.Inverse().RotateVec3(to.Norm())
	const deg2rad = math.Pi / 180.0
	yaw := min(rigIKMaxEyeYawDeg*deg2rad, max(-rigIKMaxEyeYawDeg*deg2rad, math.Atan2(float64(d.X), float64(d.Z))))
	pitch := min(rigIKMaxEyePitchDeg*deg2rad, max(-rigIKMaxEyePitchDeg*deg2rad, math.Atan2(float64(d.Y), math.Hypot(float64(d.X), float64(d.Z)))))
	local[eye].Rot = rp.RestLocal[eye].Rot.Mul(animcore.RotY(yaw * weight).Mul(animcore.RotX(-pitch * weight))).Norm()
}

// aimChainBase is the torso frame an aim chain turns in: the rotation of the bone below the chain away from its rest, the identity when the chain starts at a root.
func AimChainBase(rp *animclipedit.RigPose, gl []math3d.Transform, chain []RigIKAimBone) math3d.Quat {
	if p := rp.Parents[chain[0].Joint]; p >= 0 {
		return gl[p].Rot.Mul(rp.RestG[p].Rot.Inverse()).Norm()
	}
	return math3d.QuatIdentity()
}

// aimTurn is the model-space rotation of turning yaw radians about base's up axis and pitch radians about its right axis, pitch first, so a positive pitch raises a forward direction.
func aimTurn(base math3d.Quat, yaw, pitch float64) math3d.Quat {
	return base.Mul(animcore.RotY(yaw).Mul(animcore.RotX(-pitch))).Mul(base.Inverse()).Norm()
}

// turnAimChain turns chain in model space, each bone by turn of its cumulative share of the turn, so the last bone, with shares summing to 1, takes the whole turn. Each of followers, bones that ride the chain such as an upper arm holding a weapon, is then given the whole turn as well, keeping it rigid with the last bone.
func TurnAimChain(rp *animclipedit.RigPose, local []math3d.Transform, chain []RigIKAimBone, followers []int, turn func(share float64) math3d.Quat) {
	gl := rp.Globals(local)
	origWorlds := make([]math3d.Quat, len(chain))
	for i, b := range chain {
		origWorlds[i] = gl[b.Joint].Rot.Norm()
	}
	origFollowers := make([]math3d.Quat, len(followers))
	for i, f := range followers {
		origFollowers[i] = gl[f].Rot.Norm()
	}

	cumShare := 0.0
	for i, b := range chain {
		cumShare += b.Share
		desiredWorld := turn(cumShare).Mul(origWorlds[i]).Norm()
		local[b.Joint].Rot = rp.ParentG(gl, b.Joint).Rot.Inverse().Mul(desiredWorld).Norm()
		gl = rp.Globals(local)
	}
	whole := turn(cumShare)
	for i, f := range followers {
		desiredWorld := whole.Mul(origFollowers[i]).Norm()
		local[f].Rot = rp.ParentG(gl, f).Rot.Inverse().Mul(desiredWorld).Norm()
		gl = rp.Globals(local)
	}
}
