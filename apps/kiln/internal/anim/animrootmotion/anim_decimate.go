package animrootmotion

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	adecDefaultPosTol    = 1e-3
	adecDefaultRotTolDeg = 0.25
	adecDefaultScaleTol  = 1e-3
	adecDefaultWeightTol = 1e-3
	adecTimeEps          = 1e-12
	adecMaxRotSpanDeg    = 170.0
)

// AnimDecimateOptions configures DecimateAnimGLB.
type AnimDecimateOptions struct {
	// Clip names a single animation clip to decimate; empty decimates all clips in the GLB unless Clips names some.
	Clip string
	// Clips names further clips to decimate, each a clip name or else a 0-based clip index.
	Clips []string
	// PosTol is the maximum allowed translation Euclidean error in meters (default 1e-3 when unset and 0).
	PosTol    float64
	PosTolSet bool
	// RotTolDeg is the maximum allowed rotation geodesic angular error in degrees (default 0.25 when unset and 0).
	RotTolDeg float64
	RotTolSet bool
	// ScaleTol is the maximum allowed scale Euclidean error (default 1e-3 when unset and 0).
	ScaleTol    float64
	ScaleTolSet bool
	// WeightTol is the maximum allowed morph-weight per-target absolute error (default 1e-3 when unset and 0).
	WeightTol    float64
	WeightTolSet bool
	// CollapseConstant collapses constant channels down to 1 keyframe instead of keeping 2 endpoint keyframes.
	CollapseConstant bool
	// ErrorSpace is "local" (the default) to bound each channel in its own space, or "object" to bound translation, rotation and scale channels by how far they move virtual vertices through the hierarchy.
	ErrorSpace string
	// Shell is the object-space distance in meters of the virtual vertices from each joint (default 0.03 when unset and 0).
	Shell    float64
	ShellSet bool
	// Tol is the object-space tolerance in meters for bones no BoneTols pattern matches (default 0.0005 when unset and 0).
	Tol    float64
	TolSet bool
	// BoneTols overrides Tol per bone; the first matching pattern wins.
	BoneTols []AnimDecimateBoneTol
	// Report measures every processed clip through the hierarchy, also in local mode, and fills the estimated byte and object-error fields.
	Report bool
}

// DefaultAnimDecimateOptions returns the default options for DecimateAnimGLB.
func DefaultAnimDecimateOptions() AnimDecimateOptions {
	return AnimDecimateOptions{
		PosTol:    adecDefaultPosTol,
		RotTolDeg: adecDefaultRotTolDeg,
		ScaleTol:  adecDefaultScaleTol,
		WeightTol: adecDefaultWeightTol,
	}
}

// AnimDecimateClipReport describes the keyframe decimation outcome for one processed animation clip.
type AnimDecimateClipReport struct {
	Clip              string  `json:"clip"`
	Channels          int     `json:"channels"`
	OriginalKeyframes int     `json:"originalKeyframes"`
	OutputKeyframes   int     `json:"outputKeyframes"`
	ReductionPct      float64 `json:"reductionPct"`
	MaxPosError       float64 `json:"maxPosError"`
	MaxRotErrorDeg    float64 `json:"maxRotErrorDeg"`
	MaxScaleError     float64 `json:"maxScaleError"`
	MaxWeightError    float64 `json:"maxWeightError"`
	ConstantCollapsed int     `json:"constantCollapsed"`
	CubicPreserved    int     `json:"cubicPreserved"`
	// The fields below are filled in object mode or with Report.
	EstimatedBytesBefore int     `json:"estimatedBytesBefore,omitempty"`
	EstimatedBytesAfter  int     `json:"estimatedBytesAfter,omitempty"`
	MaxObjectError       float64 `json:"maxObjectError,omitempty"`
	MaxObjectErrorBone   string  `json:"maxObjectErrorBone,omitempty"`
}

