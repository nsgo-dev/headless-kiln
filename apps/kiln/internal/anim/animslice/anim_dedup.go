package animslice

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	addpDefaultPosTol    = 1e-4
	addpDefaultRotTolDeg = 0.05
	addpDefaultScaleTol  = 1e-4
	addpDefaultWeightTol = 1e-4
	addpTimeEps          = 1e-12
	addpMaxRotSpanDeg    = 170.0
)

// AnimDedupOptions configures DedupAnimGLB, which removes redundant constant holds
// and linearly-interpolable collinear intermediate keyframes from glTF/GLB animations.
type AnimDedupOptions struct {
	// Clip names a single animation clip to deduplicate; empty processes all clips in the GLB.
	Clip string
	// PosTol is the maximum Euclidean translation error in meters allowed when dropping an intermediate keyframe (default 1e-4).
	PosTol    float64
	PosTolSet bool
	// RotTolDeg is the maximum quaternion angular error in degrees (via SLERP) allowed when dropping an intermediate keyframe (default 0.05).
	RotTolDeg float64
	RotTolSet bool
	// ScaleTol is the maximum scale component error allowed when dropping an intermediate keyframe (default 1e-4).
	ScaleTol    float64
	ScaleTolSet bool
	// WeightTol is the maximum morph target weight error allowed when dropping an intermediate keyframe (default 1e-4).
	WeightTol    float64
	WeightTolSet bool
	// DropStatic removes constant channels whose value matches the target node's rest pose within tolerance.
	DropStatic bool
	// Channels is a comma-separated subset of "translation", "rotation", "scale", "weights", or "all" (default).
	Channels string
}

// DefaultAnimDedupOptions returns the default options for DedupAnimGLB.
func DefaultAnimDedupOptions() AnimDedupOptions {
	return AnimDedupOptions{
		PosTol:     addpDefaultPosTol,
		RotTolDeg:  addpDefaultRotTolDeg,
		ScaleTol:   addpDefaultScaleTol,
		WeightTol:  addpDefaultWeightTol,
		DropStatic: false,
		Channels:   "all",
	}
}

// AnimDedupReport summarizes the outcome of DedupAnimGLB.
type AnimDedupReport struct {
	Input             string  `json:"input"`
	Output            string  `json:"output"`
	ClipsProcessed    int     `json:"clipsProcessed"`
	ChannelsProcessed int     `json:"channelsProcessed"`
	ChannelsDropped   int     `json:"channelsDropped"`
	KeyframesBefore   int     `json:"keyframesBefore"`
	KeyframesAfter    int     `json:"keyframesAfter"`
	KeyframesRemoved  int     `json:"keyframesRemoved"`
	ReductionPercent  float64 `json:"reductionPercent"`
	InputBytes        int     `json:"inputBytes"`
	OutputBytes       int     `json:"outputBytes"`
}

type AddpQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

type addpSegment struct {
	lo, hi int
}

type addpTolerances struct {
	pos    float64
	rotDeg float64
	scale  float64
	weight float64
}

