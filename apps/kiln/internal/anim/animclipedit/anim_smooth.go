package animclipedit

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
	asmtDefaultMethod     = "gaussian"
	asmtDefaultWindow     = 5
	asmtDefaultSigma      = 1.0
	asmtDefaultIterations = 1
	asmtDefaultStrength   = 1.0
	asmtMaxIterations     = 20
)

var asmtAllChannels = []string{
	string(gltf.PathTranslation),
	string(gltf.PathRotation),
	string(gltf.PathScale),
	string(gltf.PathWeights),
}

// AnimSmoothOptions configures SmoothAnimGLB.
type AnimSmoothOptions struct {
	// Clip names a single animation clip to smooth; empty smooths all clips in the GLB.
	Clip string
	// Method selects the smoothing kernel: "gaussian" (default), "box", or "laplacian".
	Method string
	// Window is the odd smoothing kernel size >= 3 (default 5).
	Window int
	// Sigma is the Gaussian standard deviation > 0, used when Method is "gaussian" (default 1.0).
	Sigma float64
	// Iterations is the number of smoothing passes in 1..20 (default 1).
	Iterations int
	// Strength is the blend factor in (0, 1] between the original keyframe and smoothed value (default 1.0).
	Strength float64
	// LockEnds keeps the first and last keyframes of each channel unmodified (default true in DefaultAnimSmoothOptions and CLI).
	LockEnds bool
	// Loop wraps neighbor sampling circularly around channel boundaries for cyclic locomotion loops.
	Loop bool
	// Channels is a comma-separated subset of "translation", "rotation", "scale", "weights", or "all" (default "all").
	Channels string
}

// DefaultAnimSmoothOptions returns the default options for SmoothAnimGLB.
func DefaultAnimSmoothOptions() AnimSmoothOptions {
	return AnimSmoothOptions{
		Method:     asmtDefaultMethod,
		Window:     asmtDefaultWindow,
		Sigma:      asmtDefaultSigma,
		Iterations: asmtDefaultIterations,
		Strength:   asmtDefaultStrength,
		LockEnds:   true,
		Loop:       false,
		Channels:   "all",
	}
}

// AnimSmoothReport summarizes the result of SmoothAnimGLB.
type AnimSmoothReport struct {
	Input               string  `json:"input"`
	Output              string  `json:"output"`
	Method              string  `json:"method"`
	Window              int     `json:"window"`
	Sigma               float64 `json:"sigma"`
	Iterations          int     `json:"iterations"`
	Strength            float64 `json:"strength"`
	LockEnds            bool    `json:"lockEnds"`
	Loop                bool    `json:"loop"`
	Channels            string  `json:"channels"`
	TotalAnimations     int     `json:"totalAnimations"`
	ClipsProcessed      int     `json:"clipsProcessed"`
	ChannelsSmoothed    int     `json:"channelsSmoothed"`
	KeyframesSmoothed   int     `json:"keyframesSmoothed"`
	MaxPositionDelta    float64 `json:"maxPositionDelta"`
	MaxRotationDegDelta float64 `json:"maxRotationDegDelta"`
}

type asmtQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

type asmtConfig struct {
	method       string
	window       int
	sigma        float64
	iterations   int
	strength     float64
	lockEnds     bool
	loop         bool
	channelSet   map[string]bool
	channelsSpec string
	kernel       []float64
}

type asmtChannelStats struct {
	smoothed       bool
	keyframes      int
	maxPosDelta    float64
	maxRotDegDelta float64
}

// ParseAnimSmoothChannels parses a comma-separated channel filter
// ("translation", "rotation", "scale", "weights", or "all") and returns
// the deduplicated canonical list of glTF target paths.
func ParseAnimSmoothChannels(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return slices.Clone(asmtAllChannels), nil
	}
	seen := make(map[string]bool, 4)
	anyProvided := false
	for _, part := range strings.Split(trimmed, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p == "" {
			continue
		}
		anyProvided = true
		switch p {
		case "all":
			for _, c := range asmtAllChannels {
				seen[c] = true
			}
		case string(gltf.PathTranslation), string(gltf.PathRotation), string(gltf.PathScale), string(gltf.PathWeights):
			seen[p] = true
		default:
			return nil, fmt.Errorf("unknown channel %q (want translation, rotation, scale, weights, or all)", p)
		}
	}
	if !anyProvided {
		return slices.Clone(asmtAllChannels), nil
	}
	out := make([]string, 0, len(seen))
	for _, p := range asmtAllChannels {
		if seen[p] {
			out = append(out, p)
		}
	}
	return out, nil
}

