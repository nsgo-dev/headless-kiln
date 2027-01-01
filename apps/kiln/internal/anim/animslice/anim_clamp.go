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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	aclpQuatNormEps = 1e-12
	aclpAngleEps    = 1e-9
	aclpRadToDeg    = 180.0 / math.Pi
	aclpDegToRad    = math.Pi / 180.0
)

// AnimClampOptions configures ClampAnimGLB, which bakes translation, rotation-angle,
// scale, and morph-weight limits directly into glTF/GLB animation tracks.
type AnimClampOptions struct {
	// Clip names a single animation clip to clamp; empty processes all clips in the GLB.
	Clip string
	// Mask is an optional comma-separated list of joint globs (animcore.MatchJoint) filtering target node names.
	Mask string

	// Per-axis translation bounds. Each bound is applied when its corresponding Use* flag is true.
	MinX    float64
	UseMinX bool
	MaxX    float64
	UseMaxX bool
	MinY    float64
	UseMinY bool
	MaxY    float64
	UseMaxY bool
	MinZ    float64
	UseMinZ bool
	MaxZ    float64
	UseMaxZ bool

	// MaxRotDeg clamps quaternion rotation angle from identity (2*acos(|w|)) to at most MaxRotDeg degrees.
	// Enabled when UseMaxRot is true or MaxRotDeg != 0; must be finite and > 0 when enabled.
	MaxRotDeg float64
	UseMaxRot bool

	// MinScale and MaxScale clamp scale track components.
	// Enabled when UseMinScale/UseMaxScale is true or the value is non-zero; must be finite and > 0 when enabled.
	MinScale    float64
	UseMinScale bool
	MaxScale    float64
	UseMaxScale bool

	// ClampWeights clamps morph target weights to [0, 1].
	ClampWeights bool
}

// AnimClampReport summarizes the outcome of ClampAnimGLB.
type AnimClampReport struct {
	Input               string  `json:"input"`
	Output              string  `json:"output"`
	TotalAnimations     int     `json:"totalAnimations"`
	ClipsProcessed      int     `json:"clipsProcessed"`
	ChannelsInspected   int     `json:"channelsInspected"`
	KeyframesClamped    int     `json:"keyframesClamped"`
	TranslationsClamped int     `json:"translationsClamped"`
	RotationsClamped    int     `json:"rotationsClamped"`
	ScalesClamped       int     `json:"scalesClamped"`
	WeightsClamped      int     `json:"weightsClamped"`
	MaxCorrection       float64 `json:"maxCorrection"`
}

type aclpConfig struct {
	maskTokens   []string
	minPos       [3]float64
	useMinPos    [3]bool
	maxPos       [3]float64
	useMaxPos    [3]bool
	hasPosClamp  bool
	maxRotDeg    float64
	maxRotRad    float64
	useMaxRot    bool
	minScale     float64
	useMinScale  bool
	maxScale     float64
	useMaxScale  bool
	clampWeights bool
}

type aclpChannelStats struct {
	clamped             bool
	keyframesClamped    int
	translationsClamped int
	rotationsClamped    int
	scalesClamped       int
	weightsClamped      int
	maxCorrection       float64
}