// DedupAnimGLB removes redundant constant holds and collinear intermediate keyframes from
// one or all animation clips in inPath using iterative Ramer-Douglas-Peucker simplification
// for LINEAR tracks and consecutive-duplicate collapsing for STEP tracks, optionally dropping
// static channels that match each node's rest pose, and writes the deterministic GLB atomically
// to outPath. All meshes, materials, skins, nodes, and untouched clips are preserved.
func DedupAnimGLB(inPath, outPath string, opts AnimDedupOptions) (AnimDedupReport, error) {
	var rep AnimDedupReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animdedup: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animdedup: output path is required")
	}

	posTol, err := addpResolveTol(opts.PosTol, opts.PosTolSet, addpDefaultPosTol, "pos-tol")
	if err != nil {
		return rep, err
	}
	rotTol, err := addpResolveTol(opts.RotTolDeg, opts.RotTolSet, addpDefaultRotTolDeg, "rot-tol")
	if err != nil {
		return rep, err
	}
	scaleTol, err := addpResolveTol(opts.ScaleTol, opts.ScaleTolSet, addpDefaultScaleTol, "scale-tol")
	if err != nil {
		return rep, err
	}
	weightTol, err := addpResolveTol(opts.WeightTol, opts.WeightTolSet, addpDefaultWeightTol, "weight-tol")
	if err != nil {
		return rep, err
	}
	tols := addpTolerances{
		pos:    posTol,
		rotDeg: rotTol,
		scale:  scaleTol,
		weight: weightTol,
	}

	chanSet, err := addpParseChannels(opts.Channels)
	if err != nil {
		return rep, err
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animdedup: read %q: %w", inPath, err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animdedup: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animdedup: input GLB contains no animations")
	}

	targetIdx := -1
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		targetIdx = animcore.FindAnimationIndex(doc, clipName)
		if targetIdx < 0 {
			return rep, fmt.Errorf("animdedup: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))

	var (
		clipsProcessed    int
		channelsProcessed int
		channelsDropped   int
		keyframesBefore   int
		keyframesAfter    int
	)

	for ai, srcAnim := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		extracted := AsliceExtractClip(srcAnim)
		clipsProcessed++

		outChannels := make([]animcore.AsliceChannel, 0, len(extracted.Channels))
		for _, ch := range extracted.Channels {
			keyframesBefore += len(ch.Times)
			if !chanSet[ch.Path] {
				keyframesAfter += len(ch.Times)
				outChannels = append(outChannels, animcore.AsliceChannel{
					Node:          ch.Node,
					Path:          ch.Path,
					Interpolation: ch.Interpolation,
					Times:         slices.Clone(ch.Times),
					Values:        slices.Clone(ch.Values),
					Stride:        ch.Stride,
				})
				continue
			}

			channelsProcessed++
			outCh, dropped := addpDedupChannel(doc, ch, tols, opts.DropStatic)
			if dropped {
				channelsDropped++
				continue
			}
			keyframesAfter += len(outCh.Times)
			outChannels = append(outChannels, outCh)
		}

		c := animcore.AsliceClip{
			Name:     extracted.Name,
			Channels: outChannels,
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animdedup: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animdedup: verify output glb: %w", err)
	}
	if err := addpWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animdedup: write %q: %w", outPath, err)
	}

	removed := keyframesBefore - keyframesAfter
	var reductionPct float64
	if keyframesBefore > 0 {
		reductionPct = animcore.R6(100.0 * float64(removed) / float64(keyframesBefore))
	}

	rep = AnimDedupReport{
		Input:             inPath,
		Output:            outPath,
		ClipsProcessed:    clipsProcessed,
		ChannelsProcessed: channelsProcessed,
		ChannelsDropped:   channelsDropped,
		KeyframesBefore:   keyframesBefore,
		KeyframesAfter:    keyframesAfter,
		KeyframesRemoved:  removed,
		ReductionPercent:  reductionPct,
		InputBytes:        len(glb),
		OutputBytes:       len(outGLB),
	}
	return rep, nil
}

func addpResolveTol(val float64, explicit bool, def float64, name string) (float64, error) {
	if math.IsNaN(val) || math.IsInf(val, 0) || val < 0 {
		return 0, fmt.Errorf("animdedup: %s must be finite and >= 0, got %v", name, val)
	}
	if !explicit && val == 0 {
		return def, nil
	}
	return val, nil
}

