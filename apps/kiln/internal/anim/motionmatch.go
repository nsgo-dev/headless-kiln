package anim

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// Motion Matching CLI operation names.
const (
	ClipDatabase = "database"
	ClipSearch   = "search"
)

const (
	motionDatabaseVersion = 1
	motionFeatureDim      = 25
	motionMinStd          = 1e-4
)

// motionTrajectoryHorizons are the future prediction offsets in seconds.
var motionTrajectoryHorizons = [3]float64{0.2, 0.4, 0.6}

// motionFeatureNames lists the 25 scalar feature dimensions in normalization order.
var motionFeatureNames = []string{
	"leftFootPos.x", "leftFootPos.y", "leftFootPos.z",
	"rightFootPos.x", "rightFootPos.y", "rightFootPos.z",
	"leftFootVel.x", "leftFootVel.y", "leftFootVel.z",
	"rightFootVel.x", "rightFootVel.y", "rightFootVel.z",
	"hipVel.x", "hipVel.y", "hipVel.z", "hipVel.yaw",
	"traj0.2.x", "traj0.2.z", "traj0.2.yaw",
	"traj0.4.x", "traj0.4.z", "traj0.4.yaw",
	"traj0.6.x", "traj0.6.z", "traj0.6.yaw",
}

// MotionHipVel holds character-root-relative linear velocity (m/s) and yaw angular velocity (rad/s).
type MotionHipVel struct {
	Linear [3]float64 `json:"linear"`
	Yaw    float64    `json:"yaw"`
}

// TrajectorySample holds the predicted root-relative horizontal [x, z] offset (m) and facing yaw delta (rad) at +DT seconds.
type TrajectorySample struct {
	DT       float64    `json:"dt"`
	Offset   [2]float64 `json:"offset"`
	YawDelta float64    `json:"yawDelta"`
}

// MotionFrameFeature is one sampled frame's character-root-relative Motion Matching pose and trajectory feature vector.
type MotionFrameFeature struct {
	Clip             string              `json:"clip"`
	Frame            int                 `json:"frame"`
	Time             float64             `json:"time"`
	LeftFootPos      [3]float64          `json:"leftFootPos"`
	RightFootPos     [3]float64          `json:"rightFootPos"`
	LeftFootVel      [3]float64          `json:"leftFootVel"`
	RightFootVel     [3]float64          `json:"rightFootVel"`
	HipVel           MotionHipVel        `json:"hipVel"`
	LeftContact      bool                `json:"leftContact"`
	RightContact     bool                `json:"rightContact"`
	FutureTrajectory [3]TrajectorySample `json:"futureTrajectory"`
}

// MotionNormalization stores per-feature mean and standard deviation across a MotionDatabase so Euclidean queries are scale-invariant.
type MotionNormalization struct {
	Features []string  `json:"features"`
	Mean     []float64 `json:"mean"`
	Std      []float64 `json:"std"`
}

// MotionClipMeta summarizes one indexed clip inside a MotionDatabase.
type MotionClipMeta struct {
	Name       string  `json:"name"`
	Duration   float64 `json:"duration"`
	Frames     int     `json:"frames"`
	StartIndex int     `json:"startIndex"`
}

// MotionDatabase is a serializable Motion Matching feature database built from one or more animation clips.
type MotionDatabase struct {
	Version       int                  `json:"version"`
	FPS           int                  `json:"fps"`
	HipsBone      string               `json:"hipsBone"`
	LeftFootBone  string               `json:"leftFootBone"`
	RightFootBone string               `json:"rightFootBone"`
	Clips         []MotionClipMeta     `json:"clips"`
	Normalization MotionNormalization  `json:"normalization"`
	Frames        []MotionFrameFeature `json:"frames"`
}

// MotionDatabaseOptions configures BuildMotionDatabase.
type MotionDatabaseOptions struct {
	// Clips lists the clip names to index; empty or ["all"] indexes every named clip in the document.
	Clips []string
	// FPS is the uniform sampling rate in frames per second (default 30).
	FPS int
	// Map maps humanoid roles to rig bone names; nil infers from VRM metadata or bone names.
	Map *anim3d.BoneMap
}

