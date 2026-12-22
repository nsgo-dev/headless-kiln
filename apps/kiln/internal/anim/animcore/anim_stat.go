package animcore

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	asttDefaultLoopPosTol    = 1e-3
	asttDefaultLoopRotTolDeg = 1.0
	asttTimeEps              = 1e-9
)

// AnimStatOptions configures InspectAnimStatGLB.
type AnimStatOptions struct {
	// Clip selects a single animation clip to inspect by exact name or 0-based index; empty inspects all clips in the GLB.
	Clip string
	// RequireClips fails if the GLB has no animation clips to inspect.
	RequireClips bool
	// MaxTotalKeyframes fails if the keyframe count summed over the inspected clips exceeds this limit (0 disables).
	MaxTotalKeyframes int
	// MaxClips fails if the inspected clip count exceeds this limit (0 disables).
	MaxClips int
	// MaxDuration fails if any inspected clip duration in seconds exceeds this limit (0 disables).
	MaxDuration float64
	// MaxKeyframes fails if any inspected clip total keyframe count exceeds this limit (0 disables).
	MaxKeyframes int
	// RequireLoop fails if any inspected clip is not loop-closed within LoopPosTol and LoopRotTolDeg.
	RequireLoop bool
	// LoopPosTol is the max Euclidean translation distance in meters for loop closure
	// (default 1e-3 when LoopPosTolSet is false and LoopPosTol == 0).
	LoopPosTol    float64
	LoopPosTolSet bool
	// LoopRotTolDeg is the max geodesic rotation angle in degrees for loop closure
	// (default 1.0 when LoopRotTolSet is false and LoopRotTolDeg == 0).
	LoopRotTolDeg float64
	LoopRotTolSet bool
}

// DefaultAnimStatOptions returns the default options for InspectAnimStatGLB.
func DefaultAnimStatOptions() AnimStatOptions {
	return AnimStatOptions{
		LoopPosTol:    asttDefaultLoopPosTol,
		LoopRotTolDeg: asttDefaultLoopRotTolDeg,
	}
}

// AnimStatClip summarizes timing, channel breakdown, motion range, and loop-closure metrics for one animation clip.
type AnimStatClip struct {
	Name                   string   `json:"name"`
	Index                  int      `json:"index"`
	StartSec               float64  `json:"startSec"`
	EndSec                 float64  `json:"endSec"`
	DurationSec            float64  `json:"durationSec"`
	Channels               int      `json:"channels"`
	TranslationChannels    int      `json:"translationChannels"`
	RotationChannels       int      `json:"rotationChannels"`
	ScaleChannels          int      `json:"scaleChannels"`
	WeightChannels         int      `json:"weightChannels"`
	TotalKeyframes         int      `json:"totalKeyframes"`
	AvgKeyframesPerChannel float64  `json:"avgKeyframesPerChannel"`
	EstimatedFPS           float64  `json:"estimatedFPS"`
	ActiveNodes            int      `json:"activeNodes"`
	Interpolations         []string `json:"interpolations"`
	MaxPosDelta            float64  `json:"maxPosDelta"`
	MaxRotDeltaDeg         float64  `json:"maxRotDeltaDeg"`
	LoopPosError           float64  `json:"loopPosError"`
	LoopRotErrorDeg        float64  `json:"loopRotErrorDeg"`
	LoopClosed             bool     `json:"loopClosed"`
	MaxChannelKeyframes    int      `json:"maxChannelKeyframes"`
	EstimatedBytes         int64    `json:"estimatedBytes"`
	TargetNodes            []string `json:"targetNodes"`
}

// AnimStatReport summarizes the animation inspection and optional budget-gate audit of a GLB file.
type AnimStatReport struct {
	Input            string  `json:"input"`
	ClipCount        int     `json:"clipCount"`
	TotalChannels    int     `json:"totalChannels"`
	TotalKeyframes   int     `json:"totalKeyframes"`
	TotalDurationSec float64 `json:"totalDurationSec"`
	NodeCount        int     `json:"nodeCount"`
	SkinCount        int     `json:"skinCount"`
	GLBBytes         int     `json:"glbBytes"`
	JointCount       int     `json:"jointCount"`
	// EstimatedAnimBytes sums the inspected clips' EstimatedBytes: four bytes per key time and per value component.
	EstimatedAnimBytes int64          `json:"estimatedAnimBytes"`
	Clips              []AnimStatClip `json:"clips"`
	Violations         []string       `json:"violations,omitempty"`
}

type asttQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