// SmoothAnimGLB applies Gaussian, box moving-average, or Laplacian smoothing to one or all
// animation clips in inPath, denoising mocap or procedural jitter across translation, rotation
// (with shortest-path quaternion hemisphere alignment and renormalization), scale, and morph
// weight tracks. The deterministic GLB is written atomically to outPath.
func SmoothAnimGLB(inPath, outPath string, opts AnimSmoothOptions) (AnimSmoothReport, error) {
	var rep AnimSmoothReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animsmooth: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animsmooth: output path is required")
	}

	cfg, err := asmtResolveConfig(opts)
	if err != nil {
		return rep, err
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animsmooth: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animsmooth: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animsmooth: input GLB contains no animations")
	}

	targetIdx := -1
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		targetIdx = animcore.FindClipIndex(doc, clipName)
		if targetIdx < 0 {
			return rep, diag.Usagef("animsmooth: clip %q not found (available: %v)", clipName, animcore.AvailableClipNames(doc))
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipsProcessed := 0
	channelsSmoothed := 0
	keyframesSmoothed := 0
	maxPosDelta := 0.0
	maxRotDegDelta := 0.0

	for ai, srcAnim := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		clipsProcessed++
		outChannels := make([]animcore.AsliceChannel, 0, len(srcAnim.Channels))
		clipModified := false

		for _, ch := range srcAnim.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 {
				continue
			}
			outCh, st := asmtSmoothChannel(ch, cfg)
			outChannels = append(outChannels, outCh)
			if st.smoothed {
				clipModified = true
				channelsSmoothed++
				keyframesSmoothed += st.keyframes
				if st.maxPosDelta > maxPosDelta {
					maxPosDelta = st.maxPosDelta
				}
				if st.maxRotDegDelta > maxRotDegDelta {
					maxRotDegDelta = st.maxRotDegDelta
				}
			}
		}

		if !clipModified {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		} else {
			c := animcore.AsliceClip{
				Name:     srcAnim.Name,
				Channels: outChannels,
			}
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
		}
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animsmooth: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animsmooth: verify output glb: %w", err)
	}
	if err := asmtWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animsmooth: write %q: %w", outPath, err)
	}

	rep = AnimSmoothReport{
		Input:               inPath,
		Output:              outPath,
		Method:              cfg.method,
		Window:              cfg.window,
		Sigma:               animcore.R6(cfg.sigma),
		Iterations:          cfg.iterations,
		Strength:            animcore.R6(cfg.strength),
		LockEnds:            cfg.lockEnds,
		Loop:                cfg.loop,
		Channels:            cfg.channelsSpec,
		TotalAnimations:     len(outDoc.Animations),
		ClipsProcessed:      clipsProcessed,
		ChannelsSmoothed:    channelsSmoothed,
		KeyframesSmoothed:   keyframesSmoothed,
		MaxPositionDelta:    animcore.R6(maxPosDelta),
		MaxRotationDegDelta: animcore.R6(maxRotDegDelta),
	}
	return rep, nil
}