// MotionDatabaseReport summarizes what BuildMotionDatabase produced.
type MotionDatabaseReport struct {
	FPS           int              `json:"fps"`
	HipsBone      string           `json:"hipsBone"`
	LeftFootBone  string           `json:"leftFootBone"`
	RightFootBone string           `json:"rightFootBone"`
	Clips         []MotionClipMeta `json:"clips"`
	TotalFrames   int              `json:"totalFrames"`
	FeatureDim    int              `json:"featureDim"`
}

// MotionSearchWeights weights the normalized pose, velocity, trajectory and foot-contact cost terms.
type MotionSearchWeights struct {
	Pose       float64
	Vel        float64
	Trajectory float64
	Contact    float64
}

func defaultMotionSearchWeights(w MotionSearchWeights) MotionSearchWeights {
	if w.Pose <= 0 {
		w.Pose = 1.0
	}
	if w.Vel <= 0 {
		w.Vel = 1.0
	}
	if w.Trajectory <= 0 {
		w.Trajectory = 0.5
	}
	if w.Contact <= 0 {
		w.Contact = 0.5
	}
	return w
}

// MotionSearchOptions configures SearchMotionTransitions.
type MotionSearchOptions struct {
	// FromClip names the source clip being transitioned out of.
	FromClip string
	// At is the query time in seconds within FromClip.
	At float64
	// ToClips names the candidate clip(s) to search; empty or ["all"] searches all clips in the database.
	ToClips []string
	// Top is the maximum number of lowest-cost transition frames to return (default 5).
	Top int
	// FPS is the sampling rate used when building a database on the fly (default 30).
	FPS int
	// Map maps humanoid roles to rig bone names; nil infers from VRM metadata or bone names.
	Map *anim3d.BoneMap
	// Database optionally supplies a pre-built MotionDatabase instead of building one from doc.
	Database *MotionDatabase
	// Weights optionally overrides the cost weights (zero fields use defaults).
	Weights MotionSearchWeights
}

// MotionMatchCandidate is one ranked transition frame returned by a Motion Matching search.
type MotionMatchCandidate struct {
	Clip         string  `json:"clip"`
	Frame        int     `json:"frame"`
	Time         float64 `json:"time"`
	Cost         float64 `json:"cost"`
	PoseCost     float64 `json:"poseCost"`
	VelCost      float64 `json:"velCost"`
	TrajCost     float64 `json:"trajCost"`
	ContactMatch bool    `json:"contactMatch"`
	LeftContact  bool    `json:"leftContact"`
	RightContact bool    `json:"rightContact"`
}

// MotionSearchReport describes the query pose and top-K lowest-cost transition frames.
type MotionSearchReport struct {
	FromClip       string                 `json:"fromClip"`
	At             float64                `json:"at"`
	ToClips        []string               `json:"toClips"`
	FPS            int                    `json:"fps"`
	CandidateCount int                    `json:"candidateCount"`
	Query          MotionFrameFeature     `json:"query"`
	Matches        []MotionMatchCandidate `json:"matches"`
}

type motionRigJoints struct {
	rig         *anim3d.Rig
	rp          *rigPose
	hips        int
	leftFoot    int
	rightFoot   int
	restHipsYaw float64
	restLeftY   float64
	restRightY  float64
	heightThr   float64
	speedThr    float64
}

func resolveMotionRigJoints(doc *gltf.Document, bm *anim3d.BoneMap) (*motionRigJoints, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return nil, fmt.Errorf("motionmatch: %w", err)
	}
	rp := newRigPose(rig)
	m := bm
	if m == nil {
		m = inferredBoneMap(doc, rig)
	}
	hips := findHipsJoint(doc, rig, rp, m)
	if hips < 0 {
		return nil, errors.New("motionmatch: could not locate a hips or root bone on the rig")
	}
	leftFoot := findFootJoint(rig, m, "LeftFoot", true)
	rightFoot := findFootJoint(rig, m, "RightFoot", false)
	if leftFoot < 0 || rightFoot < 0 {
		return nil, errors.New("motionmatch: could not locate LeftFoot and RightFoot bones on the rig (supply -map)")
	}
	restLeftY := float64(rp.restG[leftFoot].Pos.Y)
	restRightY := float64(rp.restG[rightFoot].Pos.Y)
	restGroundY := min(restLeftY, restRightY)
	legScale := float64(rp.restG[hips].Pos.Y) - restGroundY
	if legScale < 0.2 {
		legScale = max(0.2, float64(rp.restG[hips].Pos.Y))
	}
	return &motionRigJoints{
		rig:         rig,
		rp:          rp,
		hips:        hips,
		leftFoot:    leftFoot,
		rightFoot:   rightFoot,
		restHipsYaw: extractYaw(rp.restG[hips].Rot),
		restLeftY:   restLeftY,
		restRightY:  restRightY,
		heightThr:   0.05 * legScale,
		speedThr:    0.45 * legScale,
	}, nil
}

