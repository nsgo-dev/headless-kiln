package animimport

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipsel"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	// DefaultAnimAuditMaxKeys is the default per-channel keyframe budget threshold.
	DefaultAnimAuditMaxKeys = 1000
	// DefaultAnimAuditConstantTol is the default value tolerance for detecting constant channels.
	DefaultAnimAuditConstantTol = 1e-5

	aaudUnitQuatTol = 1e-2
)

// AnimAuditOptions configures AuditAnimGLB.
type AnimAuditOptions struct {
	// Clip optionally restricts the audit to a single animation clip, by name or 0-based index; empty audits all clips.
	Clip string
	// MaxKeysPerChannel is the keyframe count budget threshold per channel (<= 0 defaults to 1000).
	MaxKeysPerChannel int
	// ConstantTol is the value tolerance for detecting constant/redundant channels (0 defaults to 1e-5).
	ConstantTol float64
	// CheckLoop warns about each clip whose start and end poses differ by more than LoopPosTol metres or LoopRotTolDeg degrees; the zero values take animcore's defaults, which animstat uses too.
	CheckLoop bool
	// LoopPosTol and LoopRotTolDeg are the tolerances of CheckLoop.
	LoopPosTol, LoopRotTolDeg float64
}

// AnimAuditIssue describes a single error, warning, or informational finding from AuditAnimGLB.
type AnimAuditIssue struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Clip     string `json:"clip,omitempty"`
	Channel  int    `json:"channel"`
	NodeName string `json:"nodeName,omitempty"`
	Message  string `json:"message"`
}

// AnimAuditClipSummary summarizes metrics for one audited animation clip.
type AnimAuditClipSummary struct {
	Name             string     `json:"name"`
	StartTime        float64    `json:"startTime"`
	EndTime          float64    `json:"endTime"`
	Duration         float64    `json:"duration"`
	EstimatedFPS     float64    `json:"estimatedFPS"`
	Channels         int        `json:"channels"`
	TotalKeyframes   int        `json:"totalKeyframes"`
	ConstantChannels int        `json:"constantChannels"`
	AnimatedNodes    int        `json:"animatedNodes"`
	LoopMaxPosErr    float64    `json:"loopMaxPosErr"`
	LoopMaxRotErrDeg float64    `json:"loopMaxRotErrDeg"`
	RootDelta        [3]float64 `json:"rootDelta"`
}

// AnimAuditReport summarizes the full animation rig and clip audit of a GLB file.
type AnimAuditReport struct {
	Input            string                 `json:"input"`
	ClipCount        int                    `json:"clipCount"`
	SkinCount        int                    `json:"skinCount"`
	JointCount       int                    `json:"jointCount"`
	TotalChannels    int                    `json:"totalChannels"`
	TotalKeyframes   int                    `json:"totalKeyframes"`
	ConstantChannels int                    `json:"constantChannels"`
	Clips            []AnimAuditClipSummary `json:"clips"`
	Issues           []AnimAuditIssue       `json:"issues"`
	Pass             bool                   `json:"pass"`
}

type aaudNode struct {
	Name   string
	Parent int
}

type aaudChannel struct {
	TargetNode    int
	Path          string
	Interpolation string
	Times         []float32
	Values        []float32
	Stride        int
}

type aaudAnim struct {
	Name     string
	Channels []aaudChannel
}

type aaudDoc struct {
	Nodes      []aaudNode
	Skins      [][]int
	Animations []aaudAnim
}

type aaudQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// AuditAnimGLB inspects animation clips and skin joints in a binary glTF (.glb) file,
// reporting timing, estimated FPS, keyframe budgets, constant/redundant tracks,
// quaternion normalization, timestamp integrity, loop seam error, root displacement,
// and skin joint coverage.
func AuditAnimGLB(inPath string, opts AnimAuditOptions) (AnimAuditReport, error) {
	var rep AnimAuditReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animaudit: input path must not be empty")
	}

	maxKeys := opts.MaxKeysPerChannel
	if maxKeys <= 0 {
		maxKeys = DefaultAnimAuditMaxKeys
	}
	constTol := opts.ConstantTol
	if constTol == 0 {
		constTol = DefaultAnimAuditConstantTol
	}
	if math.IsNaN(constTol) || math.IsInf(constTol, 0) || constTol < 0 {
		return rep, fmt.Errorf("animaudit: constant tolerance must be finite and >= 0, got %v", opts.ConstantTol)
	}

	loop := aaudLoopTol{pos: animcore.DefaultLoopPosTol, rotDeg: animcore.DefaultLoopRotTolDeg, check: opts.CheckLoop}
	if opts.LoopPosTol != 0 {
		loop.pos = opts.LoopPosTol
	}
	if opts.LoopRotTolDeg != 0 {
		loop.rotDeg = opts.LoopRotTolDeg
	}

	raw, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animaudit: read input: %w", err)
	}

	doc, err := aaudLoadGLB(raw)
	if err != nil {
		return rep, fmt.Errorf("animaudit: load glb: %w", err)
	}

	jointSet := make(map[int]bool)
	for _, skinJoints := range doc.Skins {
		for _, j := range skinJoints {
			if j >= 0 && j < len(doc.Nodes) {
				jointSet[j] = true
			}
		}
	}

	clipFilter := strings.TrimSpace(opts.Clip)
	targetIndices := make([]int, 0, len(doc.Animations))
	if clipFilter != "" {
		idx := animclipsel.Find(aaudAvailableClipNames(doc), clipFilter)
		if idx < 0 {
			return rep, fmt.Errorf("animaudit: clip %q not found (available: %v)", opts.Clip, aaudAvailableClipNames(doc))
		}
		targetIndices = append(targetIndices, idx)
	} else {
		for i := range doc.Animations {
			targetIndices = append(targetIndices, i)
		}
	}

	rep = AnimAuditReport{
		Input:      inPath,
		ClipCount:  len(targetIndices),
		SkinCount:  len(doc.Skins),
		JointCount: len(jointSet),
		Clips:      make([]AnimAuditClipSummary, 0, len(targetIndices)),
		Issues:     make([]AnimAuditIssue, 0),
		Pass:       true,
	}

	if len(targetIndices) == 0 {
		rep.Issues = append(rep.Issues, AnimAuditIssue{
			Severity: "info",
			Code:     "no_animations",
			Channel:  -1,
			Message:  "GLB contains no animation clips",
		})
		return rep, nil
	}

	for _, ai := range targetIndices {
		clip := doc.Animations[ai]
		summary, clipIssues := aaudAuditClip(doc, clip, jointSet, maxKeys, constTol, loop)
		rep.Clips = append(rep.Clips, summary)
		rep.Issues = append(rep.Issues, clipIssues...)
		rep.TotalChannels += summary.Channels
		rep.TotalKeyframes += summary.TotalKeyframes
		rep.ConstantChannels += summary.ConstantChannels
	}

	for _, iss := range rep.Issues {
		if iss.Severity == "error" {
			rep.Pass = false
			break
		}
	}

	return rep, nil
}

// aaudLoopTol is how far apart a clip's first and last poses may be when check is set.
type aaudLoopTol struct {
	check       bool
	pos, rotDeg float64
}