func addpParseChannels(raw string) (map[string]bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "all") {
		return map[string]bool{
			"translation": true,
			"rotation":    true,
			"scale":       true,
			"weights":     true,
		}, nil
	}
	out := make(map[string]bool, 4)
	for _, tok := range strings.Split(trimmed, ",") {
		name := strings.ToLower(strings.TrimSpace(tok))
		switch name {
		case "all":
			out["translation"] = true
			out["rotation"] = true
			out["scale"] = true
			out["weights"] = true
		case "translation", "rotation", "scale", "weights":
			out[name] = true
		default:
			return nil, fmt.Errorf("animdedup: invalid channel %q (want all, translation, rotation, scale, or weights)", tok)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("animdedup: channels must not be empty")
	}
	return out, nil
}

func addpToleranceForPath(path string, tols addpTolerances) float64 {
	switch path {
	case "translation":
		return tols.pos
	case "rotation":
		return tols.rotDeg
	case "scale":
		return tols.scale
	case "weights":
		return tols.weight
	default:
		return tols.pos
	}
}

func addpDedupChannel(doc *gltf.Document, ch animcore.AsliceChannel, tols addpTolerances, dropStatic bool) (animcore.AsliceChannel, bool) {
	n := len(ch.Times)
	stride := ch.Stride
	if n == 0 || stride <= 0 {
		return ch, false
	}

	vals := addpCleanSlice(ch.Values)
	if ch.Path == "rotation" && stride == 4 {
		for k := range n {
			addpNormalizeQuatSlice(vals[k*4 : (k+1)*4])
		}
		addpUnwrapQuats(vals)
	}

	tol := addpToleranceForPath(ch.Path, tols)

	if addpIsConstant(ch.Path, vals, n, stride, tol) {
		if dropStatic && addpMatchesRestPose(doc, ch.Node, ch.Path, vals[:stride], stride, tol) {
			return animcore.AsliceChannel{}, true
		}
		return animcore.AsliceChannel{
			Node:          ch.Node,
			Path:          ch.Path,
			Interpolation: ch.Interpolation,
			Times:         []float32{addpCleanZero(ch.Times[0])},
			Values:        slices.Clone(vals[:stride]),
			Stride:        stride,
		}, false
	}

	var kept []int
	if ch.Interpolation == "STEP" {
		kept = addpCollapseStep(ch.Path, vals, n, stride, tol)
	} else {
		kept = addpSimplifyLinearRDP(ch.Path, ch.Times, vals, n, stride, tol)
	}

	outTimes := make([]float32, 0, len(kept))
	outVals := make([]float32, 0, len(kept)*stride)
	for _, k := range kept {
		outTimes = append(outTimes, addpCleanZero(ch.Times[k]))
		outVals = append(outVals, vals[k*stride:(k+1)*stride]...)
	}
	if ch.Path == "rotation" && stride == 4 {
		addpUnwrapQuats(outVals)
	}

	return animcore.AsliceChannel{
		Node:          ch.Node,
		Path:          ch.Path,
		Interpolation: ch.Interpolation,
		Times:         outTimes,
		Values:        outVals,
		Stride:        stride,
	}, false
}

func addpIsConstant(path string, vals []float32, n, stride int, tol float64) bool {
	if n <= 1 {
		return true
	}
	ref := vals[:stride]
	for k := 1; k < n; k++ {
		if addpValueError(path, ref, vals[k*stride:(k+1)*stride]) > tol {
			return false
		}
	}
	return true
}

func addpMatchesRestPose(doc *gltf.Document, nodeIdx int, path string, val []float32, stride int, tol float64) bool {
	rest, ok := addpNodeRestValue(doc, nodeIdx, path, stride)
	if !ok {
		return false
	}
	return addpValueError(path, val, rest) <= tol
}

