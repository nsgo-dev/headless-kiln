package animclipedit

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Motion Matching CLI operation names.
const (
	ClipDatabase = "database"
	ClipSearch   = "search"
)

const (
	MotionDatabaseVersion = 1
	MotionFeatureDim      = 25
	motionMinStd          = 1e-4
)

// motionTrajectoryHorizons are the future prediction offsets in seconds.
var MotionTrajectoryHorizons = [3]float64{0.2, 0.4, 0.6}

// motionFeatureNames lists the 25 scalar feature dimensions in normalization order.
var MotionFeatureNames = []string{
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

type MotionRigJoints struct {
	Rig         *anim3d.Rig `json:"-" yaml:"-" xml:"-"`
	Rp          *RigPose
	Hips        int
	LeftFoot    int `json:"-" yaml:"-" xml:"-"`
	RightFoot   int
	RestHipsYaw float64 `json:"-" yaml:"-" xml:"-"`
	RestLeftY   float64
	RestRightY  float64
	HeightThr   float64 `json:"-" yaml:"-" xml:"-"`
	SpeedThr    float64 `json:"-" yaml:"-" xml:"-"`
}

func FindFootJoint(rig *anim3d.Rig, m *anim3d.BoneMap, role string, left bool) int {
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
func RotateYVec3(v math3d.Vec3, angle float64) [3]float64 {
	c, s := math.Cos(angle), math.Sin(angle)
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	return [3]float64{
		x*c + z*s,
		y,
		-x*s + z*c,
	}
}

func RotateY2D(dx, dz, angle float64) [2]float64 {
	c, s := math.Cos(angle), math.Sin(angle)
	return [2]float64{
		dx*c + dz*s,
		-dx*s + dz*c,
	}
}

func R6Vec3(v [3]float64) [3]float64 {
	return [3]float64{animcore.R6(v[0]), animcore.R6(v[1]), animcore.R6(v[2])}
}

// featureVector packs a MotionFrameFeature into its 25-element scalar representation.
func (f MotionFrameFeature) FeatureVector() [MotionFeatureDim]float64 {
	var v [MotionFeatureDim]float64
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
func ResolveSelectedClips(doc *gltf.Document, requested []string) ([]int, []string, error) {
	allNames := animcore.AvailableClipNames(doc)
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
			name := animcore.ClipSelectorName(doc, strings.TrimSpace(raw))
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
		ai := animcore.FindClipIndex(doc, name)
		if ai < 0 {
			return nil, nil, diag.Usagef("motionmatch: the model has no clip %q (it has %v)", name, allNames)
		}
		indices = append(indices, ai)
	}
	return indices, names, nil
}

func FiniteDiffVec3(pos []math3d.Vec3, times []float64) []math3d.Vec3 {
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

func FiniteDiffScalar(vals []float64, times []float64) []float64 {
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

func ComputeMotionNormalization(frames []MotionFrameFeature) MotionNormalization {
	mean := make([]float64, MotionFeatureDim)
	std := make([]float64, MotionFeatureDim)
	n := float64(len(frames))
	if len(frames) == 0 {
		for i := range std {
			std[i] = 1.0
		}
		return MotionNormalization{
			Features: slices.Clone(MotionFeatureNames),
			Mean:     mean,
			Std:      std,
		}
	}
	vecs := make([][MotionFeatureDim]float64, len(frames))
	for k, f := range frames {
		v := f.FeatureVector()
		vecs[k] = v
		for i := range MotionFeatureDim {
			mean[i] += v[i]
		}
	}
	for i := range MotionFeatureDim {
		mean[i] /= n
	}
	for _, v := range vecs {
		for i := range MotionFeatureDim {
			d := v[i] - mean[i]
			std[i] += d * d
		}
	}
	for i := range MotionFeatureDim {
		s := math.Sqrt(std[i] / n)
		if s < motionMinStd {
			s = 1.0
		}
		mean[i] = animcore.R6(mean[i])
		std[i] = animcore.R6(s)
	}
	return MotionNormalization{
		Features: slices.Clone(MotionFeatureNames),
		Mean:     mean,
		Std:      std,
	}
}

// QueryMotionDatabase ranks frames in db matching toClips (or all clips if empty/"all") by normalized weighted Euclidean distance to query, returning the top-K lowest-cost candidates and total candidate count.
func QueryMotionDatabase(db *MotionDatabase, query MotionFrameFeature, toClips []string, top int, weights MotionSearchWeights) ([]MotionMatchCandidate, int, error) {
	if db == nil {
		return nil, 0, errors.New("motionmatch: database is nil")
	}
	if len(db.Normalization.Mean) != MotionFeatureDim || len(db.Normalization.Std) != MotionFeatureDim {
		return nil, 0, fmt.Errorf("motionmatch: database normalization has %d/%d entries (want %d)", len(db.Normalization.Mean), len(db.Normalization.Std), MotionFeatureDim)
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
				return nil, 0, diag.Usagef("motionmatch: database has no clip %q (it has %v)", name, have)
			}
		}
	}

	qVec := query.FeatureVector()
	mean := db.Normalization.Mean
	std := db.Normalization.Std

	var qNorm [MotionFeatureDim]float64
	for i := range MotionFeatureDim {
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
		cVec := f.FeatureVector()
		var poseSq, velSq, trajSq float64
		for i := range MotionFeatureDim {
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
			Cost:         animcore.R6(totalCost),
			PoseCost:     animcore.R6(poseCost),
			VelCost:      animcore.R6(velCost),
			TrajCost:     animcore.R6(trajCost),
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