func aaudAuditClip(doc *aaudDoc, clip aaudAnim, jointSet map[int]bool, maxKeys int, constTol float64, loop aaudLoopTol) (AnimAuditClipSummary, []AnimAuditIssue) {
	issues := make([]AnimAuditIssue, 0)
	clipName := clip.Name
	if strings.TrimSpace(clipName) == "" {
		issues = append(issues, AnimAuditIssue{
			Severity: "warning",
			Code:     "missing_clip_name",
			Clip:     clipName,
			Channel:  -1,
			Message:  "animation clip has an empty name",
		})
	}

	var (
		hasFiniteTime bool
		minTime       float64
		maxTime       float64
		totalKeys     int
		constChans    int
		allDeltas     []float64
		animNodeSet   = make(map[int]bool)
		chanValid     = make([]bool, len(clip.Channels))
	)

	for ci, ch := range clip.Channels {
		nodeName := aaudNodeName(doc, ch.TargetNode)
		if ch.TargetNode >= 0 && ch.TargetNode < len(doc.Nodes) {
			animNodeSet[ch.TargetNode] = true
		}

		nKeys := len(ch.Times)
		totalKeys += nKeys

		hasNaNOrInf := false
		hasNegTime := false
		hasNonMonotonic := false
		var minNegTime float64
		nonMonoIdx := -1

		for k, tf32 := range ch.Times {
			tf := float64(tf32)
			if math.IsNaN(tf) || math.IsInf(tf, 0) {
				hasNaNOrInf = true
				continue
			}
			if !hasFiniteTime {
				minTime, maxTime = tf, tf
				hasFiniteTime = true
			} else {
				if tf < minTime {
					minTime = tf
				}
				if tf > maxTime {
					maxTime = tf
				}
			}
			if tf < 0 {
				if !hasNegTime || tf < minNegTime {
					minNegTime = tf
				}
				hasNegTime = true
			}
			if k > 0 {
				prev := float64(ch.Times[k-1])
				if !math.IsNaN(prev) && !math.IsInf(prev, 0) {
					if tf <= prev {
						if !hasNonMonotonic {
							nonMonoIdx = k
						}
						hasNonMonotonic = true
					} else if dt := tf - prev; dt > 1e-6 {
						allDeltas = append(allDeltas, dt)
					}
				}
			}
		}

		for _, v := range ch.Values {
			vf := float64(v)
			if math.IsNaN(vf) || math.IsInf(vf, 0) {
				hasNaNOrInf = true
				break
			}
		}

		if hasNaNOrInf {
			issues = append(issues, AnimAuditIssue{
				Severity: "error",
				Code:     "nan_or_inf_value",
				Clip:     clipName,
				Channel:  ci,
				NodeName: nodeName,
				Message:  fmt.Sprintf("channel %d (%s.%s) contains NaN or Inf values", ci, nodeName, ch.Path),
			})
		}
		if hasNegTime {
			issues = append(issues, AnimAuditIssue{
				Severity: "error",
				Code:     "negative_timestamp",
				Clip:     clipName,
				Channel:  ci,
				NodeName: nodeName,
				Message:  fmt.Sprintf("channel %d (%s.%s) has negative timestamp %.6fs", ci, nodeName, ch.Path, minNegTime),
			})
		}
		if hasNonMonotonic {
			issues = append(issues, AnimAuditIssue{
				Severity: "error",
				Code:     "non_monotonic_timestamps",
				Clip:     clipName,
				Channel:  ci,
				NodeName: nodeName,
				Message:  fmt.Sprintf("channel %d (%s.%s) has non-monotonic timestamps at keyframe %d", ci, nodeName, ch.Path, nonMonoIdx),
			})
		}

		if ch.Path == string(gltf.PathRotation) && ch.Stride == 4 && nKeys > 0 {
			badCount, maxDev := aaudCheckUnitQuats(ch)
			if badCount > 0 {
				issues = append(issues, AnimAuditIssue{
					Severity: "error",
					Code:     "non_unit_quaternion",
					Clip:     clipName,
					Channel:  ci,
					NodeName: nodeName,
					Message:  fmt.Sprintf("channel %d (%s.rotation) has %d non-unit quaternion(s) (max |len-1|=%.4f)", ci, nodeName, badCount, maxDev),
				})
			}
		}

		if !hasNaNOrInf && nKeys > 2 && ch.Stride > 0 && aaudIsConstantChannel(ch, constTol) {
			constChans++
			issues = append(issues, AnimAuditIssue{
				Severity: "warning",
				Code:     "constant_channel",
				Clip:     clipName,
				Channel:  ci,
				NodeName: nodeName,
				Message:  fmt.Sprintf("channel %d (%s.%s) has %d redundant identical keyframes", ci, nodeName, ch.Path, nKeys),
			})
		}

		if nKeys > maxKeys {
			issues = append(issues, AnimAuditIssue{
				Severity: "warning",
				Code:     "high_keyframe_count",
				Clip:     clipName,
				Channel:  ci,
				NodeName: nodeName,
				Message:  fmt.Sprintf("channel %d (%s.%s) has %d keyframes (budget <= %d)", ci, nodeName, ch.Path, nKeys, maxKeys),
			})
		}

		chanValid[ci] = !hasNaNOrInf && !hasNonMonotonic && nKeys > 0 && ch.Stride > 0
	}

	var duration float64
	if hasFiniteTime && maxTime > minTime {
		duration = maxTime - minTime
	}

	estFPS := aaudEstimateFPS(allDeltas)

	var maxPosErr, maxRotErrDeg float64
	if duration > 0 {
		for ci, ch := range clip.Channels {
			if !chanValid[ci] || len(ch.Times) < 2 {
				continue
			}
			vStart := aaudSampleChannel(ch, float32(minTime))
			vEnd := aaudSampleChannel(ch, float32(maxTime))
			if len(vStart) < ch.Stride || len(vEnd) < ch.Stride {
				continue
			}
			if ch.Path == string(gltf.PathRotation) && ch.Stride == 4 {
				deg := aaudQuatAngleDeg(aaudReadQuat(vStart), aaudReadQuat(vEnd))
				if deg > maxRotErrDeg {
					maxRotErrDeg = deg
				}
			} else {
				var sumSq float64
				for c := range ch.Stride {
					d := float64(vEnd[c]) - float64(vStart[c])
					sumSq += d * d
				}
				dist := math.Sqrt(sumSq)
				if dist > maxPosErr {
					maxPosErr = dist
				}
			}
		}
	}

	if loop.check && duration > 0 && (maxPosErr > loop.pos || maxRotErrDeg > loop.rotDeg) {
		issues = append(issues, AnimAuditIssue{
			Severity: "warning",
			Code:     "loop_seam_error",
			Clip:     clipName,
			Channel:  -1,
			Message:  fmt.Sprintf("clip %q loop seam exceeds tolerance (pos=%.4gm, rot=%.4gdeg; tol pos=%.4gm, rot=%.4gdeg)", clipName, maxPosErr, maxRotErrDeg, loop.pos, loop.rotDeg),
		})
	}

	var rootDelta [3]float64
	rootIdx := aaudDetectRootNode(doc, clip)
	if rootIdx >= 0 && hasFiniteTime {
		for ci, ch := range clip.Channels {
			if ch.TargetNode == rootIdx && ch.Path == string(gltf.PathTranslation) && ch.Stride == 3 && chanValid[ci] {
				vStart := aaudSampleChannel(ch, float32(minTime))
				vEnd := aaudSampleChannel(ch, float32(maxTime))
				if len(vStart) >= 3 && len(vEnd) >= 3 {
					rootDelta = [3]float64{
						animcore.R6(float64(vEnd[0]) - float64(vStart[0])),
						animcore.R6(float64(vEnd[1]) - float64(vStart[1])),
						animcore.R6(float64(vEnd[2]) - float64(vStart[2])),
					}
				}
				break
			}
		}
	}

	if len(jointSet) > 0 {
		animatedJoints := 0
		for j := range jointSet {
			if animNodeSet[j] {
				animatedJoints++
			}
		}
		if animatedJoints < len(jointSet) {
			issues = append(issues, AnimAuditIssue{
				Severity: "info",
				Code:     "bone_coverage",
				Clip:     clipName,
				Channel:  -1,
				Message:  fmt.Sprintf("clip %q animates %d/%d skin joints (%d unanimated)", clipName, animatedJoints, len(jointSet), len(jointSet)-animatedJoints),
			})
		}
	}

	summary := AnimAuditClipSummary{
		Name:             clipName,
		StartTime:        animcore.R6(minTime),
		EndTime:          animcore.R6(maxTime),
		Duration:         animcore.R6(duration),
		EstimatedFPS:     animcore.R6(estFPS),
		Channels:         len(clip.Channels),
		TotalKeyframes:   totalKeys,
		ConstantChannels: constChans,
		AnimatedNodes:    len(animNodeSet),
		LoopMaxPosErr:    animcore.R6(maxPosErr),
		LoopMaxRotErrDeg: animcore.R6(maxRotErrDeg),
		RootDelta:        rootDelta,
	}
	return summary, issues
}

