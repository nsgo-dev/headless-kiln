package animrootmotion

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// Default tolerances for ResampleAnimGLB curve simplification.
const (
	DefaultResamplePosTol    = 0.001 // meters
	DefaultResampleRotTolDeg = 0.25  // degrees
	DefaultResampleScaleTol  = 0.001 // unitless scale delta
	DefaultResampleWeightTol = 0.002 // morph target weight delta
)

// AnimResampleOptions configures ResampleAnimGLB, the Blender-style keyframe
// resampler, frame-rate converter, and error-bounded RDP curve simplifier.
type AnimResampleOptions struct {
	// Clip names the exact animation clip to process; empty processes all clips in the GLB.
	Clip string
	// FPS resamples animation channels uniformly at 1/FPS seconds (> 0 enables),
	// always preserving exact first and last timestamps; 0 keeps original timestamps.
	FPS float64
	// Simplify enables error-bounded Ramer-Douglas-Peucker curve simplification
	// after optional resampling.
	Simplify bool
	// PosTol is the maximum Euclidean translation error in meters (0 uses DefaultResamplePosTol).
	PosTol float64
	// RotTolDeg is the maximum geodesic rotation error in degrees (0 uses DefaultResampleRotTolDeg).
	RotTolDeg float64
	// ScaleTol is the maximum Euclidean scale error (0 uses DefaultResampleScaleTol).
	ScaleTol float64
	// WeightTol is the maximum Euclidean morph weight error (0 uses DefaultResampleWeightTol).
	WeightTol float64
}

// DefaultAnimResampleOptions returns the default options for ResampleAnimGLB.
func DefaultAnimResampleOptions() AnimResampleOptions {
	return AnimResampleOptions{
		Simplify:  true,
		PosTol:    DefaultResamplePosTol,
		RotTolDeg: DefaultResampleRotTolDeg,
		ScaleTol:  DefaultResampleScaleTol,
		WeightTol: DefaultResampleWeightTol,
	}
}

// AnimResampleClipReport summarizes keyframe counts and duration for one processed clip.
type AnimResampleClipReport struct {
	Name       string  `json:"name"`
	Duration   float64 `json:"duration"`
	Channels   int     `json:"channels"`
	KeysBefore int     `json:"keysBefore"`
	KeysAfter  int     `json:"keysAfter"`
}

// AnimResampleReport summarizes overall and per-clip results of ResampleAnimGLB.
type AnimResampleReport struct {
	Input             string                   `json:"input"`
	Output            string                   `json:"output"`
	ClipsProcessed    int                      `json:"clipsProcessed"`
	ChannelsProcessed int                      `json:"channelsProcessed"`
	KeysBefore        int                      `json:"keysBefore"`
	KeysAfter         int                      `json:"keysAfter"`
	ReductionPct      float64                  `json:"reductionPct"`
	FPS               float64                  `json:"fps,omitempty"`
	ClipReports       []AnimResampleClipReport `json:"clipReports"`
}

type arespQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// ResampleAnimGLB resamples and/or simplifies animation clips in a binary glTF (.glb)
// file and writes the repacked GLB atomically to outPath, preserving all meshes, skins,
// materials, node hierarchies, and untouched clips.
func ResampleAnimGLB(inPath, outPath string, opts AnimResampleOptions) (AnimResampleReport, error) {
	var rep AnimResampleReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animresamp: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animresamp: output path is required")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animresamp: read input: %w", err)
	}

	outGLB, rep, err := arespProcessGLB(glb, opts)
	if err != nil {
		return rep, err
	}

	if err := arespWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animresamp: write output: %w", err)
	}
	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func arespNormalizeOptions(opts AnimResampleOptions) (AnimResampleOptions, error) {
	if math.IsNaN(opts.FPS) || math.IsInf(opts.FPS, 0) || opts.FPS < 0 {
		return opts, fmt.Errorf("animresamp: fps must be finite and >= 0, got %v", opts.FPS)
	}
	checkTol := func(name string, v, def float64) (float64, error) {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return 0, fmt.Errorf("animresamp: %s must be finite and >= 0, got %v", name, v)
		}
		if v == 0 {
			return def, nil
		}
		return v, nil
	}
	var err error
	if opts.PosTol, err = checkTol("pos-tol", opts.PosTol, DefaultResamplePosTol); err != nil {
		return opts, err
	}
	if opts.RotTolDeg, err = checkTol("rot-tol-deg", opts.RotTolDeg, DefaultResampleRotTolDeg); err != nil {
		return opts, err
	}
	if opts.ScaleTol, err = checkTol("scale-tol", opts.ScaleTol, DefaultResampleScaleTol); err != nil {
		return opts, err
	}
	if opts.WeightTol, err = checkTol("weight-tol", opts.WeightTol, DefaultResampleWeightTol); err != nil {
		return opts, err
	}
	return opts, nil
}