func asmtResolveConfig(opts AnimSmoothOptions) (asmtConfig, error) {
	method := strings.ToLower(strings.TrimSpace(opts.Method))
	if method == "" {
		method = asmtDefaultMethod
	}
	switch method {
	case "gaussian", "box", "laplacian":
	default:
		return asmtConfig{}, fmt.Errorf("animsmooth: unknown method %q (want gaussian, box, or laplacian)", opts.Method)
	}

	window := opts.Window
	if window == 0 {
		window = asmtDefaultWindow
	}
	if window < 3 || window%2 == 0 {
		return asmtConfig{}, fmt.Errorf("animsmooth: window must be an odd integer >= 3, got %d", opts.Window)
	}

	sigma := opts.Sigma
	if sigma == 0 {
		sigma = asmtDefaultSigma
	}
	if math.IsNaN(sigma) || math.IsInf(sigma, 0) || sigma <= 0 {
		return asmtConfig{}, fmt.Errorf("animsmooth: sigma must be finite and > 0, got %v", opts.Sigma)
	}

	iterations := opts.Iterations
	if iterations == 0 {
		iterations = asmtDefaultIterations
	}
	if iterations < 1 || iterations > asmtMaxIterations {
		return asmtConfig{}, fmt.Errorf("animsmooth: iterations must be between 1 and %d, got %d", asmtMaxIterations, opts.Iterations)
	}

	strength := opts.Strength
	if strength == 0 {
		strength = asmtDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 || strength > 1 {
		return asmtConfig{}, fmt.Errorf("animsmooth: strength must be in (0, 1], got %v", opts.Strength)
	}

	channels, err := ParseAnimSmoothChannels(opts.Channels)
	if err != nil {
		return asmtConfig{}, fmt.Errorf("animsmooth: %w", err)
	}
	channelSet := make(map[string]bool, len(channels))
	for _, c := range channels {
		channelSet[c] = true
	}
	channelsSpec := strings.Join(channels, ",")
	if len(channels) == len(asmtAllChannels) {
		channelsSpec = "all"
	}

	kernel := asmtBuildKernel(method, window, sigma)

	return asmtConfig{
		method:       method,
		window:       window,
		sigma:        sigma,
		iterations:   iterations,
		strength:     strength,
		lockEnds:     opts.LockEnds,
		loop:         opts.Loop,
		channelSet:   channelSet,
		channelsSpec: channelsSpec,
		kernel:       kernel,
	}, nil
}

func asmtBuildKernel(method string, window int, sigma float64) []float64 {
	r := window / 2
	w := make([]float64, window)
	switch method {
	case "gaussian":
		inv2s2 := 1.0 / (2.0 * sigma * sigma)
		sum := 0.0
		for d := -r; d <= r; d++ {
			v := math.Exp(-float64(d*d) * inv2s2)
			w[d+r] = v
			sum += v
		}
		for i := range w {
			w[i] /= sum
		}
	case "box":
		inv := 1.0 / float64(window)
		for i := range w {
			w[i] = inv
		}
	case "laplacian":
		// Damped Laplacian update: 0.5 * v[i] + 0.5 * mean(neighbors in [-r..r] \ {0}).
		// Eliminates alternating high-frequency jitter without odd/even parity oscillation.
		neighborW := 0.5 / float64(window-1)
		for d := -r; d <= r; d++ {
			if d == 0 {
				w[d+r] = 0.5
			} else {
				w[d+r] = neighborW
			}
		}
	}
	return w
}

func asmtSmoothChannel(ch gltf.AnimationChannel, cfg asmtConfig) (animcore.AsliceChannel, asmtChannelStats) {
	n := len(ch.Times)
	stride := ch.Stride
	times := slices.Clone(ch.Times)

	// Extract raw channel into canonical layout.
	isCubic := ch.Interpolation == gltf.InterpolationCubicSpline
	interp := "LINEAR"
	if isCubic {
		interp = "CUBICSPLINE"
	} else if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}

	if !cfg.channelSet[string(ch.Path)] {
		return asmtPassthroughChannel(ch, interp), asmtChannelStats{}
	}

	if n <= 1 || (cfg.lockEnds && n <= 2) {
		return asmtPassthroughChannel(ch, interp), asmtChannelStats{}
	}

	// For CUBICSPLINE, extract the keyframe values from the (inTangent, value, outTangent) triplets,
	// smooth only the values, and write them back while keeping valid tangents intact.
	if isCubic {
		if len(ch.Values) == 3*stride*n {
			origVals := make([]float32, n*stride)
			for k := range n {
				srcOff := (3*k + 1) * stride
				copy(origVals[k*stride:(k+1)*stride], ch.Values[srcOff:srcOff+stride])
			}
			smoothedVals, st := asmtSmoothValues(ch.Path, origVals, n, stride, cfg, true)
			outVals := slices.Clone(ch.Values)
			for k := range n {
				dstOff := (3*k + 1) * stride
				copy(outVals[dstOff:dstOff+stride], smoothedVals[k*stride:(k+1)*stride])
			}
			return animcore.AsliceChannel{
				Node:          ch.TargetNode,
				Path:          string(ch.Path),
				Interpolation: "CUBICSPLINE",
				Times:         times,
				Values:        outVals,
				Stride:        stride,
			}, st
		}
		// Malformed CUBICSPLINE buffer: fall back to LINEAR sampled values.
		interp = "LINEAR"
		flat := make([]float32, 0, n*stride)
		for _, t := range times {
			flat = append(flat, animcore.SampleOrigChannelFlat(ch, t)...)
		}
		smoothedVals, st := asmtSmoothValues(ch.Path, flat, n, stride, cfg, false)
		return animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         times,
			Values:        smoothedVals,
			Stride:        stride,
		}, st
	}

	if len(ch.Values) < n*stride {
		return asmtPassthroughChannel(ch, interp), asmtChannelStats{}
	}

	origVals := slices.Clone(ch.Values[:n*stride])
	smoothedVals, st := asmtSmoothValues(ch.Path, origVals, n, stride, cfg, false)
	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: interp,
		Times:         times,
		Values:        smoothedVals,
		Stride:        stride,
	}, st
}