func aaudKeyValueSlice(ch aaudChannel, k int) []float32 {
	if ch.Interpolation == string(gltf.InterpolationCubicSpline) && len(ch.Values) == 3*ch.Stride*len(ch.Times) {
		off := k*3*ch.Stride + ch.Stride
		return ch.Values[off : off+ch.Stride]
	}
	off := k * ch.Stride
	if off+ch.Stride > len(ch.Values) {
		return nil
	}
	return ch.Values[off : off+ch.Stride]
}

func aaudCheckUnitQuats(ch aaudChannel) (badCount int, maxDev float64) {
	n := len(ch.Times)
	for k := range n {
		q := aaudKeyValueSlice(ch, k)
		if len(q) < 4 {
			continue
		}
		x, y, z, w := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
		if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) ||
			math.IsNaN(z) || math.IsInf(z, 0) || math.IsNaN(w) || math.IsInf(w, 0) {
			continue
		}
		norm := math.Sqrt(x*x + y*y + z*z + w*w)
		dev := math.Abs(norm - 1.0)
		if dev > aaudUnitQuatTol {
			badCount++
			if dev > maxDev {
				maxDev = dev
			}
		}
	}
	return badCount, maxDev
}

func aaudIsConstantChannel(ch aaudChannel, tol float64) bool {
	n := len(ch.Times)
	if n <= 2 || ch.Stride <= 0 {
		return false
	}
	ref := aaudKeyValueSlice(ch, 0)
	if len(ref) < ch.Stride {
		return false
	}
	isRot := ch.Path == string(gltf.PathRotation) && ch.Stride == 4
	for k := 1; k < n; k++ {
		cur := aaudKeyValueSlice(ch, k)
		if len(cur) < ch.Stride {
			return false
		}
		sign := 1.0
		if isRot {
			dot := float64(ref[0])*float64(cur[0]) + float64(ref[1])*float64(cur[1]) +
				float64(ref[2])*float64(cur[2]) + float64(ref[3])*float64(cur[3])
			if dot < 0 {
				sign = -1.0
			}
		}
		for c := range ch.Stride {
			if math.Abs(sign*float64(cur[c])-float64(ref[c])) > tol {
				return false
			}
		}
	}
	return true
}

