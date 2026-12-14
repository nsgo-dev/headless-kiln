package anim

import (
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
)

const (
	ainfLoopTol = 1e-3
	ainfTimeEps = 1e-9
)

// AnimInfoOptions configures InspectAnimGLB.
type AnimInfoOptions struct {
	// Clip optionally filters inspection to a single clip by exact name or 0-based index.
	Clip string
	// RequireClips fails the budget gate if no animation clips are present (ClipCount == 0).
	RequireClips bool
	// MaxKeyframes fails the budget gate if TotalKeyframes exceeds this limit (0 disables).
	MaxKeyframes int
	// MaxDuration fails the budget gate if any inspected clip Duration exceeds this limit in seconds (0 disables).
	MaxDuration float64
	// RequireLoop fails the budget gate if any inspected clip has !IsLoopable.
	RequireLoop bool
}

// DefaultAnimInfoOptions returns the default options for InspectAnimGLB.
func DefaultAnimInfoOptions() AnimInfoOptions {
	return AnimInfoOptions{}
}

// AnimInfoClip summarizes timing, channel breakdown, keyframes, targeted nodes,
// interpolation modes, estimated animation buffer size, and loop continuity for one clip.
type AnimInfoClip struct {
	Index               int      `json:"index"`
	Name                string   `json:"name"`
	StartTime           float64  `json:"startTime"`
	EndTime             float64  `json:"endTime"`
	Duration            float64  `json:"duration"`
	Channels            int      `json:"channels"`
	TranslationChannels int      `json:"translationChannels"`
	RotationChannels    int      `json:"rotationChannels"`
	ScaleChannels       int      `json:"scaleChannels"`
	WeightChannels      int      `json:"weightChannels"`
	TotalKeyframes      int      `json:"totalKeyframes"`
	MaxChannelKeyframes int      `json:"maxChannelKeyframes"`
	EstimatedFPS        float64  `json:"estimatedFps"`
	EstimatedBytes      int64    `json:"estimatedBytes"`
	TargetNodes         []string `json:"targetNodes"`
	Interpolations      []string `json:"interpolations"`
	IsLoopable          bool     `json:"isLoopable"`
}

// AnimInfoReport summarizes the animation inspection and optional QA budget gates for a GLB file.
type AnimInfoReport struct {
	InputPath          string         `json:"inputPath"`
	FileBytes          int64          `json:"fileBytes"`
	ClipCount          int            `json:"clipCount"`
	SkinCount          int            `json:"skinCount"`
	JointCount         int            `json:"jointCount"`
	TotalChannels      int            `json:"totalChannels"`
	TotalKeyframes     int            `json:"totalKeyframes"`
	EstimatedAnimBytes int64          `json:"estimatedAnimBytes"`
	Clips              []AnimInfoClip `json:"clips"`
	Violations         []string       `json:"violations,omitempty"`
	Pass               bool           `json:"pass"`
}

