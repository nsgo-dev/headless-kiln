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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	arsmDefaultFPS = 30.0
	arsmMinFPS     = 1.0
	arsmMaxFPS     = 240.0
)

// AnimResampleFPSOptions configures ResampleAnimFPSGLB and ResampleAnimFPSGLBBytes,
// which bake and resample glTF animation tracks (LINEAR, STEP, CUBICSPLINE) onto
// a uniform game framerate with shortest-arc SLERP and hemisphere-consistent quaternions.
type AnimResampleFPSOptions struct {
	// FPS is the target uniform sampling rate in frames per second (default 30, range [1, 240]).
	FPS float64
	// Clip selects a single animation clip by exact name or 0-based index; empty resamples all clips.
	Clip string
	// IncludeEnd ensures the exact clip endTime is appended as the final keyframe
	// when the clip duration is not an exact multiple of 1/FPS (default true).
	IncludeEnd bool
	// KeepStep leaves STEP interpolation channels untouched instead of resampling them to LINEAR.
	KeepStep bool
}

// DefaultAnimResampleFPSOptions returns the default options for uniform-FPS animation resampling.
func DefaultAnimResampleFPSOptions() AnimResampleFPSOptions {
	return AnimResampleFPSOptions{
		FPS:        arsmDefaultFPS,
		IncludeEnd: true,
		KeepStep:   false,
	}
}

// AnimResampleFPSClipReport summarizes one resampled animation clip.
type AnimResampleFPSClipReport struct {
	Name              string  `json:"name"`
	Duration          float64 `json:"duration"`
	Channels          int     `json:"channels"`
	InputKeyframes    int     `json:"inputKeyframes"`
	OutputKeyframes   int     `json:"outputKeyframes"`
	SamplesPerChannel int     `json:"samplesPerChannel"`
}

// AnimResampleFPSReport summarizes overall and per-clip results of uniform-FPS resampling.
type AnimResampleFPSReport struct {
	FPS             float64                     `json:"fps"`
	ProcessedClips  int                         `json:"processedClips"`
	InputKeyframes  int                         `json:"inputKeyframes"`
	OutputKeyframes int                         `json:"outputKeyframes"`
	Clips           []AnimResampleFPSClipReport `json:"clips"`
}

type arsmQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// ResampleAnimFPSGLB reads a binary glTF (.glb) from inPath, resamples selected animation
// clips onto a uniform framerate, and writes the repacked GLB atomically to outPath.
func ResampleAnimFPSGLB(inPath, outPath string, opts AnimResampleFPSOptions) (AnimResampleFPSReport, error) {
	var rep AnimResampleFPSReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animresample: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animresample: output path is required")
	}

	inBytes, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animresample: read input: %w", err)
	}

	outBytes, rep, err := ResampleAnimFPSGLBBytes(inBytes, opts)
	if err != nil {
		return rep, err
	}

	if err := arsmWriteFileAtomic(outPath, outBytes); err != nil {
		return rep, fmt.Errorf("animresample: write output: %w", err)
	}
	return rep, nil
}