type asttTolerances struct {
	loopPos    float64
	loopRotDeg float64
}

// InspectAnimStatGLB performs a read-only inspection of one or all animation clips in inPath,
// computing timing, channel breakdown, estimated FPS, motion range, and loop-closure error.
// When any configured budget gate is violated, Violations is populated on the returned report
// alongside a non-nil error.
func InspectAnimStatGLB(inPath string, opts AnimStatOptions) (AnimStatReport, error) {
	var rep AnimStatReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animstat: input path is required")
	}
	if opts.MaxClips < 0 {
		return rep, fmt.Errorf("animstat: max-clips must be >= 0, got %d", opts.MaxClips)
	}
	if math.IsNaN(opts.MaxDuration) || math.IsInf(opts.MaxDuration, 0) || opts.MaxDuration < 0 {
		return rep, fmt.Errorf("animstat: max-duration must be finite and >= 0, got %v", opts.MaxDuration)
	}
	if opts.MaxKeyframes < 0 {
		return rep, fmt.Errorf("animstat: max-keyframes must be >= 0, got %d", opts.MaxKeyframes)
	}
	if opts.MaxTotalKeyframes < 0 {
		return rep, fmt.Errorf("animstat: max-total-keyframes must be >= 0, got %d", opts.MaxTotalKeyframes)
	}

	tols, err := asttResolveTolerances(opts)
	if err != nil {
		return rep, err
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animstat: read %q: %w", inPath, err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animstat: load glb: %w", err)
	}

	indices := make([]int, 0, len(doc.Animations))
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		idx := FindClipIndex(doc, clipName)
		if idx < 0 {
			return rep, fmt.Errorf("animstat: clip %q not found (available: %v)", clipName, AvailableClipNames(doc))
		}
		indices = append(indices, idx)
	} else {
		for i := range doc.Animations {
			indices = append(indices, i)
		}
	}

	clips := make([]AnimStatClip, 0, len(indices))
	var (
		totalChannels int
		totalKeys     int
		totalDur      float64
		totalBytes    int64
	)
	for _, idx := range indices {
		c := asttInspectClip(doc, doc.Animations[idx], idx, tols)
		clips = append(clips, c)
		totalChannels += c.Channels
		totalKeys += c.TotalKeyframes
		totalDur += c.DurationSec
		totalBytes += c.EstimatedBytes
	}
	joints := make(map[int]struct{})
	for _, skin := range doc.Skins {
		for _, j := range skin.Joints {
			if j >= 0 && j < len(doc.Nodes) {
				joints[j] = struct{}{}
			}
		}
	}

	rep = AnimStatReport{
		Input:              inPath,
		ClipCount:          len(clips),
		TotalChannels:      totalChannels,
		TotalKeyframes:     totalKeys,
		TotalDurationSec:   R6(totalDur),
		NodeCount:          len(doc.Nodes),
		SkinCount:          len(doc.Skins),
		GLBBytes:           len(glb),
		JointCount:         len(joints),
		EstimatedAnimBytes: totalBytes,
		Clips:              clips,
	}

	var violations []string
	if opts.RequireClips && rep.ClipCount == 0 {
		violations = append(violations, "no animation clips found (-require-clips)")
	}
	if opts.MaxTotalKeyframes > 0 && rep.TotalKeyframes > opts.MaxTotalKeyframes {
		violations = append(violations, fmt.Sprintf("total keyframes %d exceeds -max-total-keyframes %d", rep.TotalKeyframes, opts.MaxTotalKeyframes))
	}
	if opts.MaxClips > 0 && rep.ClipCount > opts.MaxClips {
		violations = append(violations, fmt.Sprintf("clip count %d exceeds -max-clips %d", rep.ClipCount, opts.MaxClips))
	}
	for _, c := range rep.Clips {
		if opts.MaxDuration > 0 && c.DurationSec > opts.MaxDuration {
			violations = append(violations, fmt.Sprintf("clip %q duration %.6gs exceeds -max-duration %.6gs", c.Name, c.DurationSec, opts.MaxDuration))
		}
		if opts.MaxKeyframes > 0 && c.TotalKeyframes > opts.MaxKeyframes {
			violations = append(violations, fmt.Sprintf("clip %q keyframes %d exceeds -max-keyframes %d", c.Name, c.TotalKeyframes, opts.MaxKeyframes))
		}
		if opts.RequireLoop && !c.LoopClosed {
			violations = append(violations, fmt.Sprintf("clip %q is not loop-closed (posErr=%.6gm, rotErr=%.4gdeg; tol pos=%.6gm, rot=%.4gdeg)",
				c.Name, c.LoopPosError, c.LoopRotErrorDeg, tols.loopPos, tols.loopRotDeg))
		}
	}
	if len(violations) > 0 {
		rep.Violations = violations
		return rep, fmt.Errorf("animstat: budget gate failed: %s", strings.Join(violations, "; "))
	}
	return rep, nil
}