// ClampAnimGLB clamps translation, rotation-angle, scale, and morph-weight keyframes in
// one or all animation clips of inPath within configured limits and writes the resulting
// deterministic GLB atomically to outPath. All meshes, materials, skins, nodes, and
// untouched clips are preserved.
func ClampAnimGLB(inPath, outPath string, opts AnimClampOptions) (AnimClampReport, error) {
	var rep AnimClampReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animclamp: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animclamp: output path is required")
	}

	cfg, err := aclpResolveConfig(opts)
	if err != nil {
		return rep, err
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animclamp: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animclamp: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animclamp: input GLB contains no animations")
	}

	targetIdx := -1
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		targetIdx = animcore.FindClipIndex(doc, clipName)
		if targetIdx < 0 {
			return rep, diag.Usagef("animclamp: clip %q not found (available: %v)", clipName, animcore.AvailableClipNames(doc))
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	var (
		clipsProcessed      int
		channelsInspected   int
		keyframesClamped    int
		translationsClamped int
		rotationsClamped    int
		scalesClamped       int
		weightsClamped      int
		maxCorrection       float64
	)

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

			if !aclpNodeMatchesMask(doc, ch.TargetNode, cfg.maskTokens) {
				outChannels = append(outChannels, aclpPassthroughChannel(ch))
				continue
			}

			channelsInspected++
			outCh, st := aclpClampChannel(ch, cfg)
			outChannels = append(outChannels, outCh)
			if st.clamped {
				clipModified = true
				keyframesClamped += st.keyframesClamped
				translationsClamped += st.translationsClamped
				rotationsClamped += st.rotationsClamped
				scalesClamped += st.scalesClamped
				weightsClamped += st.weightsClamped
				if st.maxCorrection > maxCorrection {
					maxCorrection = st.maxCorrection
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

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animclamp: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animclamp: verify output glb: %w", err)
	}
	if err := aclpWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animclamp: write %q: %w", outPath, err)
	}

	rep = AnimClampReport{
		Input:               inPath,
		Output:              outPath,
		TotalAnimations:     len(outDoc.Animations),
		ClipsProcessed:      clipsProcessed,
		ChannelsInspected:   channelsInspected,
		KeyframesClamped:    keyframesClamped,
		TranslationsClamped: translationsClamped,
		RotationsClamped:    rotationsClamped,
		ScalesClamped:       scalesClamped,
		WeightsClamped:      weightsClamped,
		MaxCorrection:       animcore.R6(maxCorrection),
	}
	return rep, nil
}

func aclpResolveConfig(opts AnimClampOptions) (aclpConfig, error) {
	cfg := aclpConfig{
		maskTokens:   aclpParseMask(opts.Mask),
		minPos:       [3]float64{opts.MinX, opts.MinY, opts.MinZ},
		useMinPos:    [3]bool{opts.UseMinX, opts.UseMinY, opts.UseMinZ},
		maxPos:       [3]float64{opts.MaxX, opts.MaxY, opts.MaxZ},
		useMaxPos:    [3]bool{opts.UseMaxX, opts.UseMaxY, opts.UseMaxZ},
		clampWeights: opts.ClampWeights,
	}

	axisNames := [3]string{"x", "y", "z"}
	for i := range 3 {
		if cfg.useMinPos[i] {
			if math.IsNaN(cfg.minPos[i]) || math.IsInf(cfg.minPos[i], 0) {
				return aclpConfig{}, fmt.Errorf("animclamp: min-%s must be finite, got %v", axisNames[i], cfg.minPos[i])
			}
			cfg.hasPosClamp = true
		}
		if cfg.useMaxPos[i] {
			if math.IsNaN(cfg.maxPos[i]) || math.IsInf(cfg.maxPos[i], 0) {
				return aclpConfig{}, fmt.Errorf("animclamp: max-%s must be finite, got %v", axisNames[i], cfg.maxPos[i])
			}
			cfg.hasPosClamp = true
		}
		if cfg.useMinPos[i] && cfg.useMaxPos[i] && cfg.minPos[i] > cfg.maxPos[i] {
			return aclpConfig{}, fmt.Errorf("animclamp: min-%s (%v) must be <= max-%s (%v)", axisNames[i], cfg.minPos[i], axisNames[i], cfg.maxPos[i])
		}
	}

	if opts.UseMaxRot || opts.MaxRotDeg != 0 {
		if math.IsNaN(opts.MaxRotDeg) || math.IsInf(opts.MaxRotDeg, 0) || opts.MaxRotDeg <= 0 {
			return aclpConfig{}, fmt.Errorf("animclamp: max-rot must be finite and > 0, got %v", opts.MaxRotDeg)
		}
		cfg.useMaxRot = true
		cfg.maxRotDeg = opts.MaxRotDeg
		cfg.maxRotRad = opts.MaxRotDeg * aclpDegToRad
	}

	if opts.UseMinScale || opts.MinScale != 0 {
		if math.IsNaN(opts.MinScale) || math.IsInf(opts.MinScale, 0) || opts.MinScale <= 0 {
			return aclpConfig{}, fmt.Errorf("animclamp: min-scale must be finite and > 0, got %v", opts.MinScale)
		}
		cfg.useMinScale = true
		cfg.minScale = opts.MinScale
	}
	if opts.UseMaxScale || opts.MaxScale != 0 {
		if math.IsNaN(opts.MaxScale) || math.IsInf(opts.MaxScale, 0) || opts.MaxScale <= 0 {
			return aclpConfig{}, fmt.Errorf("animclamp: max-scale must be finite and > 0, got %v", opts.MaxScale)
		}
		cfg.useMaxScale = true
		cfg.maxScale = opts.MaxScale
	}
	if cfg.useMinScale && cfg.useMaxScale && cfg.minScale > cfg.maxScale {
		return aclpConfig{}, fmt.Errorf("animclamp: min-scale (%v) must be <= max-scale (%v)", cfg.minScale, cfg.maxScale)
	}

	if !cfg.hasPosClamp && !cfg.useMaxRot && !cfg.useMinScale && !cfg.useMaxScale && !cfg.clampWeights {
		return aclpConfig{}, errors.New("animclamp: at least one clamp limit must be specified")
	}
	return cfg, nil
}