func asmtPassthroughChannel(ch gltf.AnimationChannel, interp string) animcore.AsliceChannel {
	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: interp,
		Times:         slices.Clone(ch.Times),
		Values:        slices.Clone(ch.Values),
		Stride:        ch.Stride,
	}
}

func asmtSmoothValues(path gltf.TargetPath, orig []float32, n, stride int, cfg asmtConfig, preserveCubicHemisphere bool) ([]float32, asmtChannelStats) {
	if path == gltf.PathRotation && stride == 4 {
		return asmtSmoothQuats(orig, n, cfg, preserveCubicHemisphere)
	}
	return asmtSmoothFloats(path, orig, n, stride, cfg)
}

func asmtSmoothFloats(path gltf.TargetPath, orig []float32, n, stride int, cfg asmtConfig) ([]float32, asmtChannelStats) {
	cur := make([]float64, n*stride)
	for i, v := range orig {
		cur[i] = float64(v)
	}
	next := make([]float64, n*stride)
	r := cfg.window / 2

	for range cfg.iterations {
		for k := range n {
			if cfg.lockEnds && (k == 0 || k == n-1) {
				copy(next[k*stride:(k+1)*stride], cur[k*stride:(k+1)*stride])
				continue
			}
			for c := range stride {
				acc := 0.0
				for d := -r; d <= r; d++ {
					idx := asmtSampleIndex(k, d, n, cfg.loop)
					acc += cfg.kernel[d+r] * cur[idx*stride+c]
				}
				next[k*stride+c] = acc
			}
		}
		cur, next = next, cur
	}

	out := make([]float32, n*stride)
	maxPosDelta := 0.0
	smoothedKeys := 0

	for k := range n {
		if cfg.lockEnds && (k == 0 || k == n-1) {
			copy(out[k*stride:(k+1)*stride], orig[k*stride:(k+1)*stride])
			continue
		}
		smoothedKeys++
		for c := range stride {
			o := float64(orig[k*stride+c])
			s := cur[k*stride+c]
			v := o + cfg.strength*(s-o)
			out[k*stride+c] = asmtCleanZero(float32(v))
		}
		if path == gltf.PathTranslation && stride >= 3 {
			dx := float64(out[k*stride+0]) - float64(orig[k*stride+0])
			dy := float64(out[k*stride+1]) - float64(orig[k*stride+1])
			dz := float64(out[k*stride+2]) - float64(orig[k*stride+2])
			dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if dist > maxPosDelta {
				maxPosDelta = dist
			}
		}
	}

	return out, asmtChannelStats{
		smoothed:    smoothedKeys > 0,
		keyframes:   smoothedKeys,
		maxPosDelta: maxPosDelta,
	}
}