func findFootJoint(rig *anim3d.Rig, m *anim3d.BoneMap, role string, left bool) int {
	if m != nil {
		if name, ok := m.Bones[role]; ok && name != "" {
			if j, ok := rig.BoneIndex(name); ok {
				return j
			}
		}
	}
	sideTokens := []string{"right", "_r", ".r", "-r", "r_"}
	if left {
		sideTokens = []string{"left", "_l", ".l", "-l", "l_"}
	}
	for j := range rig.JointCount() {
		low := strings.ToLower(rig.BoneName(j))
		if !strings.Contains(low, "foot") && !strings.Contains(low, "ankle") {
			continue
		}
		for _, tok := range sideTokens {
			if strings.Contains(low, tok) {
				return j
			}
		}
	}
	return -1
}

// rotateYVec3 rotates v around the Y axis by angle radians (right-handed).
func rotateYVec3(v math3d.Vec3, angle float64) [3]float64 {
	c, s := math.Cos(angle), math.Sin(angle)
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	return [3]float64{
		x*c + z*s,
		y,
		-x*s + z*c,
	}
}

func rotateY2D(dx, dz, angle float64) [2]float64 {
	c, s := math.Cos(angle), math.Sin(angle)
	return [2]float64{
		dx*c + dz*s,
		-dx*s + dz*c,
	}
}

func r6Vec3(v [3]float64) [3]float64 {
	return [3]float64{r6(v[0]), r6(v[1]), r6(v[2])}
}

// featureVector packs a MotionFrameFeature into its 25-element scalar representation.
func (f MotionFrameFeature) featureVector() [motionFeatureDim]float64 {
	var v [motionFeatureDim]float64
	v[0], v[1], v[2] = f.LeftFootPos[0], f.LeftFootPos[1], f.LeftFootPos[2]
	v[3], v[4], v[5] = f.RightFootPos[0], f.RightFootPos[1], f.RightFootPos[2]
	v[6], v[7], v[8] = f.LeftFootVel[0], f.LeftFootVel[1], f.LeftFootVel[2]
	v[9], v[10], v[11] = f.RightFootVel[0], f.RightFootVel[1], f.RightFootVel[2]
	v[12], v[13], v[14] = f.HipVel.Linear[0], f.HipVel.Linear[1], f.HipVel.Linear[2]
	v[15] = f.HipVel.Yaw
	for i := range 3 {
		base := 16 + i*3
		v[base] = f.FutureTrajectory[i].Offset[0]
		v[base+1] = f.FutureTrajectory[i].Offset[1]
		v[base+2] = f.FutureTrajectory[i].YawDelta
	}
	return v
}