// InspectAnimGLB performs a read-only inspection of animation clips in a binary glTF (.glb) file.
// Budget gate failures are recorded in Violations with Pass == false and a nil error so callers
// can print the full report before exiting non-zero.
func InspectAnimGLB(inPath string, opts AnimInfoOptions) (AnimInfoReport, error) {
	var rep AnimInfoReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animinfo: input path is required")
	}
	if opts.MaxKeyframes < 0 {
		return rep, fmt.Errorf("animinfo: max-keyframes must be >= 0, got %d", opts.MaxKeyframes)
	}
	if math.IsNaN(opts.MaxDuration) || math.IsInf(opts.MaxDuration, 0) || opts.MaxDuration < 0 {
		return rep, fmt.Errorf("animinfo: max-duration must be finite and >= 0, got %v", opts.MaxDuration)
	}

	raw, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animinfo: read %q: %w", inPath, err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		return rep, fmt.Errorf("animinfo: load glb: %w", err)
	}

	indices, err := ainfResolveClipIndices(doc, opts.Clip)
	if err != nil {
		return rep, err
	}

	jointSet := make(map[int]struct{})
	for _, skin := range doc.Skins {
		for _, j := range skin.Joints {
			if j >= 0 && j < len(doc.Nodes) {
				jointSet[j] = struct{}{}
			}
		}
	}

	clips := make([]AnimInfoClip, 0, len(indices))
	var (
		totalChannels  int
		totalKeyframes int
		totalAnimBytes int64
	)
	for _, idx := range indices {
		c := ainfInspectClip(doc, doc.Animations[idx], idx)
		clips = append(clips, c)
		totalChannels += c.Channels
		totalKeyframes += c.TotalKeyframes
		totalAnimBytes += c.EstimatedBytes
	}

	rep = AnimInfoReport{
		InputPath:          inPath,
		FileBytes:          int64(len(raw)),
		ClipCount:          len(clips),
		SkinCount:          len(doc.Skins),
		JointCount:         len(jointSet),
		TotalChannels:      totalChannels,
		TotalKeyframes:     totalKeyframes,
		EstimatedAnimBytes: totalAnimBytes,
		Clips:              clips,
		Pass:               true,
	}

	var violations []string
	if opts.RequireClips && rep.ClipCount == 0 {
		violations = append(violations, "no animation clips found (-require-clips)")
	}
	if opts.MaxKeyframes > 0 && rep.TotalKeyframes > opts.MaxKeyframes {
		violations = append(violations, fmt.Sprintf("total keyframes %d exceeds -max-keyframes %d", rep.TotalKeyframes, opts.MaxKeyframes))
	}
	for _, c := range rep.Clips {
		if opts.MaxDuration > 0 && c.Duration > opts.MaxDuration {
			violations = append(violations, fmt.Sprintf("clip %q duration %.6gs exceeds -max-duration %.6gs", c.Name, c.Duration, opts.MaxDuration))
		}
		if opts.RequireLoop && !c.IsLoopable {
			violations = append(violations, fmt.Sprintf("clip %q is not loopable (-require-loop)", c.Name))
		}
	}
	if len(violations) > 0 {
		rep.Violations = violations
		rep.Pass = false
	}
	return rep, nil
}

func ainfResolveClipIndices(doc *gltf.Document, clipFilter string) ([]int, error) {
	trimmed := strings.TrimSpace(clipFilter)
	if trimmed == "" {
		indices := make([]int, len(doc.Animations))
		for i := range doc.Animations {
			indices[i] = i
		}
		return indices, nil
	}

	if idx := findAnimationIndex(doc, trimmed); idx >= 0 {
		return []int{idx}, nil
	}

	idxStr := strings.TrimPrefix(trimmed, "#")
	if idx, err := strconv.Atoi(idxStr); err == nil && idx >= 0 && idx < len(doc.Animations) {
		return []int{idx}, nil
	}

	return nil, fmt.Errorf("animinfo: clip %q not found (available: %v)", clipFilter, ainfAvailableClips(doc))
}

func ainfAvailableClips(doc *gltf.Document) []string {
	out := make([]string, len(doc.Animations))
	for i, a := range doc.Animations {
		out[i] = ainfClipName(a.Name, i)
	}
	return out
}

func ainfClipName(name string, idx int) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return fmt.Sprintf("clip_%d", idx)
}