func asmtSmoothQuats(orig []float32, n int, cfg asmtConfig, preserveCubicHemisphere bool) ([]float32, asmtChannelStats) {
	origQ := make([]asmtQuat, n)
	cur := make([]asmtQuat, n)
	for k := range n {
		q := asmtReadQuat(orig[k*4 : (k+1)*4])
		origQ[k] = q
		cur[k] = q
	}
	next := make([]asmtQuat, n)
	r := cfg.window / 2

	for range cfg.iterations {
		for k := range n {
			if cfg.lockEnds && (k == 0 || k == n-1) {
				next[k] = cur[k]
				continue
			}
			qRef := cur[k]
			var ax, ay, az, aw float64
			for d := -r; d <= r; d++ {
				idx := asmtSampleIndex(k, d, n, cfg.loop)
				qj := cur[idx]
				if asmtQuatDot(qj, qRef) < 0 {
					qj = asmtQuat{-qj.X, -qj.Y, -qj.Z, -qj.W}
				}
				wt := cfg.kernel[d+r]
				ax += wt * qj.X
				ay += wt * qj.Y
				az += wt * qj.Z
				aw += wt * qj.W
			}
			next[k] = asmtNormalizeQuat(asmtQuat{ax, ay, az, aw}, qRef)
		}
		cur, next = next, cur
	}

	out := make([]float32, n*4)
	maxRotDeg := 0.0
	smoothedKeys := 0

	for k := range n {
		if cfg.lockEnds && (k == 0 || k == n-1) {
			copy(out[k*4:(k+1)*4], orig[k*4:(k+1)*4])
			continue
		}
		smoothedKeys++
		blended := cur[k]
		if cfg.strength < 1.0 {
			blended = asmtSlerp(origQ[k], cur[k], cfg.strength)
		}
		if preserveCubicHemisphere && asmtQuatDot(blended, origQ[k]) < 0 {
			blended = asmtQuat{-blended.X, -blended.Y, -blended.Z, -blended.W}
		}
		deg := asmtQuatAngleDeg(origQ[k], blended)
		if deg > maxRotDeg {
			maxRotDeg = deg
		}
		out[k*4+0] = asmtCleanZero(float32(blended.X))
		out[k*4+1] = asmtCleanZero(float32(blended.Y))
		out[k*4+2] = asmtCleanZero(float32(blended.Z))
		out[k*4+3] = asmtCleanZero(float32(blended.W))
	}

	// Unwrap consecutive smoothed keyframes so slerp playback never takes the long arc.
	// Skip index n-1 when LockEnds is true so endpoints remain bit-for-bit unmodified.
	if !preserveCubicHemisphere {
		limit := n
		if cfg.lockEnds {
			limit = n - 1
		}
		for k := 1; k < limit; k++ {
			dot := out[(k-1)*4+0]*out[k*4+0] +
				out[(k-1)*4+1]*out[k*4+1] +
				out[(k-1)*4+2]*out[k*4+2] +
				out[(k-1)*4+3]*out[k*4+3]
			if dot < 0 {
				out[k*4+0] = asmtCleanZero(-out[k*4+0])
				out[k*4+1] = asmtCleanZero(-out[k*4+1])
				out[k*4+2] = asmtCleanZero(-out[k*4+2])
				out[k*4+3] = asmtCleanZero(-out[k*4+3])
			}
		}
	}

	return out, asmtChannelStats{
		smoothed:       smoothedKeys > 0,
		keyframes:      smoothedKeys,
		maxRotDegDelta: maxRotDeg,
	}
}

func asmtSampleIndex(i, d, n int, loop bool) int {
	idx := i + d
	if loop {
		idx %= n
		if idx < 0 {
			idx += n
		}
		return idx
	}
	if idx < 0 {
		return 0
	}
	if idx >= n {
		return n - 1
	}
	return idx
}

func asmtReadQuat(v []float32) asmtQuat {
	q := asmtQuat{
		X: float64(v[0]),
		Y: float64(v[1]),
		Z: float64(v[2]),
		W: float64(v[3]),
	}
	return asmtNormalizeQuat(q, asmtQuat{0, 0, 0, 1})
}

func asmtNormalizeQuat(q, fallback asmtQuat) asmtQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return fallback
	}
	inv := 1.0 / n
	return asmtQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func asmtQuatDot(a, b asmtQuat) float64 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W
}

func asmtSlerp(a, b asmtQuat, t float64) asmtQuat {
	dot := asmtQuatDot(a, b)
	if dot < 0 {
		dot = -dot
		b = asmtQuat{-b.X, -b.Y, -b.Z, -b.W}
	}
	if dot > 0.999999 {
		return asmtNormalizeQuat(asmtQuat{
			X: a.X + t*(b.X-a.X),
			Y: a.Y + t*(b.Y-a.Y),
			Z: a.Z + t*(b.Z-a.Z),
			W: a.W + t*(b.W-a.W),
		}, a)
	}
	if dot > 1 {
		dot = 1
	}
	theta := math.Acos(dot)
	sinTheta := math.Sin(theta)
	wa := math.Sin((1.0-t)*theta) / sinTheta
	wb := math.Sin(t*theta) / sinTheta
	return asmtNormalizeQuat(asmtQuat{
		X: wa*a.X + wb*b.X,
		Y: wa*a.Y + wb*b.Y,
		Z: wa*a.Z + wb*b.Z,
		W: wa*a.W + wb*b.W,
	}, a)
}

func asmtQuatAngleDeg(a, b asmtQuat) float64 {
	dot := math.Abs(asmtQuatDot(a, b))
	if dot > 1 {
		dot = 1
	}
	return 2.0 * math.Acos(dot) * (180.0 / math.Pi)
}

func asmtCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func asmtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animsmooth-*.tmp")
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