// resolveSelectedClips resolves clip names (or empty/"all" for every named clip in doc) into document animation indices.
func resolveSelectedClips(doc *gltf.Document, requested []string) ([]int, []string, error) {
	allNames := availableClipNames(doc)
	if len(allNames) == 0 {
		return nil, nil, errors.New("motionmatch: the model has no named animation clips")
	}
	useAll := len(requested) == 0
	if !useAll {
		for _, r := range requested {
			if strings.EqualFold(strings.TrimSpace(r), "all") {
				useAll = true
				break
			}
		}
	}
	var names []string
	if useAll {
		names = allNames
	} else {
		for _, raw := range requested {
			name := strings.TrimSpace(raw)
			if name == "" {
				continue
			}
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return nil, nil, errors.New("motionmatch: no clips selected")
	}
	indices := make([]int, 0, len(names))
	for _, name := range names {
		ai := findAnimationIndex(doc, name)
		if ai < 0 {
			return nil, nil, fmt.Errorf("motionmatch: the model has no clip %q (it has %v)", name, allNames)
		}
		indices = append(indices, ai)
	}
	return indices, names, nil
}

// extractClipFeatures samples doc.Animations[ai] at fps and extracts per-frame Motion Matching features.
func extractClipFeatures(doc *gltf.Document, ai int, clipName string, fps int, mj *motionRigJoints) ([]MotionFrameFeature, float64, error) {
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

	times := frameTimes(dur, fps)
	n := len(times)
	hipsPos := make([]math3d.Vec3, n)
	leftPos := make([]math3d.Vec3, n)
	rightPos := make([]math3d.Vec3, n)
	yaws := make([]float64, n)

	var prevRawYaw float64
	for k, t := range times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		g := mj.rp.globals(player.LocalTransforms())
		hipsPos[k] = g[mj.hips].Pos
		leftPos[k] = g[mj.leftFoot].Pos
		rightPos[k] = g[mj.rightFoot].Pos
		rawYaw := wrapPi(extractYaw(g[mj.hips].Rot) - mj.restHipsYaw)
		if k == 0 {
			yaws[0] = rawYaw
		} else {
			yaws[k] = yaws[k-1] + wrapPi(rawYaw-prevRawYaw)
		}
		prevRawYaw = rawYaw
	}

	// Compute world-space velocities using central differences in the interior and one-sided differences at boundaries.
	hipsWorldVel := finiteDiffVec3(hipsPos, times)
	leftWorldVel := finiteDiffVec3(leftPos, times)
	rightWorldVel := finiteDiffVec3(rightPos, times)
	yawVel := finiteDiffScalar(yaws, times)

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

	feats := make([]MotionFrameFeature, n)
	for k, t := range times {
		invYaw := -yaws[k]
		hp := hipsPos[k]
		lp := leftPos[k]
		rp := rightPos[k]

		lRel := math3d.Vec3{X: lp.X - hp.X, Y: lp.Y, Z: lp.Z - hp.Z}
		rRel := math3d.Vec3{X: rp.X - hp.X, Y: rp.Y, Z: rp.Z - hp.Z}

		lFootPos := r6Vec3(rotateYVec3(lRel, invYaw))
		rFootPos := r6Vec3(rotateYVec3(rRel, invYaw))
		lFootVel := r6Vec3(rotateYVec3(leftWorldVel[k], invYaw))
		rFootVel := r6Vec3(rotateYVec3(rightWorldVel[k], invYaw))
		hLinVel := r6Vec3(rotateYVec3(hipsWorldVel[k], invYaw))

		lLift := float64(lp.Y) - mj.restLeftY
		rLift := float64(rp.Y) - mj.restRightY
		lSpeed := float64(leftWorldVel[k].Len())
		rSpeed := float64(rightWorldVel[k].Len())
		lContact := lLift <= mj.heightThr && lSpeed <= mj.speedThr
		rContact := rLift <= mj.heightThr && rSpeed <= mj.speedThr

		var traj [3]TrajectorySample
		for i, dt := range motionTrajectoryHorizons {
			fPos, fYaw := sampleFuture(t + dt)
			off := rotateY2D(float64(fPos.X-hp.X), float64(fPos.Z-hp.Z), invYaw)
			traj[i] = TrajectorySample{
				DT:       dt,
				Offset:   [2]float64{r6(off[0]), r6(off[1])},
				YawDelta: r6(fYaw - yaws[k]),
			}
		}

		feats[k] = MotionFrameFeature{
			Clip:             clipName,
			Frame:            k,
			Time:             r6(t),
			LeftFootPos:      lFootPos,
			RightFootPos:     rFootPos,
			LeftFootVel:      lFootVel,
			RightFootVel:     rFootVel,
			HipVel:           MotionHipVel{Linear: hLinVel, Yaw: r6(yawVel[k])},
			LeftContact:      lContact,
			RightContact:     rContact,
			FutureTrajectory: traj,
		}
	}
	return feats, dur, nil
}