func aaudEstimateFPS(deltas []float64) float64 {
	if len(deltas) == 0 {
		return 0
	}
	sorted := slices.Clone(deltas)
	slices.Sort(sorted)
	mid := len(sorted) / 2
	var median float64
	if len(sorted)%2 == 1 {
		median = sorted[mid]
	} else {
		median = 0.5 * (sorted[mid-1] + sorted[mid])
	}
	if median <= 1e-9 {
		return 0
	}
	return 1.0 / median
}

func aaudSampleChannel(ch aaudChannel, t float32) []float32 {
	if ch.Interpolation == string(gltf.InterpolationCubicSpline) && len(ch.Values) == 3*ch.Stride*len(ch.Times) {
		gch := gltf.AnimationChannel{
			TargetNode:    ch.TargetNode,
			Path:          gltf.TargetPath(ch.Path),
			Interpolation: gltf.InterpolationCubicSpline,
			Times:         ch.Times,
			Values:        ch.Values,
			Stride:        ch.Stride,
		}
		return animcore.SampleOrigChannelFlat(gch, t)
	}
	return animcore.EvalFlatChannel(ch.Path, ch.Interpolation, ch.Times, ch.Values, ch.Stride, t)
}

func aaudReadQuat(vals []float32) aaudQuat {
	q := aaudQuat{
		X: float64(vals[0]),
		Y: float64(vals[1]),
		Z: float64(vals[2]),
		W: float64(vals[3]),
	}
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return aaudQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return aaudQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func aaudQuatAngleDeg(a, b aaudQuat) float64 {
	dot := math.Abs(a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W)
	if dot > 1 {
		dot = 1
	}
	return 2.0 * math.Acos(dot) * (180.0 / math.Pi)
}

func aaudNodeName(doc *aaudDoc, idx int) string {
	if idx < 0 || idx >= len(doc.Nodes) {
		return fmt.Sprintf("node#%d", idx)
	}
	if strings.TrimSpace(doc.Nodes[idx].Name) != "" {
		return doc.Nodes[idx].Name
	}
	return fmt.Sprintf("node#%d", idx)
}

func aaudNodeDepth(doc *aaudDoc, idx int) int {
	depth := 0
	seen := 0
	cur := idx
	for cur >= 0 && cur < len(doc.Nodes) && seen <= len(doc.Nodes) {
		p := doc.Nodes[cur].Parent
		if p < 0 || p >= len(doc.Nodes) || p == cur {
			break
		}
		depth++
		seen++
		cur = p
	}
	return depth
}

func aaudDetectRootNode(doc *aaudDoc, clip aaudAnim) int {
	transNodes := make(map[int]bool)
	for _, ch := range clip.Channels {
		if ch.Path == string(gltf.PathTranslation) && ch.TargetNode >= 0 && ch.TargetNode < len(doc.Nodes) {
			transNodes[ch.TargetNode] = true
		}
	}
	if len(transNodes) == 0 {
		return -1
	}

	pickShallowest := func(candidates []int) int {
		if len(candidates) == 0 {
			return -1
		}
		best := candidates[0]
		bestDepth := aaudNodeDepth(doc, best)
		for _, c := range candidates[1:] {
			d := aaudNodeDepth(doc, c)
			if d < bestDepth || (d == bestDepth && c < best) {
				best = c
				bestDepth = d
			}
		}
		return best
	}

	if len(doc.Skins) > 0 {
		jointSet := make(map[int]bool)
		for _, joints := range doc.Skins {
			for _, j := range joints {
				if j >= 0 && j < len(doc.Nodes) {
					jointSet[j] = true
				}
			}
		}
		var skinRootCands, anyJointCands []int
		for j := range jointSet {
			if !transNodes[j] {
				continue
			}
			anyJointCands = append(anyJointCands, j)
			parent := doc.Nodes[j].Parent
			if parent < 0 || !jointSet[parent] {
				skinRootCands = append(skinRootCands, j)
			}
		}
		if idx := pickShallowest(skinRootCands); idx >= 0 {
			return idx
		}
		if idx := pickShallowest(anyJointCands); idx >= 0 {
			return idx
		}
	}

	allCands := make([]int, 0, len(transNodes))
	for n := range transNodes {
		allCands = append(allCands, n)
	}
	return pickShallowest(allCands)
}

func aaudAvailableClipNames(doc *aaudDoc) []string {
	out := make([]string, len(doc.Animations))
	for i, a := range doc.Animations {
		out[i] = a.Name
	}
	return out
}

func aaudLoadGLB(raw []byte) (*aaudDoc, error) {
	gdoc, err := gltf.Load(raw, nil)
	if err == nil {
		return aaudFromGLTFDoc(gdoc), nil
	}
	// Fallback to raw GLB inspection so files with negative or non-monotonic timestamps
	// (which gltf.Load rejects) can still be audited and reported with error issues.
	rawDoc, rawErr := aaudParseRawGLB(raw)
	if rawErr != nil {
		return nil, err
	}
	return rawDoc, nil
}

func aaudFromGLTFDoc(gdoc *gltf.Document) *aaudDoc {
	out := &aaudDoc{
		Nodes:      make([]aaudNode, len(gdoc.Nodes)),
		Skins:      make([][]int, len(gdoc.Skins)),
		Animations: make([]aaudAnim, len(gdoc.Animations)),
	}
	for i, n := range gdoc.Nodes {
		out.Nodes[i] = aaudNode{Name: n.Name, Parent: n.Parent}
	}
	for i, s := range gdoc.Skins {
		out.Skins[i] = slices.Clone(s.Joints)
	}
	for ai, a := range gdoc.Animations {
		chans := make([]aaudChannel, len(a.Channels))
		for ci, ch := range a.Channels {
			interp := string(ch.Interpolation)
			if interp == "" {
				interp = string(gltf.InterpolationLinear)
			}
			chans[ci] = aaudChannel{
				TargetNode:    ch.TargetNode,
				Path:          string(ch.Path),
				Interpolation: interp,
				Times:         ch.Times,
				Values:        ch.Values,
				Stride:        ch.Stride,
			}
		}
		out.Animations[ai] = aaudAnim{Name: a.Name, Channels: chans}
	}
	return out
}

type aaudRawGLTF struct {
	Nodes []struct {
		Name     string `json:"name"`
		Children []int  `json:"children"`
	} `json:"nodes"`
	Skins []struct {
		Joints []int `json:"joints"`
	} `json:"skins"`
	BufferViews []struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
		ByteStride int `json:"byteStride"`
	} `json:"bufferViews"`
	Accessors []struct {
		BufferView    *int   `json:"bufferView"`
		ByteOffset    int    `json:"byteOffset"`
		ComponentType int    `json:"componentType"`
		Normalized    bool   `json:"normalized"`
		Count         int    `json:"count"`
		Type          string `json:"type"`
	} `json:"accessors"`
	Animations []struct {
		Name     string `json:"name"`
		Samplers []struct {
			Input         *int   `json:"input"`
			Output        *int   `json:"output"`
			Interpolation string `json:"interpolation"`
		} `json:"samplers"`
		Channels []struct {
			Sampler *int `json:"sampler"`
			Target  struct {
				Node *int   `json:"node"`
				Path string `json:"path"`
			} `json:"target"`
		} `json:"channels"`
	} `json:"animations"`
}