func addpNodeRestValue(doc *gltf.Document, nodeIdx int, path string, stride int) ([]float32, bool) {
	if doc == nil || nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
		return nil, false
	}
	n := doc.Nodes[nodeIdx]
	if path != "weights" && n.MatrixNotTRS {
		return nil, false
	}
	switch path {
	case "translation":
		if stride != 3 {
			return nil, false
		}
		return []float32{n.Translation.X, n.Translation.Y, n.Translation.Z}, true
	case "rotation":
		if stride != 4 {
			return nil, false
		}
		q := []float32{n.Rotation.X, n.Rotation.Y, n.Rotation.Z, n.Rotation.W}
		addpNormalizeQuatSlice(q)
		return q, true
	case "scale":
		if stride != 3 {
			return nil, false
		}
		return []float32{n.Scale.X, n.Scale.Y, n.Scale.Z}, true
	case "weights":
		if len(n.Weights) == stride {
			return slices.Clone(n.Weights), true
		}
		if n.Mesh >= 0 && n.Mesh < len(doc.Meshes) && len(doc.Meshes[n.Mesh].Weights) == stride {
			return slices.Clone(doc.Meshes[n.Mesh].Weights), true
		}
		return make([]float32, stride), true
	default:
		return nil, false
	}
}

func addpCollapseStep(path string, vals []float32, n, stride int, tol float64) []int {
	kept := make([]int, 0, n)
	kept = append(kept, 0)
	lastIdx := 0
	for k := 1; k < n; k++ {
		if addpValueError(path, vals[lastIdx*stride:(lastIdx+1)*stride], vals[k*stride:(k+1)*stride]) > tol {
			kept = append(kept, k)
			lastIdx = k
		}
	}
	return kept
}

func addpSimplifyLinearRDP(path string, times, vals []float32, n, stride int, tol float64) []int {
	if n <= 2 {
		out := make([]int, n)
		for i := range n {
			out[i] = i
		}
		return out
	}

	keep := make([]bool, n)
	keep[0] = true
	keep[n-1] = true

	stack := []addpSegment{{lo: 0, hi: n - 1}}
	pred := make([]float32, stride)

	for len(stack) > 0 {
		seg := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		lo, hi := seg.lo, seg.hi
		if hi-lo <= 1 {
			continue
		}

		tLo := float64(times[lo])
		tHi := float64(times[hi])
		dt := tHi - tLo
		vLo := vals[lo*stride : (lo+1)*stride]
		vHi := vals[hi*stride : (hi+1)*stride]

		maxErr := -1.0
		splitIdx := -1
		for k := lo + 1; k < hi; k++ {
			alpha := 0.0
			if dt > addpTimeEps {
				alpha = (float64(times[k]) - tLo) / dt
				if alpha < 0 {
					alpha = 0
				} else if alpha > 1 {
					alpha = 1
				}
			}
			addpInterpolate(path, vLo, vHi, alpha, pred)
			errVal := addpValueError(path, vals[k*stride:(k+1)*stride], pred)
			if errVal > maxErr {
				maxErr = errVal
				splitIdx = k
			}
		}

		needSplit := maxErr > tol
		if !needSplit && path == "rotation" && stride == 4 {
			spanDeg := AddpQuatAngleDeg(AddpQuatFromSlice(vLo), AddpQuatFromSlice(vHi))
			if spanDeg > addpMaxRotSpanDeg {
				needSplit = true
				if splitIdx <= lo || splitIdx >= hi {
					splitIdx = (lo + hi) / 2
				}
			}
		}

		if needSplit && splitIdx > lo && splitIdx < hi {
			keep[splitIdx] = true
			stack = append(stack, addpSegment{lo: lo, hi: splitIdx}, addpSegment{lo: splitIdx, hi: hi})
		}
	}

	out := make([]int, 0, n)
	for k, ok := range keep {
		if ok {
			out = append(out, k)
		}
	}
	return out
}

func addpInterpolate(path string, a, b []float32, alpha float64, dst []float32) {
	if path == "rotation" && len(a) == 4 && len(b) == 4 {
		q := AddpQuatSlerp(AddpQuatFromSlice(a), AddpQuatFromSlice(b), alpha)
		dst[0] = float32(q.X)
		dst[1] = float32(q.Y)
		dst[2] = float32(q.Z)
		dst[3] = float32(q.W)
		return
	}
	for i := range dst {
		dst[i] = float32(float64(a[i]) + alpha*(float64(b[i])-float64(a[i])))
	}
}

