package animrootmotion

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func ResolveMotionRigJoints(doc *gltf.Document, bm *anim3d.BoneMap) (*animclipedit.MotionRigJoints, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, fmt.Errorf("motionmatch: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	m := bm
	if m == nil {
		m = animcore.InferredBoneMap(doc, rig)
	}
	hips := findHipsJoint(doc, rig, rp, m)
	if hips < 0 {
		return nil, errors.New("motionmatch: could not locate a hips or root bone on the rig")
	}
	leftFoot := animclipedit.FindFootJoint(rig, m, "LeftFoot", true)
	rightFoot := animclipedit.FindFootJoint(rig, m, "RightFoot", false)
	if leftFoot < 0 || rightFoot < 0 {
		return nil, errors.New("motionmatch: could not locate LeftFoot and RightFoot bones on the rig (supply -map)")
	}
	restLeftY := float64(rp.RestG[leftFoot].Pos.Y)
	restRightY := float64(rp.RestG[rightFoot].Pos.Y)
	restGroundY := min(restLeftY, restRightY)
	legScale := float64(rp.RestG[hips].Pos.Y) - restGroundY
	if legScale < 0.2 {
		legScale = max(0.2, float64(rp.RestG[hips].Pos.Y))
	}
	return &animclipedit.MotionRigJoints{
		Rig:         rig,
		Rp:          rp,
		Hips:        hips,
		LeftFoot:    leftFoot,
		RightFoot:   rightFoot,
		RestHipsYaw: ExtractYaw(rp.RestG[hips].Rot),
		RestLeftY:   restLeftY,
		RestRightY:  restRightY,
		HeightThr:   0.05 * legScale,
		SpeedThr:    0.45 * legScale,
	}, nil
}

// extractClipFeatures samples doc.Animations[ai] at fps and extracts per-frame Motion Matching features.
func extractClipFeatures(doc *gltf.Document, ai int, clipName string, fps int, mj *animclipedit.MotionRigJoints) ([]animclipedit.MotionFrameFeature, float64, error) {
	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("motionmatch: clip %q: %w", clipName, err)
	}
	player.SetLoop(false)
	dur := player.Duration().Seconds()
	if dur <= 0 {
		return nil, 0, fmt.Errorf("motionmatch: clip %q has no length", clipName)
	}

	times := animcore.FrameTimes(dur, fps)
	n := len(times)
	hipsPos := make([]math3d.Vec3, n)
	leftPos := make([]math3d.Vec3, n)
	rightPos := make([]math3d.Vec3, n)
	yaws := make([]float64, n)

	var prevRawYaw float64
	for k, t := range times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		g := mj.Rp.Globals(player.LocalTransforms())
		hipsPos[k] = g[mj.Hips].Pos
		leftPos[k] = g[mj.LeftFoot].Pos
		rightPos[k] = g[mj.RightFoot].Pos
		rawYaw := wrapPi(ExtractYaw(g[mj.Hips].Rot) - mj.RestHipsYaw)
		if k == 0 {
			yaws[0] = rawYaw
		} else {
			yaws[k] = yaws[k-1] + wrapPi(rawYaw-prevRawYaw)
		}
		prevRawYaw = rawYaw
	}

	// Compute world-space velocities using central differences in the interior and one-sided differences at boundaries.
	hipsWorldVel := animclipedit.FiniteDiffVec3(hipsPos, times)
	leftWorldVel := animclipedit.FiniteDiffVec3(leftPos, times)
	rightWorldVel := animclipedit.FiniteDiffVec3(rightPos, times)
	yawVel := animclipedit.FiniteDiffScalar(yaws, times)

	endVel := hipsWorldVel[n-1]
	endYawVel := yawVel[n-1]

	// sampleFuture returns world hips position and unwrapped yaw at time targetT, linearly interpolating in-range or extrapolating past dur.
	sampleFuture := func(targetT float64) (math3d.Vec3, float64) {
		if targetT <= times[0] {
			return hipsPos[0], yaws[0]
		}
		if targetT >= dur {
			extra := targetT - dur
			return hipsPos[n-1].Add(endVel.Scale(float32(extra))), yaws[n-1] + endYawVel*extra
		}
		idx, exact := slices.BinarySearch(times, targetT)
		if exact {
			return hipsPos[idx], yaws[idx]
		}
		if idx <= 0 {
			return hipsPos[0], yaws[0]
		}
		if idx >= n {
			return hipsPos[n-1], yaws[n-1]
		}
		t0, t1 := times[idx-1], times[idx]
		u := 0.0
		if t1 > t0 {
			u = (targetT - t0) / (t1 - t0)
		}
		pos := hipsPos[idx-1].Lerp(hipsPos[idx], float32(u))
		yaw := yaws[idx-1] + u*(yaws[idx]-yaws[idx-1])
		return pos, yaw
	}

	feats := make([]animclipedit.MotionFrameFeature, n)
	for k, t := range times {
		invYaw := -yaws[k]
		hp := hipsPos[k]
		lp := leftPos[k]
		rp := rightPos[k]

		lRel := math3d.Vec3{X: lp.X - hp.X, Y: lp.Y, Z: lp.Z - hp.Z}
		rRel := math3d.Vec3{X: rp.X - hp.X, Y: rp.Y, Z: rp.Z - hp.Z}

		lFootPos := animclipedit.R6Vec3(animclipedit.RotateYVec3(lRel, invYaw))
		rFootPos := animclipedit.R6Vec3(animclipedit.RotateYVec3(rRel, invYaw))
		lFootVel := animclipedit.R6Vec3(animclipedit.RotateYVec3(leftWorldVel[k], invYaw))
		rFootVel := animclipedit.R6Vec3(animclipedit.RotateYVec3(rightWorldVel[k], invYaw))
		hLinVel := animclipedit.R6Vec3(animclipedit.RotateYVec3(hipsWorldVel[k], invYaw))

		lLift := float64(lp.Y) - mj.RestLeftY
		rLift := float64(rp.Y) - mj.RestRightY
		lSpeed := float64(leftWorldVel[k].Len())
		rSpeed := float64(rightWorldVel[k].Len())
		lContact := lLift <= mj.HeightThr && lSpeed <= mj.SpeedThr
		rContact := rLift <= mj.HeightThr && rSpeed <= mj.SpeedThr

		var traj [3]animclipedit.TrajectorySample
		for i, dt := range animclipedit.MotionTrajectoryHorizons {
			fPos, fYaw := sampleFuture(t + dt)
			off := animclipedit.RotateY2D(float64(fPos.X-hp.X), float64(fPos.Z-hp.Z), invYaw)
			traj[i] = animclipedit.TrajectorySample{
				DT:       dt,
				Offset:   [2]float64{animcore.R6(off[0]), animcore.R6(off[1])},
				YawDelta: animcore.R6(fYaw - yaws[k]),
			}
		}

		feats[k] = animclipedit.MotionFrameFeature{
			Clip:             clipName,
			Frame:            k,
			Time:             animcore.R6(t),
			LeftFootPos:      lFootPos,
			RightFootPos:     rFootPos,
			LeftFootVel:      lFootVel,
			RightFootVel:     rFootVel,
			HipVel:           animclipedit.MotionHipVel{Linear: hLinVel, Yaw: animcore.R6(yawVel[k])},
			LeftContact:      lContact,
			RightContact:     rContact,
			FutureTrajectory: traj,
		}
	}
	return feats, dur, nil
}