func finiteDiffVec3(pos []math3d.Vec3, times []float64) []math3d.Vec3 {
	n := len(pos)
	vel := make([]math3d.Vec3, n)
	if n < 2 {
		return vel
	}
	for k := range n {
		var i0, i1 int
		switch k {
		case 0:
			i0, i1 = 0, 1
		case n - 1:
			i0, i1 = n-2, n-1
		default:
			i0, i1 = k-1, k+1
		}
		dt := times[i1] - times[i0]
		if dt > 1e-9 {
			vel[k] = pos[i1].Sub(pos[i0]).Scale(float32(1.0 / dt))
		}
	}
	return vel
}

func finiteDiffScalar(vals []float64, times []float64) []float64 {
	n := len(vals)
	vel := make([]float64, n)
	if n < 2 {
		return vel
	}
	for k := range n {
		var i0, i1 int
		switch k {
		case 0:
			i0, i1 = 0, 1
		case n - 1:
			i0, i1 = n-2, n-1
		default:
			i0, i1 = k-1, k+1
		}
		dt := times[i1] - times[i0]
		if dt > 1e-9 {
			vel[k] = (vals[i1] - vals[i0]) / dt
		}
	}
	return vel
}

func computeMotionNormalization(frames []MotionFrameFeature) MotionNormalization {
	mean := make([]float64, motionFeatureDim)
	std := make([]float64, motionFeatureDim)
	n := float64(len(frames))
	if len(frames) == 0 {
		for i := range std {
			std[i] = 1.0
		}
		return MotionNormalization{
			Features: slices.Clone(motionFeatureNames),
			Mean:     mean,
			Std:      std,
		}
	}
	vecs := make([][motionFeatureDim]float64, len(frames))
	for k, f := range frames {
		v := f.featureVector()
		vecs[k] = v
		for i := range motionFeatureDim {
			mean[i] += v[i]
		}
	}
	for i := range motionFeatureDim {
		mean[i] /= n
	}
	for _, v := range vecs {
		for i := range motionFeatureDim {
			d := v[i] - mean[i]
			std[i] += d * d
		}
	}
	for i := range motionFeatureDim {
		s := math.Sqrt(std[i] / n)
		if s < motionMinStd {
			s = 1.0
		}
		mean[i] = r6(mean[i])
		std[i] = r6(s)
	}
	return MotionNormalization{
		Features: slices.Clone(motionFeatureNames),
		Mean:     mean,
		Std:      std,
	}
}

// BuildMotionDatabase samples the selected clips on a fixed FPS grid, extracts character-root-relative pose and trajectory features, and computes per-feature normalization statistics.
func BuildMotionDatabase(doc *gltf.Document, o MotionDatabaseOptions) (*MotionDatabase, MotionDatabaseReport, error) {
	fps := o.FPS
	if fps == 0 {
		fps = 30
	}
	var rep MotionDatabaseReport
	if fps <= 0 || fps > 240 {
		return nil, rep, fmt.Errorf("motionmatch: fps must be between 1 and 240, got %d", fps)
	}
	mj, err := resolveMotionRigJoints(doc, o.Map)
	if err != nil {
		return nil, rep, err
	}
	indices, names, err := resolveSelectedClips(doc, o.Clips)
	if err != nil {
		return nil, rep, err
	}

	db := &MotionDatabase{
		Version:       motionDatabaseVersion,
		FPS:           fps,
		HipsBone:      mj.rig.BoneName(mj.hips),
		LeftFootBone:  mj.rig.BoneName(mj.leftFoot),
		RightFootBone: mj.rig.BoneName(mj.rightFoot),
		Clips:         make([]MotionClipMeta, 0, len(indices)),
	}

	for i, ai := range indices {
		startIdx := len(db.Frames)
		feats, dur, err := extractClipFeatures(doc, ai, names[i], fps, mj)
		if err != nil {
			return nil, rep, err
		}
		db.Clips = append(db.Clips, MotionClipMeta{
			Name:       names[i],
			Duration:   r6(dur),
			Frames:     len(feats),
			StartIndex: startIdx,
		})
		db.Frames = append(db.Frames, feats...)
	}

	db.Normalization = computeMotionNormalization(db.Frames)
	rep = MotionDatabaseReport{
		FPS:           db.FPS,
		HipsBone:      db.HipsBone,
		LeftFootBone:  db.LeftFootBone,
		RightFootBone: db.RightFootBone,
		Clips:         slices.Clone(db.Clips),
		TotalFrames:   len(db.Frames),
		FeatureDim:    motionFeatureDim,
	}
	return db, rep, nil
}