func arespProcessGLB(glb []byte, opts AnimResampleOptions) ([]byte, AnimResampleReport, error) {
	var rep AnimResampleReport

	normOpts, err := arespNormalizeOptions(opts)
	if err != nil {
		return nil, rep, err
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animresamp: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animresamp: input GLB contains no animations")
	}

	clipFilter := strings.TrimSpace(normOpts.Clip)
	selected := make([]bool, len(doc.Animations))
	if clipFilter != "" {
		idx := animcore.FindAnimationIndex(doc, clipFilter)
		if idx < 0 {
			return nil, rep, fmt.Errorf("animresamp: clip %q not found (available: %v)", normOpts.Clip, animcore.AvailableClipNames(doc))
		}
		selected[idx] = true
	} else {
		for i := range selected {
			selected[i] = true
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimResampleClipReport, 0, len(doc.Animations))
	totalChannels := 0
	totalKeysBefore := 0
	totalKeysAfter := 0

	for ai, srcAnim := range doc.Animations {
		if !selected[ai] {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		processed, keysBefore, keysAfter := arespProcessClip(srcAnim, normOpts)
		totalChannels += len(processed.Channels)
		totalKeysBefore += keysBefore
		totalKeysAfter += keysAfter

		clipReports = append(clipReports, AnimResampleClipReport{
			Name:       srcAnim.Name,
			Duration:   animcore.R6(animslice.AsliceClipDuration(&processed)),
			Channels:   len(processed.Channels),
			KeysBefore: keysBefore,
			KeysAfter:  keysAfter,
		})

		c := processed
		entries = append(entries, animcore.AsliceAnimEntry{
			KeepIndex:  -1,
			ExtrasFrom: ai,
			New:        &c,
		})
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animresamp: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animresamp: verify output glb: %w", err)
	}

	reductionPct := 0.0
	if totalKeysBefore > 0 {
		reductionPct = animcore.R6(100.0 * (1.0 - float64(totalKeysAfter)/float64(totalKeysBefore)))
	}

	rep = AnimResampleReport{
		ClipsProcessed:    len(clipReports),
		ChannelsProcessed: totalChannels,
		KeysBefore:        totalKeysBefore,
		KeysAfter:         totalKeysAfter,
		ReductionPct:      reductionPct,
		FPS:               normOpts.FPS,
		ClipReports:       clipReports,
	}
	return outGLB, rep, nil
}

func arespProcessClip(src gltf.Animation, opts AnimResampleOptions) (animcore.AsliceClip, int, int) {
	channels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	keysBefore := 0
	keysAfter := 0

	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		keysBefore += len(ch.Times)

		outCh := arespProcessChannel(ch, opts)
		keysAfter += len(outCh.Times)
		channels = append(channels, outCh)
	}

	return animcore.AsliceClip{
		Name:     src.Name,
		Channels: channels,
	}, keysBefore, keysAfter
}

func arespProcessChannel(ch gltf.AnimationChannel, opts AnimResampleOptions) animcore.AsliceChannel {
	stride := ch.Stride
	path := string(ch.Path)
	interp := "LINEAR"
	if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}

	var times []float32
	var vals []float32

	if opts.FPS > 0 {
		times = arespBuildUniformTimes(ch.Times, opts.FPS)
		vals = make([]float32, 0, len(times)*stride)
		for _, t := range times {
			vals = append(vals, animcore.SampleOrigChannelFlat(ch, t)...)
		}
	} else {
		times = slices.Clone(ch.Times)
		if ch.Interpolation == gltf.InterpolationCubicSpline {
			vals = make([]float32, 0, len(times)*stride)
			for _, t := range times {
				vals = append(vals, animcore.SampleOrigChannelFlat(ch, t)...)
			}
		} else {
			vals = slices.Clone(ch.Values)
		}
	}

	if path == "rotation" {
		arespNormalizeAndUnwrapQuats(vals)
	}

	if opts.Simplify && len(times) > 2 {
		tol := arespChannelTol(path, opts)
		times, vals = arespSimplifyChannel(path, interp, times, vals, stride, tol)
		if path == "rotation" {
			arespNormalizeAndUnwrapQuats(vals)
		}
	}

	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          path,
		Interpolation: interp,
		Times:         times,
		Values:        vals,
		Stride:        stride,
	}
}