// BuildMotionDatabase samples the selected clips on a fixed FPS grid, extracts character-root-relative pose and trajectory features, and computes per-feature normalization statistics.
func BuildMotionDatabase(doc *gltf.Document, o animclipedit.MotionDatabaseOptions) (*animclipedit.MotionDatabase, animclipedit.MotionDatabaseReport, error) {
	fps := o.FPS
	if fps == 0 {
		fps = 30
	}
	var rep animclipedit.MotionDatabaseReport
	if fps <= 0 || fps > 240 {
		return nil, rep, fmt.Errorf("motionmatch: fps must be between 1 and 240, got %d", fps)
	}
	mj, err := ResolveMotionRigJoints(doc, o.Map)
	if err != nil {
		return nil, rep, err
	}
	indices, names, err := animclipedit.ResolveSelectedClips(doc, o.Clips)
	if err != nil {
		return nil, rep, err
	}

	db := &animclipedit.MotionDatabase{
		Version:       animclipedit.MotionDatabaseVersion,
		FPS:           fps,
		HipsBone:      mj.Rig.BoneName(mj.Hips),
		LeftFootBone:  mj.Rig.BoneName(mj.LeftFoot),
		RightFootBone: mj.Rig.BoneName(mj.RightFoot),
		Clips:         make([]animclipedit.MotionClipMeta, 0, len(indices)),
	}

	for i, ai := range indices {
		startIdx := len(db.Frames)
		feats, dur, err := extractClipFeatures(doc, ai, names[i], fps, mj)
		if err != nil {
			return nil, rep, err
		}
		db.Clips = append(db.Clips, animclipedit.MotionClipMeta{
			Name:       names[i],
			Duration:   animcore.R6(dur),
			Frames:     len(feats),
			StartIndex: startIdx,
		})
		db.Frames = append(db.Frames, feats...)
	}

	db.Normalization = animclipedit.ComputeMotionNormalization(db.Frames)
	rep = animclipedit.MotionDatabaseReport{
		FPS:           db.FPS,
		HipsBone:      db.HipsBone,
		LeftFootBone:  db.LeftFootBone,
		RightFootBone: db.RightFootBone,
		Clips:         slices.Clone(db.Clips),
		TotalFrames:   len(db.Frames),
		FeatureDim:    animclipedit.MotionFeatureDim,
	}
	return db, rep, nil
}