// AnimDecimateReport summarizes the result of DecimateAnimGLB.
type AnimDecimateReport struct {
	Input             string                   `json:"input"`
	Output            string                   `json:"output"`
	PosTol            float64                  `json:"posTol"`
	RotTolDeg         float64                  `json:"rotTolDeg"`
	ScaleTol          float64                  `json:"scaleTol"`
	WeightTol         float64                  `json:"weightTol"`
	CollapseConstant  bool                     `json:"collapseConstant"`
	ErrorSpace        string                   `json:"errorSpace,omitempty"`
	Shell             float64                  `json:"shell,omitempty"`
	Tol               float64                  `json:"tol,omitempty"`
	BoneTols          []AnimDecimateBoneTol    `json:"boneTols,omitempty"`
	TotalAnimations   int                      `json:"totalAnimations"`
	ClipsProcessed    int                      `json:"clipsProcessed"`
	OriginalKeyframes int                      `json:"originalKeyframes"`
	OutputKeyframes   int                      `json:"outputKeyframes"`
	ReductionPct      float64                  `json:"reductionPct"`
	OriginalBytes     int                      `json:"originalBytes"`
	OutputBytes       int                      `json:"outputBytes"`
	BytesReductionPct float64                  `json:"bytesReductionPct"`
	Clips             []AnimDecimateClipReport `json:"clips"`
}

type adecQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

type adecTolerances struct {
	pos              float64
	rotDeg           float64
	scale            float64
	weight           float64
	collapseConstant bool
	object           bool
	shell            float64
	objTol           float64
	boneTols         []AnimDecimateBoneTol
	report           bool
}

type adecChannelOutcome struct {
	ch                animcore.AsliceChannel
	origKeys          int
	outKeys           int
	maxErr            float64
	constantCollapsed bool
	cubicPreserved    bool
}

// DecimateAnimGLB applies error-bounded Ramer-Douglas-Peucker keyframe simplification to one
// or all animation clips in inPath, preserving first and last keyframes (unless CollapseConstant
// is set on a constant channel), CUBICSPLINE tangents, meshes, materials, skins, nodes, and
// untouched clips. The deterministic GLB is written atomically to outPath.
func DecimateAnimGLB(inPath, outPath string, opts AnimDecimateOptions) (AnimDecimateReport, error) {
	var rep AnimDecimateReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("decimate: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("decimate: output path is required")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("decimate: read %q: %w", inPath, err)
	}
	outGLB, rep, err := DecimateAnimGLBBytes(glb, opts)
	if err != nil {
		return rep, err
	}
	if err := adecWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("decimate: write %q: %w", outPath, err)
	}
	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// DecimateAnimGLBBytes is DecimateAnimGLB on a GLB in memory: it returns the decimated GLB and a report without Input and Output.