func ainfInspectClip(doc *gltf.Document, a gltf.Animation, idx int) AnimInfoClip {
	var (
		hasTime      bool
		startTime    float64
		endTime      float64
		transCh      int
		rotCh        int
		scaleCh      int
		weightCh     int
		totalKeys    int
		maxChKeys    int
		estBytes     int64
		dts          []float64
	)

	nodeSet := make(map[string]struct{}, len(a.Channels))
	interpSet := make(map[string]struct{}, 3)
	loopable := len(a.Channels) > 0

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
			nodeSet[ainfNodeName(doc, ch.TargetNode)] = struct{}{}
		}
		interpSet[ainfNormInterp(ch.Interpolation)] = struct{}{}

		n := len(ch.Times)
		totalKeys += n
		if n > maxChKeys {
			maxChKeys = n
		}
		estBytes += int64(len(ch.Times)*4 + len(ch.Values)*4)

		for i, t := range ch.Times {
			ft := float64(t)
			if !hasTime {
				startTime = ft
				endTime = ft
				hasTime = true
			} else {
				if ft < startTime {
					startTime = ft
				}
				if ft > endTime {
					endTime = ft
				}
			}
			if i > 0 {
				dt := ft - float64(ch.Times[i-1])
				if dt > ainfTimeEps {
					dts = append(dts, dt)
				}
			}
		}

		if loopable && !ainfChannelLoopable(ch) {
			loopable = false
		}
	}

	duration := 0.0
	if hasTime && endTime > startTime {
		duration = endTime - startTime
	}

	estFPS := 0.0
	if duration > ainfTimeEps {
		estFPS = ainfEstimateFPS(dts)
	}

	targetNodes := make([]string, 0, len(nodeSet))
	for name := range nodeSet {
		targetNodes = append(targetNodes, name)
	}
	slices.Sort(targetNodes)

	interps := make([]string, 0, len(interpSet))
	for mode := range interpSet {
		interps = append(interps, mode)
	}
	slices.Sort(interps)

	return AnimInfoClip{
		Index:               idx,
		Name:                ainfClipName(a.Name, idx),
		StartTime:           r6(startTime),
		EndTime:             r6(endTime),
		Duration:            r6(duration),
		Channels:            len(a.Channels),
		TranslationChannels: transCh,
		RotationChannels:    rotCh,
		ScaleChannels:       scaleCh,
		WeightChannels:      weightCh,
		TotalKeyframes:      totalKeys,
		MaxChannelKeyframes: maxChKeys,
		EstimatedFPS:        estFPS,
		EstimatedBytes:      estBytes,
		TargetNodes:         targetNodes,
		Interpolations:      interps,
		IsLoopable:          loopable,
	}
}

func ainfNodeName(doc *gltf.Document, nodeIdx int) string {
	if nodeIdx >= 0 && nodeIdx < len(doc.Nodes) {
		if name := strings.TrimSpace(doc.Nodes[nodeIdx].Name); name != "" {
			return name
		}
	}
	return fmt.Sprintf("node_%d", nodeIdx)
}

func ainfNormInterp(interp gltf.Interpolation) string {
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

func ainfEstimateFPS(dts []float64) float64 {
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
	if med <= ainfTimeEps {
		return 0
	}
	return math.Round((1.0/med)*100.0) / 100.0
}

func ainfKeyframeValue(ch gltf.AnimationChannel, k int) []float32 {
	stride := ch.Stride
	if stride <= 0 {
		return nil
	}
	if ch.Interpolation == gltf.InterpolationCubicSpline {
		off := (3*k + 1) * stride
		if off+stride <= len(ch.Values) {
			return ch.Values[off : off+stride]
		}
		return nil
	}
	off := k * stride
	if off+stride <= len(ch.Values) {
		return ch.Values[off : off+stride]
	}
	return nil
}

func ainfChannelLoopable(ch gltf.AnimationChannel) bool {
	n := len(ch.Times)
	if n < 2 || ch.Stride <= 0 {
		return true
	}
	first := ainfKeyframeValue(ch, 0)
	last := ainfKeyframeValue(ch, n-1)
	if len(first) != ch.Stride || len(last) != ch.Stride {
		return false
	}

	if ch.Path == gltf.PathRotation && ch.Stride == 4 {
		// Quaternions q and -q represent the same orientation; check both signs.
		maxPos := 0.0
		maxNeg := 0.0
		for i := range 4 {
			dPos := math.Abs(float64(first[i]) - float64(last[i]))
			dNeg := math.Abs(float64(first[i]) + float64(last[i]))
			if dPos > maxPos {
				maxPos = dPos
			}
			if dNeg > maxNeg {
				maxNeg = dNeg
			}
		}
		return min(maxPos, maxNeg) <= ainfLoopTol
	}

	for i := range ch.Stride {
		if math.Abs(float64(first[i])-float64(last[i])) > ainfLoopTol {
			return false
		}
	}
	return true
}