// ExtractMotionQuery extracts the Motion Matching feature vector for clipName at time at (seconds).
// When at matches a sampled frame on the fps grid within 1e-6s it returns that exact frame feature; otherwise it interpolates the clip's sampled features at at.
func ExtractMotionQuery(doc *gltf.Document, clipName string, at float64, fps int, bm *anim3d.BoneMap) (MotionFrameFeature, error) {
	var zero MotionFrameFeature
	if fps <= 0 || fps > 240 {
		return zero, fmt.Errorf("motionmatch: fps must be between 1 and 240, got %d", fps)
	}
	if math.IsNaN(at) || math.IsInf(at, 0) || at < 0 {
		return zero, fmt.Errorf("motionmatch: query time -at must be finite and nonnegative, got %g", at)
	}
	ai := findAnimationIndex(doc, clipName)
	if ai < 0 {
		return zero, fmt.Errorf("motionmatch: the model has no clip %q (it has %v)", clipName, availableClipNames(doc))
	}
	mj, err := resolveMotionRigJoints(doc, bm)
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
			r6(p[0] + u*(q[0]-p[0])),
			r6(p[1] + u*(q[1]-p[1])),
			r6(p[2] + u*(q[2]-p[2])),
		}
	}
	var traj [3]TrajectorySample
	for i := range 3 {
		traj[i] = TrajectorySample{
			DT: a.FutureTrajectory[i].DT,
			Offset: [2]float64{
				r6(a.FutureTrajectory[i].Offset[0] + u*(b.FutureTrajectory[i].Offset[0]-a.FutureTrajectory[i].Offset[0])),
				r6(a.FutureTrajectory[i].Offset[1] + u*(b.FutureTrajectory[i].Offset[1]-a.FutureTrajectory[i].Offset[1])),
			},
			YawDelta: r6(a.FutureTrajectory[i].YawDelta + u*(b.FutureTrajectory[i].YawDelta-a.FutureTrajectory[i].YawDelta)),
		}
	}
	nearest := a
	if u >= 0.5 {
		nearest = b
	}
	return MotionFrameFeature{
		Clip:         clipName,
		Frame:        nearest.Frame,
		Time:         r6(at),
		LeftFootPos:  lerp3(a.LeftFootPos, b.LeftFootPos),
		RightFootPos: lerp3(a.RightFootPos, b.RightFootPos),
		LeftFootVel:  lerp3(a.LeftFootVel, b.LeftFootVel),
		RightFootVel: lerp3(a.RightFootVel, b.RightFootVel),
		HipVel: MotionHipVel{
			Linear: lerp3(a.HipVel.Linear, b.HipVel.Linear),
			Yaw:    r6(a.HipVel.Yaw + u*(b.HipVel.Yaw-a.HipVel.Yaw)),
		},
		LeftContact:      nearest.LeftContact,
		RightContact:     nearest.RightContact,
		FutureTrajectory: traj,
	}, nil
}