func aclpParseMask(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(trimmed, ",") {
		tok := strings.ToLower(strings.TrimSpace(part))
		if tok != "" {
			out = append(out, tok)
		}
	}
	return out
}

func aclpNodeMatchesMask(doc *gltf.Document, nodeIdx int, tokens []string) bool {
	if len(tokens) == 0 {
		return true
	}
	if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
		return false
	}
	return animcore.MatchAnyJoint(tokens, doc.Nodes[nodeIdx].Name)
}

func aclpInterpString(interp gltf.Interpolation) string {
	switch interp {
	case gltf.InterpolationCubicSpline:
		return "CUBICSPLINE"
	case gltf.InterpolationStep:
		return "STEP"
	default:
		return "LINEAR"
	}
}

func aclpPassthroughChannel(ch gltf.AnimationChannel) animcore.AsliceChannel {
	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: aclpInterpString(ch.Interpolation),
		Times:         slices.Clone(ch.Times),
		Values:        slices.Clone(ch.Values),
		Stride:        ch.Stride,
	}
}

func aclpChannelNeedsClamp(path gltf.TargetPath, cfg aclpConfig) bool {
	switch path {
	case gltf.PathTranslation:
		return cfg.hasPosClamp
	case gltf.PathRotation:
		return cfg.useMaxRot
	case gltf.PathScale:
		return cfg.useMinScale || cfg.useMaxScale
	case gltf.PathWeights:
		return cfg.clampWeights
	default:
		return false
	}
}