// arespBuildUniformTimes builds uniform 1/FPS sample timestamps over [tStart, tEnd],
// always preserving exact first and last timestamps from origTimes.
func arespBuildUniformTimes(origTimes []float32, fps float64) []float32 {
	n := len(origTimes)
	if n == 0 {
		return nil
	}
	tStart := origTimes[0]
	tEnd := origTimes[n-1]
	if n == 1 || tEnd <= tStart {
		return []float32{tStart}
	}

	dt := 1.0 / fps
	start64 := float64(tStart)
	end64 := float64(tEnd)
	eps := math.Min(1e-6*dt, 1e-6*(end64-start64))

	est := int(math.Ceil((end64-start64)*fps)) + 2
	times := make([]float32, 0, est)
	times = append(times, tStart)

	for k := 1; ; k++ {
		t := start64 + float64(k)*dt
		if t >= end64-eps {
			break
		}
		tf := float32(t)
		if tf > times[len(times)-1] && tf < tEnd {
			times = append(times, tf)
		}
	}

	if tEnd > times[len(times)-1] {
		times = append(times, tEnd)
	} else {
		times[len(times)-1] = tEnd
	}
	return times
}

func arespChannelTol(path string, opts AnimResampleOptions) float64 {
	switch path {
	case "translation":
		return opts.PosTol
	case "rotation":
		return opts.RotTolDeg
	case "scale":
		return opts.ScaleTol
	case "weights":
		return opts.WeightTol
	default:
		return opts.PosTol
	}
}

// arespSimplifyChannel applies error-bounded Ramer-Douglas-Peucker simplification
// while preserving endpoints 0 and N-1, and collapses constant tracks to 2 endpoint keys.
func arespSimplifyChannel(path, interp string, times, vals []float32, stride int, tol float64) ([]float32, []float32) {
	n := len(times)
	if n <= 2 {
		return times, vals
	}

	// Collapse constant tracks directly to 2 endpoint keys.
	if arespIsConstantTrack(path, vals, stride, n, tol) {
		outTimes := []float32{times[0], times[n-1]}
		outVals := make([]float32, 0, 2*stride)
		outVals = append(outVals, vals[:stride]...)
		outVals = append(outVals, vals[(n-1)*stride:n*stride]...)
		return outTimes, outVals
	}

	keep := make([]bool, n)
	keep[0] = true
	keep[n-1] = true

	var recurse func(lo, hi int)
	recurse = func(lo, hi int) {
		if hi <= lo+1 {
			return
		}
		bestIdx := -1
		bestErr := -1.0
		for i := lo + 1; i < hi; i++ {
			err := arespKeyDeviation(path, interp, times, vals, stride, lo, hi, i)
			if err > bestErr {
				bestErr = err
				bestIdx = i
			}
		}
		if bestIdx > lo && bestErr > tol {
			keep[bestIdx] = true
			recurse(lo, bestIdx)
			recurse(bestIdx, hi)
		}
	}
	recurse(0, n-1)

	keptCount := 0
	for _, k := range keep {
		if k {
			keptCount++
		}
	}
	outTimes := make([]float32, 0, keptCount)
	outVals := make([]float32, 0, keptCount*stride)
	for i, k := range keep {
		if !k {
			continue
		}
		outTimes = append(outTimes, times[i])
		outVals = append(outVals, vals[i*stride:(i+1)*stride]...)
	}
	return outTimes, outVals
}