// QueryMotionDatabase ranks frames in db matching toClips (or all clips if empty/"all") by normalized weighted Euclidean distance to query, returning the top-K lowest-cost candidates and total candidate count.
func QueryMotionDatabase(db *MotionDatabase, query MotionFrameFeature, toClips []string, top int, weights MotionSearchWeights) ([]MotionMatchCandidate, int, error) {
	if db == nil {
		return nil, 0, errors.New("motionmatch: database is nil")
	}
	if len(db.Normalization.Mean) != motionFeatureDim || len(db.Normalization.Std) != motionFeatureDim {
		return nil, 0, fmt.Errorf("motionmatch: database normalization has %d/%d entries (want %d)", len(db.Normalization.Mean), len(db.Normalization.Std), motionFeatureDim)
	}
	if top <= 0 {
		top = 5
	}
	w := defaultMotionSearchWeights(weights)

	// Build target clip filter set.
	filterAll := len(toClips) == 0
	filterSet := make(map[string]bool, len(toClips))
	if !filterAll {
		for _, raw := range toClips {
			name := strings.TrimSpace(raw)
			if name == "" {
				continue
			}
			if strings.EqualFold(name, "all") {
				filterAll = true
				break
			}
			filterSet[name] = true
		}
	}
	if !filterAll && len(filterSet) == 0 {
		filterAll = true
	}

	// Verify requested target clips exist in database.
	if !filterAll {
		var have []string
		for _, cm := range db.Clips {
			have = append(have, cm.Name)
		}
		for name := range filterSet {
			if !slices.Contains(have, name) {
				return nil, 0, fmt.Errorf("motionmatch: database has no clip %q (it has %v)", name, have)
			}
		}
	}

	qVec := query.featureVector()
	mean := db.Normalization.Mean
	std := db.Normalization.Std

	var qNorm [motionFeatureDim]float64
	for i := range motionFeatureDim {
		s := std[i]
		if s < motionMinStd {
			s = 1.0
		}
		qNorm[i] = (qVec[i] - mean[i]) / s
	}

	candidates := make([]MotionMatchCandidate, 0, len(db.Frames))
	for _, f := range db.Frames {
		if !filterAll && !filterSet[f.Clip] {
			continue
		}
		cVec := f.featureVector()
		var poseSq, velSq, trajSq float64
		for i := range motionFeatureDim {
			s := std[i]
			if s < motionMinStd {
				s = 1.0
			}
			d := qNorm[i] - (cVec[i]-mean[i])/s
			d2 := d * d
			switch {
			case i < 6:
				poseSq += d2
			case i < 16:
				velSq += d2
			default:
				trajSq += d2
			}
		}
		poseCost := math.Sqrt(poseSq / 6.0)
		velCost := math.Sqrt(velSq / 10.0)
		trajCost := math.Sqrt(trajSq / 9.0)

		contactMatch := f.LeftContact == query.LeftContact && f.RightContact == query.RightContact
		var contactPen float64
		if f.LeftContact != query.LeftContact {
			contactPen += 0.5 * w.Contact
		}
		if f.RightContact != query.RightContact {
			contactPen += 0.5 * w.Contact
		}
		totalCost := w.Pose*poseCost + w.Vel*velCost + w.Trajectory*trajCost + contactPen

		candidates = append(candidates, MotionMatchCandidate{
			Clip:         f.Clip,
			Frame:        f.Frame,
			Time:         f.Time,
			Cost:         r6(totalCost),
			PoseCost:     r6(poseCost),
			VelCost:      r6(velCost),
			TrajCost:     r6(trajCost),
			ContactMatch: contactMatch,
			LeftContact:  f.LeftContact,
			RightContact: f.RightContact,
		})
	}
	if len(candidates) == 0 {
		return nil, 0, errors.New("motionmatch: no candidate frames matched the target clip filter")
	}

	// Deterministic sort: lowest cost first, breaking ties by clip name then frame index.
	slices.SortFunc(candidates, func(a, b MotionMatchCandidate) int {
		if c := cmp.Compare(a.Cost, b.Cost); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Clip, b.Clip); c != 0 {
			return c
		}
		return cmp.Compare(a.Frame, b.Frame)
	})

	total := len(candidates)
	if len(candidates) > top {
		candidates = candidates[:top]
	}
	return candidates, total, nil
}

// SearchMotionTransitions queries the motion-matching distance between FromClip@At and every candidate frame in ToClips (or a supplied Database), returning the top-K lowest-cost transition frames.
func SearchMotionTransitions(doc *gltf.Document, o MotionSearchOptions) (MotionSearchReport, error) {
	var rep MotionSearchReport
	if o.FromClip == "" {
		return rep, errors.New("motionmatch: -from clip name is required")
	}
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
		_, targetNames, err := resolveSelectedClips(doc, o.ToClips)
		if err != nil {
			return rep, err
		}
		toList = targetNames
		dbClips := slices.Clone(targetNames)
		if !slices.Contains(dbClips, o.FromClip) {
			dbClips = append(dbClips, o.FromClip)
		}
		db, _, err = BuildMotionDatabase(doc, MotionDatabaseOptions{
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

	matches, total, err := QueryMotionDatabase(db, query, toList, top, o.Weights)
	if err != nil {
		return rep, err
	}

	rep = MotionSearchReport{
		FromClip:       o.FromClip,
		At:             r6(o.At),
		ToClips:        toList,
		FPS:            fps,
		CandidateCount: total,
		Query:          query,
		Matches:        matches,
	}
	return rep, nil
}