func aaudParseRawGLB(raw []byte) (*aaudDoc, error) {
	if len(raw) < 20 {
		return nil, errors.New("truncated glb header")
	}
	magic := binary.LittleEndian.Uint32(raw[0:4])
	version := binary.LittleEndian.Uint32(raw[4:8])
	totalLen := binary.LittleEndian.Uint32(raw[8:12])
	if magic != 0x46546C67 || version != 2 || int(totalLen) > len(raw) || totalLen < 20 {
		return nil, errors.New("invalid glb header")
	}

	var jsonChunk, binChunk []byte
	pos := 12
	for pos+8 <= int(totalLen) {
		chunkLen := int(binary.LittleEndian.Uint32(raw[pos : pos+4]))
		chunkType := binary.LittleEndian.Uint32(raw[pos+4 : pos+8])
		pos += 8
		if chunkLen < 0 || pos+chunkLen > int(totalLen) {
			return nil, errors.New("truncated glb chunk")
		}
		data := raw[pos : pos+chunkLen]
		pos += chunkLen
		switch chunkType {
		case 0x4E4F534A:
			if jsonChunk == nil {
				jsonChunk = data
			}
		case 0x004E4942:
			if binChunk == nil {
				binChunk = data
			}
		}
	}
	if len(jsonChunk) == 0 {
		return nil, errors.New("missing glb json chunk")
	}

	var parsed aaudRawGLTF
	if err := json.Unmarshal(jsonChunk, &parsed); err != nil {
		return nil, err
	}

	nodes := make([]aaudNode, len(parsed.Nodes))
	for i, n := range parsed.Nodes {
		nodes[i] = aaudNode{Name: n.Name, Parent: -1}
	}
	for i, n := range parsed.Nodes {
		for _, c := range n.Children {
			if c >= 0 && c < len(nodes) {
				nodes[c].Parent = i
			}
		}
	}

	skins := make([][]int, len(parsed.Skins))
	for i, s := range parsed.Skins {
		skins[i] = slices.Clone(s.Joints)
	}

	readFloats := func(accIdx int) ([]float32, error) {
		if accIdx < 0 || accIdx >= len(parsed.Accessors) {
			return nil, fmt.Errorf("accessor %d out of range", accIdx)
		}
		acc := parsed.Accessors[accIdx]
		if acc.BufferView == nil || *acc.BufferView < 0 || *acc.BufferView >= len(parsed.BufferViews) {
			return nil, fmt.Errorf("accessor %d missing bufferView", accIdx)
		}
		bv := parsed.BufferViews[*acc.BufferView]
		comps := aaudTypeComps(acc.Type)
		if comps == 0 || acc.Count < 0 {
			return nil, fmt.Errorf("accessor %d unsupported type %q", accIdx, acc.Type)
		}
		compSize := aaudCompByteSize(acc.ComponentType)
		if compSize == 0 {
			return nil, fmt.Errorf("accessor %d unsupported componentType %d", accIdx, acc.ComponentType)
		}
		elemStride := bv.ByteStride
		if elemStride == 0 {
			elemStride = comps * compSize
		}
		base := bv.ByteOffset + acc.ByteOffset
		out := make([]float32, 0, acc.Count*comps)
		for i := range acc.Count {
			elemOff := base + i*elemStride
			if elemOff < 0 || elemOff+comps*compSize > len(binChunk) {
				return nil, fmt.Errorf("accessor %d out of binary buffer bounds", accIdx)
			}
			for c := range comps {
				off := elemOff + c*compSize
				out = append(out, aaudDecodeComp(binChunk[off:off+compSize], acc.ComponentType, acc.Normalized))
			}
		}
		return out, nil
	}

	anims := make([]aaudAnim, len(parsed.Animations))
	for ai, ra := range parsed.Animations {
		chans := make([]aaudChannel, 0, len(ra.Channels))
		for _, rc := range ra.Channels {
			if rc.Sampler == nil || *rc.Sampler < 0 || *rc.Sampler >= len(ra.Samplers) {
				continue
			}
			rs := ra.Samplers[*rc.Sampler]
			if rs.Input == nil || rs.Output == nil {
				continue
			}
			times, err := readFloats(*rs.Input)
			if err != nil {
				return nil, err
			}
			vals, err := readFloats(*rs.Output)
			if err != nil {
				return nil, err
			}
			interp := rs.Interpolation
			if interp == "" {
				interp = string(gltf.InterpolationLinear)
			}
			targetNode := -1
			if rc.Target.Node != nil {
				targetNode = *rc.Target.Node
			}
			keyMult := 1
			if interp == string(gltf.InterpolationCubicSpline) {
				keyMult = 3
			}
			var stride int
			switch rc.Target.Path {
			case string(gltf.PathTranslation), string(gltf.PathScale):
				stride = 3
			case string(gltf.PathRotation):
				stride = 4
			case string(gltf.PathWeights):
				if denom := len(times) * keyMult; denom > 0 && len(vals)%denom == 0 {
					stride = len(vals) / denom
				}
			}
			chans = append(chans, aaudChannel{
				TargetNode:    targetNode,
				Path:          rc.Target.Path,
				Interpolation: interp,
				Times:         times,
				Values:        vals,
				Stride:        stride,
			})
		}
		anims[ai] = aaudAnim{Name: ra.Name, Channels: chans}
	}

	return &aaudDoc{Nodes: nodes, Skins: skins, Animations: anims}, nil
}

func aaudTypeComps(typ string) int {
	switch typ {
	case "SCALAR":
		return 1
	case "VEC2":
		return 2
	case "VEC3":
		return 3
	case "VEC4":
		return 4
	default:
		return 0
	}
}

func aaudCompByteSize(ct int) int {
	switch ct {
	case 5120, 5121:
		return 1
	case 5122, 5123:
		return 2
	case 5126:
		return 4
	default:
		return 0
	}
}

func aaudDecodeComp(b []byte, ct int, normalized bool) float32 {
	switch ct {
	case 5126:
		return math.Float32frombits(binary.LittleEndian.Uint32(b))
	case 5120:
		v := float32(int8(b[0]))
		if normalized {
			return max(v/127.0, -1.0)
		}
		return v
	case 5121:
		v := float32(b[0])
		if normalized {
			return v / 255.0
		}
		return v
	case 5122:
		v := float32(int16(binary.LittleEndian.Uint16(b)))
		if normalized {
			return max(v/32767.0, -1.0)
		}
		return v
	case 5123:
		v := float32(binary.LittleEndian.Uint16(b))
		if normalized {
			return v / 65535.0
		}
		return v
	default:
		return 0
	}
}