func arespIsConstantTrack(path string, vals []float32, stride, n int, tol float64) bool {
	if path == "rotation" {
		q0 := arespQuatAt(vals, 0)
		for i := 1; i < n; i++ {
			qi := arespQuatAt(vals, i)
			if arespQuatAngleDeg(q0, qi) > tol {
				return false
			}
		}
		return true
	}
	for i := 1; i < n; i++ {
		var sumSq float64
		for c := range stride {
			d := float64(vals[i*stride+c]) - float64(vals[c])
			sumSq += d * d
		}
		if math.Sqrt(sumSq) > tol {
			return false
		}
	}
	return true
}

func arespKeyDeviation(path, interp string, times, vals []float32, stride, lo, hi, idx int) float64 {
	u := 0.0
	if interp != "STEP" {
		dt := float64(times[hi]) - float64(times[lo])
		if dt > 0 {
			u = (float64(times[idx]) - float64(times[lo])) / dt
			if u < 0 {
				u = 0
			} else if u > 1 {
				u = 1
			}
		}
	}

	if path == "rotation" {
		qLo := arespQuatAt(vals, lo)
		qHi := arespQuatAt(vals, hi)
		qInterp := qLo
		if interp != "STEP" {
			qInterp = arespQuatSlerp(qLo, qHi, u)
		}
		qCur := arespQuatAt(vals, idx)
		return arespQuatAngleDeg(qCur, qInterp)
	}

	var sumSq float64
	loOff := lo * stride
	hiOff := hi * stride
	curOff := idx * stride
	for c := range stride {
		vLo := float64(vals[loOff+c])
		vInterp := vLo
		if interp != "STEP" {
			vHi := float64(vals[hiOff+c])
			vInterp = vLo + u*(vHi-vLo)
		}
		d := float64(vals[curOff+c]) - vInterp
		sumSq += d * d
	}
	return math.Sqrt(sumSq)
}

func arespCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func arespQuatAt(vals []float32, idx int) arespQuat {
	off := idx * 4
	q := arespQuat{
		X: float64(vals[off]),
		Y: float64(vals[off+1]),
		Z: float64(vals[off+2]),
		W: float64(vals[off+3]),
	}
	return arespQuatNorm(q)
}

func arespQuatNorm(q arespQuat) arespQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return arespQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return arespQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func arespQuatSlerp(a, b arespQuat, t float64) arespQuat {
	dot := a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W
	if dot < 0 {
		dot = -dot
		b = arespQuat{-b.X, -b.Y, -b.Z, -b.W}
	}
	if dot > 0.999995 {
		return arespQuatNorm(arespQuat{
			X: a.X + t*(b.X-a.X),
			Y: a.Y + t*(b.Y-a.Y),
			Z: a.Z + t*(b.Z-a.Z),
			W: a.W + t*(b.W-a.W),
		})
	}
	if dot > 1 {
		dot = 1
	}
	theta0 := math.Acos(dot)
	sin0 := math.Sin(theta0)
	theta := theta0 * t
	s0 := math.Sin(theta0-theta) / sin0
	s1 := math.Sin(theta) / sin0
	return arespQuatNorm(arespQuat{
		X: s0*a.X + s1*b.X,
		Y: s0*a.Y + s1*b.Y,
		Z: s0*a.Z + s1*b.Z,
		W: s0*a.W + s1*b.W,
	})
}

func arespQuatAngleDeg(a, b arespQuat) float64 {
	dot := math.Abs(a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W)
	if dot > 1 {
		dot = 1
	}
	return 2.0 * math.Acos(dot) * (180.0 / math.Pi)
}

func arespNormalizeAndUnwrapQuats(vals []float32) {
	for i := 0; i+3 < len(vals); i += 4 {
		q := arespQuatNorm(arespQuat{
			X: float64(vals[i]),
			Y: float64(vals[i+1]),
			Z: float64(vals[i+2]),
			W: float64(vals[i+3]),
		})
		vals[i] = arespCleanZero(float32(q.X))
		vals[i+1] = arespCleanZero(float32(q.Y))
		vals[i+2] = arespCleanZero(float32(q.Z))
		vals[i+3] = arespCleanZero(float32(q.W))
	}
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = arespCleanZero(-vals[i])
			vals[i+1] = arespCleanZero(-vals[i+1])
			vals[i+2] = arespCleanZero(-vals[i+2])
			vals[i+3] = arespCleanZero(-vals[i+3])
		}
	}
}

func arespWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animresamp-*.tmp")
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