func aclpClampChannel(ch gltf.AnimationChannel, cfg aclpConfig) (animcore.AsliceChannel, aclpChannelStats) {
	if !aclpChannelNeedsClamp(ch.Path, cfg) {
		return aclpPassthroughChannel(ch), aclpChannelStats{}
	}

	n := len(ch.Times)
	stride := ch.Stride
	times := slices.Clone(ch.Times)
	isCubic := ch.Interpolation == gltf.InterpolationCubicSpline

	if isCubic {
		if len(ch.Values) == 3*stride*n {
			origVals := make([]float32, n*stride)
			for k := range n {
				srcOff := (3*k + 1) * stride
				copy(origVals[k*stride:(k+1)*stride], ch.Values[srcOff:srcOff+stride])
			}
			clampedVals, st := aclpClampValues(ch.Path, origVals, n, stride, cfg, true)
			if !st.clamped {
				return aclpPassthroughChannel(ch), st
			}
			outVals := slices.Clone(ch.Values)
			for k := range n {
				dstOff := (3*k + 1) * stride
				copy(outVals[dstOff:dstOff+stride], clampedVals[k*stride:(k+1)*stride])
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
		flat := make([]float32, 0, n*stride)
		for _, t := range times {
			flat = append(flat, animcore.SampleOrigChannelFlat(ch, t)...)
		}
		clampedVals, st := aclpClampValues(ch.Path, flat, n, stride, cfg, false)
		return animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: "LINEAR",
			Times:         times,
			Values:        clampedVals,
			Stride:        stride,
		}, st
	}

	if len(ch.Values) < n*stride {
		return aclpPassthroughChannel(ch), aclpChannelStats{}
	}

	origVals := slices.Clone(ch.Values[:n*stride])
	clampedVals, st := aclpClampValues(ch.Path, origVals, n, stride, cfg, false)
	if !st.clamped {
		return aclpPassthroughChannel(ch), st
	}
	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: aclpInterpString(ch.Interpolation),
		Times:         times,
		Values:        clampedVals,
		Stride:        stride,
	}, st
}

func aclpClampValues(path gltf.TargetPath, vals []float32, n, stride int, cfg aclpConfig, preserveHemisphere bool) ([]float32, aclpChannelStats) {
	switch path {
	case gltf.PathTranslation:
		if stride >= 3 {
			return aclpClampTranslation(vals, n, stride, cfg)
		}
	case gltf.PathRotation:
		if stride == 4 {
			return aclpClampRotation(vals, n, cfg, preserveHemisphere)
		}
	case gltf.PathScale:
		if stride >= 3 {
			return aclpClampScale(vals, n, stride, cfg)
		}
	case gltf.PathWeights:
		return aclpClampWeights(vals, n, stride)
	}
	return vals, aclpChannelStats{}
}

func aclpClampTranslation(vals []float32, n, stride int, cfg aclpConfig) ([]float32, aclpChannelStats) {
	out := slices.Clone(vals)
	var st aclpChannelStats

	for k := range n {
		off := k * stride
		var d2 float64
		changed := false
		for c := range 3 {
			orig := float64(out[off+c])
			clamped := orig
			if cfg.useMinPos[c] && clamped < cfg.minPos[c] {
				clamped = cfg.minPos[c]
			}
			if cfg.useMaxPos[c] && clamped > cfg.maxPos[c] {
				clamped = cfg.maxPos[c]
			}
			if clamped != orig {
				diff := clamped - orig
				d2 += diff * diff
				out[off+c] = aclpCleanZero(float32(clamped))
				changed = true
			}
		}
		if changed {
			st.clamped = true
			st.keyframesClamped++
			st.translationsClamped++
			dist := math.Sqrt(d2)
			if dist > st.maxCorrection {
				st.maxCorrection = dist
			}
		}
	}
	return out, st
}