func asttResolveTolerances(opts AnimStatOptions) (asttTolerances, error) {
	pos := opts.LoopPosTol
	if !opts.LoopPosTolSet && pos == 0 {
		pos = asttDefaultLoopPosTol
	}
	if math.IsNaN(pos) || math.IsInf(pos, 0) || pos < 0 {
		return asttTolerances{}, fmt.Errorf("animstat: loop-pos-tol must be finite and >= 0, got %v", opts.LoopPosTol)
	}

	rot := opts.LoopRotTolDeg
	if !opts.LoopRotTolSet && rot == 0 {
		rot = asttDefaultLoopRotTolDeg
	}
	if math.IsNaN(rot) || math.IsInf(rot, 0) || rot < 0 {
		return asttTolerances{}, fmt.Errorf("animstat: loop-rot-tol must be finite and >= 0, got %v", opts.LoopRotTolDeg)
	}

	return asttTolerances{
		loopPos:    pos,
		loopRotDeg: rot,
	}, nil
}

func asttInspectClip(doc *gltf.Document, a gltf.Animation, idx int, tols asttTolerances) AnimStatClip {
	var (
		hasTime  bool
		startSec float64
		endSec   float64
		transCh  int
		rotCh    int
		scaleCh  int
		weightCh int
		totalKey int
		maxChKey int
		estBytes int64
		dts      []float64
	)

	nodeSet := make(map[int]struct{}, len(a.Channels))
	interpSet := make(map[string]struct{}, 3)

	for _, ch := range a.Channels {
		switch ch.Path {
		case gltf.PathTranslation:
			transCh++
		case gltf.PathRotation:
			rotCh++
		case gltf.PathScale:
			scaleCh++
		case gltf.PathWeights:
			weightCh++
		}
		if ch.TargetNode >= 0 {
			nodeSet[ch.TargetNode] = struct{}{}
		}
		interpSet[asttNormInterp(ch.Interpolation)] = struct{}{}

		n := len(ch.Times)
		totalKey += n
		maxChKey = max(maxChKey, n)
		estBytes += int64(len(ch.Times)*4 + len(ch.Values)*4)
		for i, t := range ch.Times {
			ft := float64(t)
			if !hasTime {
				startSec = ft
				endSec = ft
				hasTime = true
			} else {
				if ft < startSec {
					startSec = ft
				}
				if ft > endSec {
					endSec = ft
				}
			}
			if i > 0 {
				dt := ft - float64(ch.Times[i-1])
				if dt > asttTimeEps {
					dts = append(dts, dt)
				}
			}
		}
	}

	durSec := 0.0
	if hasTime && endSec > startSec {
		durSec = endSec - startSec
	}

	interps := make([]string, 0, len(interpSet))
	for k := range interpSet {
		interps = append(interps, k)
	}
	slices.Sort(interps)

	targetNodes := make([]string, 0, len(nodeSet))
	for n := range nodeSet {
		name := fmt.Sprintf("node_%d", n)
		if n < len(doc.Nodes) && strings.TrimSpace(doc.Nodes[n].Name) != "" {
			name = strings.TrimSpace(doc.Nodes[n].Name)
		}
		targetNodes = append(targetNodes, name)
	}
	slices.Sort(targetNodes)

	avgKeys := 0.0
	if len(a.Channels) > 0 {
		avgKeys = R6(float64(totalKey) / float64(len(a.Channels)))
	}

	estFPS := asttEstimateFPS(dts)

	tStart := float32(startSec)
	tEnd := float32(endSec)
	var (
		maxPosDelta   float64
		maxRotDelta   float64
		loopPosErr    float64
		loopRotErrDeg float64
	)

	for _, ch := range a.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		switch ch.Path {
		case gltf.PathTranslation:
			if ch.Stride < 3 {
				continue
			}
			vStart := SampleOrigChannelFlat(ch, tStart)
			vEnd := SampleOrigChannelFlat(ch, tEnd)
			if d := asttVec3Dist(vStart, vEnd); d > loopPosErr {
				loopPosErr = d
			}
			if d := asttVec3Dist(vStart, vEnd); d > maxPosDelta {
				maxPosDelta = d
			}
			for k := range ch.Times {
				vk := asttKeyframeValue(ch, k)
				if d := asttVec3Dist(vStart, vk); d > maxPosDelta {
					maxPosDelta = d
				}
			}

		case gltf.PathRotation:
			if ch.Stride < 4 {
				continue
			}
			qStart := asttReadQuat(SampleOrigChannelFlat(ch, tStart))
			qEnd := asttReadQuat(SampleOrigChannelFlat(ch, tEnd))
			if ang := asttQuatAngleDeg(qStart, qEnd); ang > loopRotErrDeg {
				loopRotErrDeg = ang
			}
			if ang := asttQuatAngleDeg(qStart, qEnd); ang > maxRotDelta {
				maxRotDelta = ang
			}
			for k := range ch.Times {
				qk := asttReadQuat(asttKeyframeValue(ch, k))
				if ang := asttQuatAngleDeg(qStart, qk); ang > maxRotDelta {
					maxRotDelta = ang
				}
			}
		}
	}

	loopClosed := loopPosErr <= tols.loopPos && loopRotErrDeg <= tols.loopRotDeg

	return AnimStatClip{
		Name:                   asttClipDisplayName(a.Name, idx),
		Index:                  idx,
		StartSec:               R6(startSec),
		EndSec:                 R6(endSec),
		DurationSec:            R6(durSec),
		Channels:               len(a.Channels),
		TranslationChannels:    transCh,
		RotationChannels:       rotCh,
		ScaleChannels:          scaleCh,
		WeightChannels:         weightCh,
		TotalKeyframes:         totalKey,
		AvgKeyframesPerChannel: avgKeys,
		EstimatedFPS:           estFPS,
		ActiveNodes:            len(nodeSet),
		Interpolations:         interps,
		MaxPosDelta:            R6(maxPosDelta),
		MaxRotDeltaDeg:         R6(maxRotDelta),
		LoopPosError:           R6(loopPosErr),
		LoopRotErrorDeg:        R6(loopRotErrDeg),
		LoopClosed:             loopClosed,
		MaxChannelKeyframes:    maxChKey,
		EstimatedBytes:         estBytes,
		TargetNodes:            targetNodes,
	}
}