// ResampleAnimFPSGLBBytes resamples selected animation clips in a binary glTF (.glb)
// byte buffer onto a uniform framerate, converting LINEAR, STEP (unless KeepStep is true),
// and CUBICSPLINE tracks to runtime LINEAR tracks with a shared uniform time-grid accessor
// per clip and hemisphere-consistent unit quaternions.
func ResampleAnimFPSGLBBytes(in []byte, opts AnimResampleFPSOptions) ([]byte, AnimResampleFPSReport, error) {
	var rep AnimResampleFPSReport

	if err := arsmValidateOptions(opts); err != nil {
		return nil, rep, err
	}

	doc, err := modelfile.Load(in, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animresample: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animresample: input GLB contains no animations")
	}

	selected := make([]bool, len(doc.Animations))
	clipSelector := strings.TrimSpace(opts.Clip)
	if clipSelector != "" {
		idx := animcore.FindClipIndex(doc, clipSelector)
		if idx < 0 {
			return nil, rep, diag.Usagef("animresample: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
		selected[idx] = true
	} else {
		for i := range selected {
			selected[i] = true
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimResampleFPSClipReport, 0, len(doc.Animations))
	totalInKeys := 0
	totalOutKeys := 0

	for ai, srcAnim := range doc.Animations {
		if !selected[ai] {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		clip, cRep := arsmResampleClip(srcAnim, opts)
		totalInKeys += cRep.InputKeyframes
		totalOutKeys += cRep.OutputKeyframes
		clipReports = append(clipReports, cRep)

		c := clip
		entries = append(entries, animcore.AsliceAnimEntry{
			KeepIndex:  -1,
			ExtrasFrom: ai,
			New:        &c,
		})
	}

	outGLB, err := animslice.AsliceRepackGLB(in, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animresample: repack glb: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animresample: verify output glb: %w", err)
	}

	rep = AnimResampleFPSReport{
		FPS:             opts.FPS,
		ProcessedClips:  len(clipReports),
		InputKeyframes:  totalInKeys,
		OutputKeyframes: totalOutKeys,
		Clips:           clipReports,
	}
	return outGLB, rep, nil
}

func arsmValidateOptions(opts AnimResampleFPSOptions) error {
	if math.IsNaN(opts.FPS) || math.IsInf(opts.FPS, 0) || opts.FPS < arsmMinFPS || opts.FPS > arsmMaxFPS {
		return fmt.Errorf("animresample: fps must be finite and in [%g, %g], got %v", arsmMinFPS, arsmMaxFPS, opts.FPS)
	}
	return nil
}

func arsmResampleClip(src gltf.Animation, opts AnimResampleFPSOptions) (animcore.AsliceClip, AnimResampleFPSClipReport) {
	hasRange := false
	var startTime, endTime float32
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		t0 := ch.Times[0]
		t1 := ch.Times[len(ch.Times)-1]
		if !hasRange {
			startTime, endTime = t0, t1
			hasRange = true
		} else {
			if t0 < startTime {
				startTime = t0
			}
			if t1 > endTime {
				endTime = t1
			}
		}
	}

	var grid []float32
	if hasRange {
		grid = arsmBuildUniformGrid(startTime, endTime, opts.FPS, opts.IncludeEnd)
	}

	channels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	inKeys := 0
	outKeys := 0
	resampledChannels := 0

	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		inKeys += len(ch.Times)

		if opts.KeepStep && ch.Interpolation == gltf.InterpolationStep {
			outCh := animcore.AsliceChannel{
				Node:          ch.TargetNode,
				Path:          string(ch.Path),
				Interpolation: "STEP",
				Times:         slices.Clone(ch.Times),
				Values:        slices.Clone(ch.Values),
				Stride:        ch.Stride,
			}
			outKeys += len(outCh.Times)
			channels = append(channels, outCh)
			continue
		}

		vals := make([]float32, 0, len(grid)*ch.Stride)
		for _, t := range grid {
			vals = append(vals, arsmEvalChannel(ch, t)...)
		}
		if ch.Path == gltf.PathRotation {
			arsmEnforceHemisphere(vals)
		}

		outCh := animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: "LINEAR",
			Times:         grid,
			Values:        vals,
			Stride:        ch.Stride,
		}
		outKeys += len(outCh.Times)
		resampledChannels++
		channels = append(channels, outCh)
	}

	clip := animcore.AsliceClip{
		Name:     src.Name,
		Channels: channels,
	}
	samplesPerChannel := 0
	if resampledChannels > 0 {
		samplesPerChannel = len(grid)
	}
	cRep := AnimResampleFPSClipReport{
		Name:              src.Name,
		Duration:          animcore.R6(animslice.AsliceClipDuration(&clip)),
		Channels:          len(channels),
		InputKeyframes:    inKeys,
		OutputKeyframes:   outKeys,
		SamplesPerChannel: samplesPerChannel,
	}
	return clip, cRep
}

// arsmBuildUniformGrid generates uniform 1/fps timestamps over [startTime, endTime].
// When includeEnd is true, endTime is appended as the final sample if the duration
// is not an exact multiple of 1/fps.
func arsmBuildUniformGrid(startTime, endTime float32, fps float64, includeEnd bool) []float32 {
	if endTime <= startTime {
		return []float32{arsmCleanZero(startTime)}
	}

	dt := 1.0 / fps
	start64 := float64(startTime)
	end64 := float64(endTime)
	dur := end64 - start64
	// A thousandth of a frame, so an end time rounded to float32 still falls on its frame.
	eps := 1e-3 * dt

	est := int(math.Ceil(dur*fps)) + 2
	times := make([]float32, 0, est)
	times = append(times, arsmCleanZero(startTime))

	for k := 1; ; k++ {
		t := start64 + float64(k)*dt
		if t > end64+eps {
			break
		}
		if math.Abs(t-end64) <= eps {
			if endTime > times[len(times)-1] {
				times = append(times, arsmCleanZero(endTime))
			} else {
				times[len(times)-1] = arsmCleanZero(endTime)
			}
			break
		}
		tf := arsmCleanZero(float32(t))
		if tf > times[len(times)-1] && tf < endTime {
			times = append(times, tf)
		}
	}

	if includeEnd && times[len(times)-1] < endTime {
		times = append(times, arsmCleanZero(endTime))
	}
	return times
}

// arsmEvalChannel evaluates ch at time t using exact LINEAR, STEP, or CUBICSPLINE
// Hermite interpolation, returning a flat slice of length ch.Stride.
func arsmEvalChannel(ch gltf.AnimationChannel, t float32) []float32 {
	n := len(ch.Times)
	stride := ch.Stride
	if n == 0 || stride <= 0 {
		return nil
	}

	if ch.Interpolation == gltf.InterpolationCubicSpline {
		return arsmEvalCubicSpline(ch, t)
	}

	if len(ch.Values) < n*stride {
		return make([]float32, stride)
	}
	if n == 1 || t <= ch.Times[0] {
		return arsmFinishSample(ch.Path == gltf.PathRotation, ch.Values[:stride])
	}
	if t >= ch.Times[n-1] {
		return arsmFinishSample(ch.Path == gltf.PathRotation, ch.Values[(n-1)*stride:n*stride])
	}

	idx, found := slices.BinarySearch(ch.Times, t)
	if found {
		return arsmFinishSample(ch.Path == gltf.PathRotation, ch.Values[idx*stride:(idx+1)*stride])
	}
	a := idx - 1
	b := idx

	if ch.Interpolation == gltf.InterpolationStep {
		return arsmFinishSample(ch.Path == gltf.PathRotation, ch.Values[a*stride:(a+1)*stride])
	}

	dt := float64(ch.Times[b]) - float64(ch.Times[a])
	u := 0.0
	if dt > 0 {
		u = (float64(t) - float64(ch.Times[a])) / dt
	}

	if ch.Path == gltf.PathRotation {
		q0 := arsmQuatAt(ch.Values, a)
		q1 := arsmQuatAt(ch.Values, b)
		q := arsmQuatSlerp(q0, q1, u)
		return []float32{
			arsmCleanZero(float32(q.X)),
			arsmCleanZero(float32(q.Y)),
			arsmCleanZero(float32(q.Z)),
			arsmCleanZero(float32(q.W)),
		}
	}

	out := make([]float32, stride)
	oa := a * stride
	ob := b * stride
	for c := range stride {
		v0 := float64(ch.Values[oa+c])
		v1 := float64(ch.Values[ob+c])
		out[c] = arsmCleanZero(float32(v0 + u*(v1-v0)))
	}
	return out
}

// arsmEvalCubicSpline evaluates a glTF 2.0 CUBICSPLINE channel using the exact
// cubic Hermite polynomial:
// p(t) = (2s^3 - 3s^2 + 1)v0 + dt*(s^3 - 2s^2 + s)b0 + (-2s^3 + 3s^2)v1 + dt*(s^3 - s^2)a1
func arsmEvalCubicSpline(ch gltf.AnimationChannel, t float32) []float32 {
	n := len(ch.Times)
	stride := ch.Stride
	if len(ch.Values) < n*3*stride {
		return make([]float32, stride)
	}

	valSlice := func(k int) []float32 {
		off := (3*k + 1) * stride
		return ch.Values[off : off+stride]
	}

	isRot := ch.Path == gltf.PathRotation
	if n == 1 || t <= ch.Times[0] {
		return arsmFinishSample(isRot, valSlice(0))
	}
	if t >= ch.Times[n-1] {
		return arsmFinishSample(isRot, valSlice(n-1))
	}

	idx, found := slices.BinarySearch(ch.Times, t)
	if found {
		return arsmFinishSample(isRot, valSlice(idx))
	}
	a := idx - 1
	b := idx

	dt := float64(ch.Times[b]) - float64(ch.Times[a])
	if dt <= 0 {
		return arsmFinishSample(isRot, valSlice(a))
	}
	s := (float64(t) - float64(ch.Times[a])) / dt
	s2 := s * s
	s3 := s2 * s

	h00 := 2*s3 - 3*s2 + 1
	h10 := s3 - 2*s2 + s
	h01 := -2*s3 + 3*s2
	h11 := s3 - s2

	v0Off := (3*a + 1) * stride
	b0Off := (3*a + 2) * stride
	a1Off := (3 * b) * stride
	v1Off := (3*b + 1) * stride

	out := make([]float32, stride)
	for c := range stride {
		v0 := float64(ch.Values[v0Off+c])
		b0 := float64(ch.Values[b0Off+c])
		a1 := float64(ch.Values[a1Off+c])
		v1 := float64(ch.Values[v1Off+c])
		out[c] = float32(h00*v0 + dt*h10*b0 + h01*v1 + dt*h11*a1)
	}
	return arsmFinishSample(isRot, out)
}

func arsmFinishSample(isRot bool, src []float32) []float32 {
	out := slices.Clone(src)
	if isRot && len(out) >= 4 {
		q := arsmQuatNorm(arsmQuat{
			X: float64(out[0]),
			Y: float64(out[1]),
			Z: float64(out[2]),
			W: float64(out[3]),
		})
		out[0] = arsmCleanZero(float32(q.X))
		out[1] = arsmCleanZero(float32(q.Y))
		out[2] = arsmCleanZero(float32(q.Z))
		out[3] = arsmCleanZero(float32(q.W))
		return out
	}
	for i := range out {
		out[i] = arsmCleanZero(out[i])
	}
	return out
}

func arsmEnforceHemisphere(vals []float32) {
	for i := 0; i+3 < len(vals); i += 4 {
		q := arsmQuatNorm(arsmQuat{
			X: float64(vals[i]),
			Y: float64(vals[i+1]),
			Z: float64(vals[i+2]),
			W: float64(vals[i+3]),
		})
		vals[i] = arsmCleanZero(float32(q.X))
		vals[i+1] = arsmCleanZero(float32(q.Y))
		vals[i+2] = arsmCleanZero(float32(q.Z))
		vals[i+3] = arsmCleanZero(float32(q.W))
	}
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = arsmCleanZero(-vals[i])
			vals[i+1] = arsmCleanZero(-vals[i+1])
			vals[i+2] = arsmCleanZero(-vals[i+2])
			vals[i+3] = arsmCleanZero(-vals[i+3])
		}
	}
}

func arsmQuatAt(vals []float32, idx int) arsmQuat {
	off := idx * 4
	return arsmQuatNorm(arsmQuat{
		X: float64(vals[off]),
		Y: float64(vals[off+1]),
		Z: float64(vals[off+2]),
		W: float64(vals[off+3]),
	})
}

func arsmQuatNorm(q arsmQuat) arsmQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return arsmQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return arsmQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func arsmQuatSlerp(a, b arsmQuat, t float64) arsmQuat {
	dot := a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W
	if dot < 0 {
		dot = -dot
		b = arsmQuat{-b.X, -b.Y, -b.Z, -b.W}
	}
	if dot > 0.999995 {
		return arsmQuatNorm(arsmQuat{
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
	return arsmQuatNorm(arsmQuat{
		X: s0*a.X + s1*b.X,
		Y: s0*a.Y + s1*b.Y,
		Z: s0*a.Z + s1*b.Z,
		W: s0*a.W + s1*b.W,
	})
}

func arsmCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func arsmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animresample-*.tmp")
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