func aclpClampRotation(vals []float32, n int, cfg aclpConfig, preserveHemisphere bool) ([]float32, aclpChannelStats) {
	out := slices.Clone(vals)
	var st aclpChannelStats

	for k := range n {
		off := k * 4
		x := float64(out[off+0])
		y := float64(out[off+1])
		z := float64(out[off+2])
		w := float64(out[off+3])

		norm := math.Sqrt(x*x + y*y + z*z + w*w)
		if norm < aclpQuatNormEps {
			x, y, z, w = 0, 0, 0, 1
		} else {
			inv := 1.0 / norm
			x *= inv
			y *= inv
			z *= inv
			w *= inv
		}

		sign := 1.0
		aw := w
		if aw < 0 {
			sign = -1.0
			aw = -aw
		}
		if aw > 1.0 {
			aw = 1.0
		}

		angle := 2.0 * math.Acos(aw)
		if angle > cfg.maxRotRad+aclpAngleEps {
			vLen := math.Sqrt(x*x + y*y + z*z)
			var nx, ny, nz, nw float64
			if vLen < aclpQuatNormEps {
				nx, ny, nz, nw = 0, 0, 0, sign
			} else {
				half := cfg.maxRotRad * 0.5
				scale := math.Sin(half) / vLen
				nx = x * scale
				ny = y * scale
				nz = z * scale
				nw = sign * math.Cos(half)
				// Renormalize to guard against floating-point drift.
				nn := math.Sqrt(nx*nx + ny*ny + nz*nz + nw*nw)
				if nn > aclpQuatNormEps {
					inv := 1.0 / nn
					nx *= inv
					ny *= inv
					nz *= inv
					nw *= inv
				}
			}

			out[off+0] = aclpCleanZero(float32(nx))
			out[off+1] = aclpCleanZero(float32(ny))
			out[off+2] = aclpCleanZero(float32(nz))
			out[off+3] = aclpCleanZero(float32(nw))

			st.clamped = true
			st.keyframesClamped++
			st.rotationsClamped++
			corrDeg := (angle - cfg.maxRotRad) * aclpRadToDeg
			if corrDeg > st.maxCorrection {
				st.maxCorrection = corrDeg
			}
		}
	}

	if st.clamped && !preserveHemisphere {
		aclpUnwrapQuats(out)
	}
	return out, st
}

func aclpClampScale(vals []float32, n, stride int, cfg aclpConfig) ([]float32, aclpChannelStats) {
	out := slices.Clone(vals)
	var st aclpChannelStats

	for k := range n {
		off := k * stride
		changed := false
		maxDelta := 0.0
		for c := range 3 {
			orig := float64(out[off+c])
			clamped := orig
			if cfg.useMinScale && clamped < cfg.minScale {
				clamped = cfg.minScale
			}
			if cfg.useMaxScale && clamped > cfg.maxScale {
				clamped = cfg.maxScale
			}
			if clamped != orig {
				delta := math.Abs(clamped - orig)
				if delta > maxDelta {
					maxDelta = delta
				}
				out[off+c] = aclpCleanZero(float32(clamped))
				changed = true
			}
		}
		if changed {
			st.clamped = true
			st.keyframesClamped++
			st.scalesClamped++
			if maxDelta > st.maxCorrection {
				st.maxCorrection = maxDelta
			}
		}
	}
	return out, st
}

func aclpClampWeights(vals []float32, n, stride int) ([]float32, aclpChannelStats) {
	out := slices.Clone(vals)
	var st aclpChannelStats

	for k := range n {
		off := k * stride
		changed := false
		maxDelta := 0.0
		for c := range stride {
			orig := float64(out[off+c])
			clamped := orig
			if clamped < 0.0 {
				clamped = 0.0
			} else if clamped > 1.0 {
				clamped = 1.0
			}
			if clamped != orig {
				delta := math.Abs(clamped - orig)
				if delta > maxDelta {
					maxDelta = delta
				}
				out[off+c] = aclpCleanZero(float32(clamped))
				changed = true
			}
		}
		if changed {
			st.clamped = true
			st.keyframesClamped++
			st.weightsClamped++
			if maxDelta > st.maxCorrection {
				st.maxCorrection = maxDelta
			}
		}
	}
	return out, st
}

func aclpUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = aclpCleanZero(-vals[i])
			vals[i+1] = aclpCleanZero(-vals[i+1])
			vals[i+2] = aclpCleanZero(-vals[i+2])
			vals[i+3] = aclpCleanZero(-vals[i+3])
		}
	}
}

func aclpCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func aclpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animclamp-*.tmp")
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