// ExtractMotionQuery extracts the Motion Matching feature vector for clipName at time at (seconds).
// When at matches a sampled frame on the fps grid within 1e-6s it returns that exact frame feature; otherwise it interpolates the clip's sampled features at at.
func ExtractMotionQuery(doc *gltf.Document, clipName string, at float64, fps int, bm *anim3d.BoneMap) (animclipedit.MotionFrameFeature, error) {
	var zero animclipedit.MotionFrameFeature
	if fps <= 0 || fps > 240 {
		return zero, fmt.Errorf("motionmatch: fps must be between 1 and 240, got %d", fps)
	}
	if math.IsNaN(at) || math.IsInf(at, 0) || at < 0 {
		return zero, fmt.Errorf("motionmatch: query time -at must be finite and nonnegative, got %g", at)
	}
	ai := animcore.FindClipIndex(doc, clipName)
	if ai < 0 {
		return zero, diag.Usagef("motionmatch: the model has no clip %q (it has %v)", clipName, animcore.AvailableClipNames(doc))
	}
	mj, err := ResolveMotionRigJoints(doc, bm)
	if err != nil {
		return zero, err
	}
	feats, dur, err := extractClipFeatures(doc, ai, clipName, fps, mj)
	if err != nil {
		return zero, err
	}
	if at > dur+1e-6 {
		return zero, fmt.Errorf("motionmatch: query time %.6g s exceeds clip %q duration %.6g s", at, clipName, dur)
	}
	at = min(dur, max(0, at))
	for _, f := range feats {
		if math.Abs(f.Time-at) <= 1e-6 {
			return f, nil
		}
	}
	// Linearly interpolate between the two bracketing sampled frames.
	idx := 0
	for idx < len(feats)-1 && feats[idx+1].Time < at {
		idx++
	}
	if idx >= len(feats)-1 {
		return feats[len(feats)-1], nil
	}
	a, b := feats[idx], feats[idx+1]
	u := 0.0
	if b.Time > a.Time {
		u = (at - a.Time) / (b.Time - a.Time)
	}
	lerp3 := func(p, q [3]float64) [3]float64 {
		return [3]float64{
			animcore.R6(p[0] + u*(q[0]-p[0])),
			animcore.R6(p[1] + u*(q[1]-p[1])),
			animcore.R6(p[2] + u*(q[2]-p[2])),
		}
	}
	var traj [3]animclipedit.TrajectorySample
	for i := range 3 {
		traj[i] = animclipedit.TrajectorySample{
			DT: a.FutureTrajectory[i].DT,
			Offset: [2]float64{
				animcore.R6(a.FutureTrajectory[i].Offset[0] + u*(b.FutureTrajectory[i].Offset[0]-a.FutureTrajectory[i].Offset[0])),
				animcore.R6(a.FutureTrajectory[i].Offset[1] + u*(b.FutureTrajectory[i].Offset[1]-a.FutureTrajectory[i].Offset[1])),
			},
			YawDelta: animcore.R6(a.FutureTrajectory[i].YawDelta + u*(b.FutureTrajectory[i].YawDelta-a.FutureTrajectory[i].YawDelta)),
		}
	}
	nearest := a
	if u >= 0.5 {
		nearest = b
	}
	return animclipedit.MotionFrameFeature{
		Clip:         clipName,
		Frame:        nearest.Frame,
		Time:         animcore.R6(at),
		LeftFootPos:  lerp3(a.LeftFootPos, b.LeftFootPos),
		RightFootPos: lerp3(a.RightFootPos, b.RightFootPos),
		LeftFootVel:  lerp3(a.LeftFootVel, b.LeftFootVel),
		RightFootVel: lerp3(a.RightFootVel, b.RightFootVel),
		HipVel: animclipedit.MotionHipVel{
			Linear: lerp3(a.HipVel.Linear, b.HipVel.Linear),
			Yaw:    animcore.R6(a.HipVel.Yaw + u*(b.HipVel.Yaw-a.HipVel.Yaw)),
		},
		LeftContact:      nearest.LeftContact,
		RightContact:     nearest.RightContact,
		FutureTrajectory: traj,
	}, nil
}