func DecimateAnimGLBBytes(glb []byte, opts AnimDecimateOptions) ([]byte, AnimDecimateReport, error) {
	var rep AnimDecimateReport
	tols, err := adecResolveTolerances(opts)
	if err != nil {
		return nil, rep, err
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("decimate: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("decimate: input GLB contains no animations")
	}

	var targets map[int]bool
	for _, clipName := range append([]string{opts.Clip}, opts.Clips...) {
		if clipName = strings.TrimSpace(clipName); clipName == "" {
			continue
		}
		idx := animcore.FindClipIndex(doc, clipName)
		if idx < 0 {
			return nil, rep, diag.Usagef("decimate: clip %q not found (available: %v)", clipName, animcore.AvailableClipNames(doc))
		}
		if targets == nil {
			targets = map[int]bool{}
		}
		targets[idx] = true
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimDecimateClipReport, 0, len(doc.Animations))
	totalOrigKeys := 0
	totalOutKeys := 0

	for ai, srcAnim := range doc.Animations {
		if targets != nil && !targets[ai] {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		decClip, clipRep := adecDecimateAnimation(doc, srcAnim, ai, tols)
		totalOrigKeys += clipRep.OriginalKeyframes
		totalOutKeys += clipRep.OutputKeyframes
		clipReports = append(clipReports, clipRep)

		if clipRep.OutputKeyframes == clipRep.OriginalKeyframes {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		} else {
			c := decClip
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
		}
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("decimate: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("decimate: verify output glb: %w", err)
	}

	origBytes := len(glb)
	outBytes := len(outGLB)

	rep = AnimDecimateReport{
		PosTol:            animcore.R6(tols.pos),
		RotTolDeg:         animcore.R6(tols.rotDeg),
		ScaleTol:          animcore.R6(tols.scale),
		WeightTol:         animcore.R6(tols.weight),
		CollapseConstant:  tols.collapseConstant,
		TotalAnimations:   len(outDoc.Animations),
		ClipsProcessed:    len(clipReports),
		OriginalKeyframes: totalOrigKeys,
		OutputKeyframes:   totalOutKeys,
		ReductionPct:      adecReductionPct(totalOrigKeys, totalOutKeys),
		OriginalBytes:     origBytes,
		OutputBytes:       outBytes,
		BytesReductionPct: adecReductionPct(origBytes, outBytes),
		Clips:             clipReports,
	}
	if tols.object {
		rep.ErrorSpace = adecErrorSpaceObject
		rep.Shell = animcore.R6(tols.shell)
		rep.Tol = animcore.R6(tols.objTol)
		rep.BoneTols = tols.boneTols
	} else if tols.report {
		rep.ErrorSpace = adecErrorSpaceLocal
	}
	return outGLB, rep, nil
}

func adecResolveTolerances(opts AnimDecimateOptions) (adecTolerances, error) {
	pos := opts.PosTol
	if !opts.PosTolSet && pos == 0 {
		pos = adecDefaultPosTol
	}
	if math.IsNaN(pos) || math.IsInf(pos, 0) || pos < 0 {
		return adecTolerances{}, fmt.Errorf("decimate: pos-tol must be finite and >= 0, got %v", opts.PosTol)
	}

	rot := opts.RotTolDeg
	if !opts.RotTolSet && rot == 0 {
		rot = adecDefaultRotTolDeg
	}
	if math.IsNaN(rot) || math.IsInf(rot, 0) || rot < 0 {
		return adecTolerances{}, fmt.Errorf("decimate: rot-tol-deg must be finite and >= 0, got %v", opts.RotTolDeg)
	}

	scale := opts.ScaleTol
	if !opts.ScaleTolSet && scale == 0 {
		scale = adecDefaultScaleTol
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < 0 {
		return adecTolerances{}, fmt.Errorf("decimate: scale-tol must be finite and >= 0, got %v", opts.ScaleTol)
	}

	weight := opts.WeightTol
	if !opts.WeightTolSet && weight == 0 {
		weight = adecDefaultWeightTol
	}
	if math.IsNaN(weight) || math.IsInf(weight, 0) || weight < 0 {
		return adecTolerances{}, fmt.Errorf("decimate: weight-tol must be finite and >= 0, got %v", opts.WeightTol)
	}

	var object bool
	switch strings.ToLower(strings.TrimSpace(opts.ErrorSpace)) {
	case "", adecErrorSpaceLocal:
	case adecErrorSpaceObject:
		object = true
	default:
		return adecTolerances{}, fmt.Errorf("decimate: error-space must be local or object, got %q", opts.ErrorSpace)
	}

	shell := opts.Shell
	if !opts.ShellSet && shell == 0 {
		shell = adecDefaultShell
	}
	if math.IsNaN(shell) || math.IsInf(shell, 0) || shell < 0 {
		return adecTolerances{}, fmt.Errorf("decimate: shell must be finite and >= 0, got %v", opts.Shell)
	}

	objTol := opts.Tol
	if !opts.TolSet && objTol == 0 {
		objTol = adecDefaultObjTol
	}
	if math.IsNaN(objTol) || math.IsInf(objTol, 0) || objTol < 0 {
		return adecTolerances{}, fmt.Errorf("decimate: tol must be finite and >= 0, got %v", opts.Tol)
	}
	for _, bt := range opts.BoneTols {
		if _, err := path.Match(strings.ToLower(bt.Pattern), ""); err != nil || strings.TrimSpace(bt.Pattern) == "" {
			return adecTolerances{}, fmt.Errorf("decimate: invalid bone tolerance pattern %q", bt.Pattern)
		}
		if math.IsNaN(bt.Tol) || math.IsInf(bt.Tol, 0) || bt.Tol < 0 {
			return adecTolerances{}, fmt.Errorf("decimate: bone tolerance for %q must be finite and >= 0, got %v", bt.Pattern, bt.Tol)
		}
	}

	return adecTolerances{
		pos:              pos,
		rotDeg:           rot,
		scale:            scale,
		weight:           weight,
		collapseConstant: opts.CollapseConstant,
		object:           object,
		shell:            shell,
		objTol:           objTol,
		boneTols:         slices.Clone(opts.BoneTols),
		report:           opts.Report,
	}, nil
}

func adecDecimateAnimation(doc *gltf.Document, src gltf.Animation, idx int, tols adecTolerances) (animcore.AsliceClip, AnimDecimateClipReport) {
	channels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	var (
		origKeys          int
		outKeys           int
		maxPosErr         float64
		maxRotErrDeg      float64
		maxScaleErr       float64
		maxWeightErr      float64
		constantCollapsed int
		cubicPreserved    int
	)

	var outcomes []adecChannelOutcome
	var objCtx *adecObjCtx
	if tols.object {
		outcomes, objCtx = adecDecimateObject(doc, src, tols)
	} else {
		for _, ch := range src.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 {
				continue
			}
			outcomes = append(outcomes, adecDecimateChannel(ch, tols))
		}
	}

	for _, res := range outcomes {
		ch := res.ch
		channels = append(channels, res.ch)
		origKeys += res.origKeys
		outKeys += res.outKeys
		if res.constantCollapsed {
			constantCollapsed++
		}
		if res.cubicPreserved {
			cubicPreserved++
		}
		switch gltf.TargetPath(ch.Path) {
		case gltf.PathTranslation:
			if res.maxErr > maxPosErr {
				maxPosErr = res.maxErr
			}
		case gltf.PathRotation:
			if res.maxErr > maxRotErrDeg {
				maxRotErrDeg = res.maxErr
			}
		case gltf.PathScale:
			if res.maxErr > maxScaleErr {
				maxScaleErr = res.maxErr
			}
		default:
			if res.maxErr > maxWeightErr {
				maxWeightErr = res.maxErr
			}
		}
	}

	clip := animcore.AsliceClip{
		Name:     src.Name,
		Channels: channels,
	}
	rep := AnimDecimateClipReport{
		Clip:              adecClipDisplayName(src.Name, idx),
		Channels:          len(channels),
		OriginalKeyframes: origKeys,
		OutputKeyframes:   outKeys,
		ReductionPct:      adecReductionPct(origKeys, outKeys),
		MaxPosError:       animcore.R6(maxPosErr),
		MaxRotErrorDeg:    animcore.R6(maxRotErrDeg),
		MaxScaleError:     animcore.R6(maxScaleErr),
		MaxWeightError:    animcore.R6(maxWeightErr),
		ConstantCollapsed: constantCollapsed,
		CubicPreserved:    cubicPreserved,
	}
	if tols.object || tols.report {
		adecMeasure(doc, src, channels, objCtx, tols, &rep)
	}
	return clip, rep
}

func adecDecimateChannel(ch gltf.AnimationChannel, tols adecTolerances) adecChannelOutcome {
	n := len(ch.Times)
	stride := ch.Stride

	// Preserve CUBICSPLINE channels verbatim so Hermite tangents are never corrupted.
	if ch.Interpolation == gltf.InterpolationCubicSpline {
		interp := "CUBICSPLINE"
		vals := slices.Clone(ch.Values)
		if len(vals) != 3*stride*n {
			interp = "LINEAR"
			vals = make([]float32, 0, n*stride)
			for _, t := range ch.Times {
				vals = append(vals, animcore.SampleOrigChannelFlat(ch, t)...)
			}
		}
		return adecChannelOutcome{
			ch: animcore.AsliceChannel{
				Node:          ch.TargetNode,
				Path:          string(ch.Path),
				Interpolation: interp,
				Times:         slices.Clone(ch.Times),
				Values:        vals,
				Stride:        stride,
			},
			origKeys:       n,
			outKeys:        n,
			cubicPreserved: interp == "CUBICSPLINE",
		}
	}

	interp := "LINEAR"
	if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}

	// Guard against malformed value buffers.
	if len(ch.Values) < n*stride || n <= 1 {
		return adecChannelOutcome{
			ch: animcore.AsliceChannel{
				Node:          ch.TargetNode,
				Path:          string(ch.Path),
				Interpolation: interp,
				Times:         slices.Clone(ch.Times),
				Values:        slices.Clone(ch.Values),
				Stride:        stride,
			},
			origKeys: n,
			outKeys:  n,
		}
	}

	tol := adecToleranceForPath(ch.Path, tols)

	// Check if the entire channel is constant relative to key[0] within tolerance.
	isConst, constMaxErr := adecIsConstantChannel(ch, tol)
	if isConst && tols.collapseConstant {
		outTimes := []float32{adecCleanZero(ch.Times[0])}
		outVals := adecCleanSlice(ch.Values[:stride])
		return adecChannelOutcome{
			ch: animcore.AsliceChannel{
				Node:          ch.TargetNode,
				Path:          string(ch.Path),
				Interpolation: interp,
				Times:         outTimes,
				Values:        outVals,
				Stride:        stride,
			},
			origKeys:          n,
			outKeys:           1,
			maxErr:            constMaxErr,
			constantCollapsed: n > 1,
		}
	}

	var kept []int
	var maxErr float64
	if interp == "STEP" {
		kept, maxErr = adecDecimateStep(ch, tol)
	} else {
		kept, maxErr = adecDecimateLinearRDP(ch, tol)
	}

	outTimes := make([]float32, len(kept))
	outVals := make([]float32, 0, len(kept)*stride)
	for i, k := range kept {
		outTimes[i] = adecCleanZero(ch.Times[k])
		off := k * stride
		for d := range stride {
			outVals = append(outVals, adecCleanZero(ch.Values[off+d]))
		}
	}
	if ch.Path == gltf.PathRotation {
		adecUnwrapQuats(outVals)
	}

	return adecChannelOutcome{
		ch: animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         outTimes,
			Values:        outVals,
			Stride:        stride,
		},
		origKeys:          n,
		outKeys:           len(kept),
		maxErr:            maxErr,
		constantCollapsed: isConst && len(kept) < n,
	}
}

func adecIsConstantChannel(ch gltf.AnimationChannel, tol float64) (bool, float64) {
	n := len(ch.Times)
	stride := ch.Stride
	v0 := ch.Values[:stride]
	maxErr := 0.0
	for k := 1; k < n; k++ {
		vk := ch.Values[k*stride : (k+1)*stride]
		d := adecKeyDistance(ch.Path, v0, vk)
		if d > tol {
			return false, d
		}
		if d > maxErr {
			maxErr = d
		}
	}
	return true, maxErr
}

// adecDecimateStep removes interior STEP keyframes whose value matches the most recently kept
// keyframe within tol, always preserving index 0 and index n-1.
func adecDecimateStep(ch gltf.AnimationChannel, tol float64) ([]int, float64) {
	n := len(ch.Times)
	stride := ch.Stride
	if n <= 2 {
		if n == 2 {
			return []int{0, 1}, 0
		}
		return []int{0}, 0
	}

	kept := make([]int, 0, n)
	kept = append(kept, 0)
	last := 0
	maxErr := 0.0
	for k := 1; k < n-1; k++ {
		vLast := ch.Values[last*stride : (last+1)*stride]
		vk := ch.Values[k*stride : (k+1)*stride]
		d := adecKeyDistance(ch.Path, vLast, vk)
		if d > tol {
			kept = append(kept, k)
			last = k
		} else if d > maxErr {
			maxErr = d
		}
	}
	kept = append(kept, n-1)
	return kept, maxErr
}

// adecDecimateLinearRDP runs error-bounded Ramer-Douglas-Peucker simplification on a LINEAR
// channel, always keeping index 0 and index n-1 and guaranteeing every dropped keyframe has
// interpolation error <= tol against the resulting simplified curve.
func adecDecimateLinearRDP(ch gltf.AnimationChannel, tol float64) ([]int, float64) {
	n := len(ch.Times)
	if n <= 2 {
		if n == 2 {
			return []int{0, 1}, 0
		}
		return []int{0}, 0
	}

	keep := make([]bool, n)
	keep[0] = true
	keep[n-1] = true

	var maxObserved float64

	// Iterative stack avoids deep recursion on long baked mocap clips.
	type adecSpan struct{ lo, hi int }
	stack := []adecSpan{{lo: 0, hi: n - 1}}
	for len(stack) > 0 {
		sp := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		lo, hi := sp.lo, sp.hi
		if hi-lo < 2 {
			continue
		}

		// For rotations, force a split if endpoints are nearly antipodal (>= 170 deg)
		// so shortest-path slerp between consecutive kept keyframes is never ambiguous.
		forceSplit := false
		if ch.Path == gltf.PathRotation && ch.Stride >= 4 {
			qLo := adecReadQuat(ch.Values[lo*ch.Stride : (lo+1)*ch.Stride])
			qHi := adecReadQuat(ch.Values[hi*ch.Stride : (hi+1)*ch.Stride])
			if adecQuatAngleDeg(qLo, qHi) > adecMaxRotSpanDeg {
				forceSplit = true
			}
		}

		bestIdx := -1
		bestErr := -1.0
		tLo := float64(ch.Times[lo])
		tHi := float64(ch.Times[hi])
		dt := tHi - tLo
		vLo := ch.Values[lo*ch.Stride : (lo+1)*ch.Stride]
		vHi := ch.Values[hi*ch.Stride : (hi+1)*ch.Stride]

		for k := lo + 1; k < hi; k++ {
			alpha := 0.0
			if dt > adecTimeEps {
				alpha = (float64(ch.Times[k]) - tLo) / dt
				if alpha < 0 {
					alpha = 0
				} else if alpha > 1 {
					alpha = 1
				}
			}
			vk := ch.Values[k*ch.Stride : (k+1)*ch.Stride]
			e := adecInterpError(ch.Path, vLo, vHi, alpha, vk)
			if e > bestErr {
				bestErr = e
				bestIdx = k
			}
		}

		if bestErr > tol || forceSplit {
			splitIdx := bestIdx
			if splitIdx <= lo || splitIdx >= hi {
				splitIdx = lo + (hi-lo)/2
			}
			keep[splitIdx] = true
			stack = append(stack, adecSpan{lo: splitIdx, hi: hi})
			stack = append(stack, adecSpan{lo: lo, hi: splitIdx})
		} else if bestErr > maxObserved {
			maxObserved = bestErr
		}
	}

	kept := make([]int, 0, n)
	for i, ok := range keep {
		if ok {
			kept = append(kept, i)
		}
	}
	return kept, maxObserved
}

func adecToleranceForPath(path gltf.TargetPath, tols adecTolerances) float64 {
	switch path {
	case gltf.PathTranslation:
		return tols.pos
	case gltf.PathRotation:
		return tols.rotDeg
	case gltf.PathScale:
		return tols.scale
	default:
		return tols.weight
	}
}

func adecKeyDistance(path gltf.TargetPath, a, b []float32) float64 {
	switch path {
	case gltf.PathTranslation, gltf.PathScale:
		if len(a) < 3 || len(b) < 3 {
			return 0
		}
		dx := float64(a[0]) - float64(b[0])
		dy := float64(a[1]) - float64(b[1])
		dz := float64(a[2]) - float64(b[2])
		return math.Sqrt(dx*dx + dy*dy + dz*dz)
	case gltf.PathRotation:
		if len(a) < 4 || len(b) < 4 {
			return 0
		}
		return adecQuatAngleDeg(adecReadQuat(a), adecReadQuat(b))
	default:
		n := min(len(a), len(b))
		maxDiff := 0.0
		for i := range n {
			d := math.Abs(float64(a[i]) - float64(b[i]))
			if d > maxDiff {
				maxDiff = d
			}
		}
		return maxDiff
	}
}

func adecInterpError(path gltf.TargetPath, a, b []float32, alpha float64, actual []float32) float64 {
	switch path {
	case gltf.PathTranslation, gltf.PathScale:
		if len(a) < 3 || len(b) < 3 || len(actual) < 3 {
			return 0
		}
		px := float64(a[0]) + alpha*(float64(b[0])-float64(a[0]))
		py := float64(a[1]) + alpha*(float64(b[1])-float64(a[1]))
		pz := float64(a[2]) + alpha*(float64(b[2])-float64(a[2]))
		dx := float64(actual[0]) - px
		dy := float64(actual[1]) - py
		dz := float64(actual[2]) - pz
		return math.Sqrt(dx*dx + dy*dy + dz*dz)
	case gltf.PathRotation:
		if len(a) < 4 || len(b) < 4 || len(actual) < 4 {
			return 0
		}
		qa := adecReadQuat(a)
		qb := adecReadQuat(b)
		pred := adecSlerp(qa, qb, alpha)
		qk := adecReadQuat(actual)
		return adecQuatAngleDeg(qk, pred)
	default:
		n := min(len(a), min(len(b), len(actual)))
		maxDiff := 0.0
		for i := range n {
			p := float64(a[i]) + alpha*(float64(b[i])-float64(a[i]))
			d := math.Abs(float64(actual[i]) - p)
			if d > maxDiff {
				maxDiff = d
			}
		}
		return maxDiff
	}
}

func adecReadQuat(v []float32) adecQuat {
	q := adecQuat{
		X: float64(v[0]),
		Y: float64(v[1]),
		Z: float64(v[2]),
		W: float64(v[3]),
	}
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return adecQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return adecQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func adecSlerp(a, b adecQuat, t float64) adecQuat {
	dot := a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W
	if dot < 0 {
		dot = -dot
		b = adecQuat{-b.X, -b.Y, -b.Z, -b.W}
	}
	if dot > 0.999999 {
		r := adecQuat{
			X: a.X + t*(b.X-a.X),
			Y: a.Y + t*(b.Y-a.Y),
			Z: a.Z + t*(b.Z-a.Z),
			W: a.W + t*(b.W-a.W),
		}
		n := math.Sqrt(r.X*r.X + r.Y*r.Y + r.Z*r.Z + r.W*r.W)
		if n < 1e-12 {
			return a
		}
		inv := 1.0 / n
		return adecQuat{r.X * inv, r.Y * inv, r.Z * inv, r.W * inv}
	}
	if dot > 1 {
		dot = 1
	}
	theta := math.Acos(dot)
	sinTheta := math.Sin(theta)
	wa := math.Sin((1.0-t)*theta) / sinTheta
	wb := math.Sin(t*theta) / sinTheta
	r := adecQuat{
		X: wa*a.X + wb*b.X,
		Y: wa*a.Y + wb*b.Y,
		Z: wa*a.Z + wb*b.Z,
		W: wa*a.W + wb*b.W,
	}
	n := math.Sqrt(r.X*r.X + r.Y*r.Y + r.Z*r.Z + r.W*r.W)
	if n < 1e-12 {
		return a
	}
	inv := 1.0 / n
	return adecQuat{r.X * inv, r.Y * inv, r.Z * inv, r.W * inv}
}

func adecQuatAngleDeg(a, b adecQuat) float64 {
	dot := math.Abs(a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W)
	if dot > 1 {
		dot = 1
	}
	return 2.0 * math.Acos(dot) * (180.0 / math.Pi)
}

func adecUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i+0] = adecCleanZero(-vals[i+0])
			vals[i+1] = adecCleanZero(-vals[i+1])
			vals[i+2] = adecCleanZero(-vals[i+2])
			vals[i+3] = adecCleanZero(-vals[i+3])
		}
	}
}

func adecClipDisplayName(name string, idx int) string {
	if name != "" {
		return name
	}
	return fmt.Sprintf("#%d", idx)
}

func adecReductionPct(orig, out int) float64 {
	if orig <= 0 {
		return 0
	}
	pct := 100.0 * float64(orig-out) / float64(orig)
	return math.Round(pct*100.0) / 100.0
}

func adecCleanSlice(src []float32) []float32 {
	out := slices.Clone(src)
	for i, v := range out {
		out[i] = adecCleanZero(v)
	}
	return out
}

func adecCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func adecWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-decimate-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