func asttKeyframeValue(ch gltf.AnimationChannel, k int) []float32 {
	stride := ch.Stride
	if ch.Interpolation == gltf.InterpolationCubicSpline {
		off := (3*k + 1) * stride
		if off+stride <= len(ch.Values) {
			return ch.Values[off : off+stride]
		}
		return SampleOrigChannelFlat(ch, ch.Times[k])
	}
	off := k * stride
	if off+stride <= len(ch.Values) {
		return ch.Values[off : off+stride]
	}
	return SampleOrigChannelFlat(ch, ch.Times[k])
}

func asttEstimateFPS(dts []float64) float64 {
	if len(dts) == 0 {
		return 0
	}
	slices.Sort(dts)
	m := len(dts)
	var med float64
	if m%2 == 1 {
		med = dts[m/2]
	} else {
		med = 0.5 * (dts[m/2-1] + dts[m/2])
	}
	if med <= asttTimeEps {
		return 0
	}
	return math.Round((1.0/med)*100.0) / 100.0
}

func asttNormInterp(interp gltf.Interpolation) string {
	switch interp {
	case "", gltf.InterpolationLinear:
		return "LINEAR"
	case gltf.InterpolationStep:
		return "STEP"
	case gltf.InterpolationCubicSpline:
		return "CUBICSPLINE"
	default:
		return string(interp)
	}
}

func asttClipDisplayName(name string, idx int) string {
	if name != "" {
		return name
	}
	return fmt.Sprintf("#%d", idx)
}

func asttVec3Dist(a, b []float32) float64 {
	if len(a) < 3 || len(b) < 3 {
		return 0
	}
	dx := float64(a[0]) - float64(b[0])
	dy := float64(a[1]) - float64(b[1])
	dz := float64(a[2]) - float64(b[2])
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func asttReadQuat(v []float32) asttQuat {
	if len(v) < 4 {
		return asttQuat{0, 0, 0, 1}
	}
	x, y, z, w := float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3])
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	if n < 1e-12 {
		return asttQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return asttQuat{x * inv, y * inv, z * inv, w * inv}
}

func asttQuatAngleDeg(a, b asttQuat) float64 {
	dot := math.Abs(a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W)
	if dot > 1 {
		dot = 1
	}
	return 2.0 * math.Acos(dot) * (180.0 / math.Pi)
}