// SearchMotionTransitions queries the motion-matching distance between FromClip@At and every candidate frame in ToClips (or a supplied Database), returning the top-K lowest-cost transition frames.
func SearchMotionTransitions(doc *gltf.Document, o animclipedit.MotionSearchOptions) (animclipedit.MotionSearchReport, error) {
	var rep animclipedit.MotionSearchReport
	if o.FromClip == "" {
		return rep, errors.New("motionmatch: -from clip name is required")
	}
	o.FromClip = animcore.ClipSelectorName(doc, o.FromClip)
	top := o.Top
	if top == 0 {
		top = 5
	}
	if top < 1 {
		return rep, fmt.Errorf("motionmatch: -top must be at least 1, got %d", top)
	}
	fps := o.FPS
	if o.Database != nil && o.Database.FPS > 0 {
		fps = o.Database.FPS
	}
	if fps == 0 {
		fps = 30
	}

	db := o.Database
	var toList []string
	if db == nil {
		// Determine target clips and include FromClip in the database so normalization spans both source and targets.
		_, targetNames, err := animclipedit.ResolveSelectedClips(doc, o.ToClips)
		if err != nil {
			return rep, err
		}
		toList = targetNames
		dbClips := slices.Clone(targetNames)
		if !slices.Contains(dbClips, o.FromClip) {
			dbClips = append(dbClips, o.FromClip)
		}
		db, _, err = BuildMotionDatabase(doc, animclipedit.MotionDatabaseOptions{
			Clips: dbClips,
			FPS:   fps,
			Map:   o.Map,
		})
		if err != nil {
			return rep, err
		}
	} else {
		if len(o.ToClips) == 0 || slices.ContainsFunc(o.ToClips, func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), "all") }) {
			for _, cm := range db.Clips {
				toList = append(toList, cm.Name)
			}
		} else {
			for _, raw := range o.ToClips {
				if name := strings.TrimSpace(raw); name != "" && !slices.Contains(toList, name) {
					toList = append(toList, name)
				}
			}
		}
	}

	query, err := ExtractMotionQuery(doc, o.FromClip, o.At, fps, o.Map)
	if err != nil {
		return rep, err
	}

	matches, total, err := animclipedit.QueryMotionDatabase(db, query, toList, top, o.Weights)
	if err != nil {
		return rep, err
	}

	rep = animclipedit.MotionSearchReport{
		FromClip:       o.FromClip,
		At:             animcore.R6(o.At),
		ToClips:        toList,
		FPS:            fps,
		CandidateCount: total,
		Query:          query,
		Matches:        matches,
	}
	return rep, nil
}