func addpValueError(path string, a, b []float32) float64 {
	switch path {
	case "translation":
		if len(a) < 3 || len(b) < 3 {
			return 0
		}
		dx := float64(a[0]) - float64(b[0])
		dy := float64(a[1]) - float64(b[1])
		dz := float64(a[2]) - float64(b[2])
		return math.Sqrt(dx*dx + dy*dy + dz*dz)
	case "rotation":
		if len(a) < 4 || len(b) < 4 {
			return 0
		}
		return AddpQuatAngleDeg(AddpQuatFromSlice(a), AddpQuatFromSlice(b))
	default:
		// scale and weights: max per-component absolute error.
		maxDiff := 0.0
		for i := 0; i < len(a) && i < len(b); i++ {
			d := math.Abs(float64(a[i]) - float64(b[i]))
			if d > maxDiff {
				maxDiff = d
			}
		}
		return maxDiff
	}
}

func AddpQuatFromSlice(s []float32) AddpQuat {
	return addpQuatNorm(AddpQuat{
		X: float64(s[0]),
		Y: float64(s[1]),
		Z: float64(s[2]),
		W: float64(s[3]),
	})
}

func addpQuatNorm(q AddpQuat) AddpQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return AddpQuat{W: 1}
	}
	inv := 1.0 / n
	return AddpQuat{X: q.X * inv, Y: q.Y * inv, Z: q.Z * inv, W: q.W * inv}
}

func AddpQuatSlerp(a, b AddpQuat, t float64) AddpQuat {
	dot := a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W
	if dot < 0 {
		dot = -dot
		b = AddpQuat{X: -b.X, Y: -b.Y, Z: -b.Z, W: -b.W}
	}
	if dot > 0.999999 {
		return addpQuatNorm(AddpQuat{
			X: a.X + t*(b.X-a.X),
			Y: a.Y + t*(b.Y-a.Y),
			Z: a.Z + t*(b.Z-a.Z),
			W: a.W + t*(b.W-a.W),
		})
	}
	if dot > 1 {
		dot = 1
	}
	theta := math.Acos(dot)
	sinTheta := math.Sin(theta)
	s0 := math.Sin((1.0-t)*theta) / sinTheta
	s1 := math.Sin(t*theta) / sinTheta
	return addpQuatNorm(AddpQuat{
		X: s0*a.X + s1*b.X,
		Y: s0*a.Y + s1*b.Y,
		Z: s0*a.Z + s1*b.Z,
		W: s0*a.W + s1*b.W,
	})
}

func AddpQuatAngleDeg(a, b AddpQuat) float64 {
	dot := math.Abs(a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W)
	if dot > 1 {
		dot = 1
	}
	return 2.0 * math.Acos(dot) * 180.0 / math.Pi
}

func addpNormalizeQuatSlice(q []float32) {
	x, y, z, w := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	if n < 1e-12 {
		q[0], q[1], q[2], q[3] = 0, 0, 0, 1
		return
	}
	inv := 1.0 / n
	q[0] = addpCleanZero(float32(x * inv))
	q[1] = addpCleanZero(float32(y * inv))
	q[2] = addpCleanZero(float32(z * inv))
	q[3] = addpCleanZero(float32(w * inv))
}

func addpUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = addpCleanZero(-vals[i])
			vals[i+1] = addpCleanZero(-vals[i+1])
			vals[i+2] = addpCleanZero(-vals[i+2])
			vals[i+3] = addpCleanZero(-vals[i+3])
		}
	}
}

func addpCleanSlice(src []float32) []float32 {
	out := slices.Clone(src)
	for i, v := range out {
		out[i] = addpCleanZero(v)
	}
	return out
}

func addpCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func addpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animdedup-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
