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
)

const (
	asnpDefaultFPS  = 30.0
	asnpMinFPS      = 1.0
	asnpMaxFPS      = 240.0
	asnpDefaultStep = 1
	asnpMinStep     = 1
	asnpMaxStep     = 12
	asnpDefaultMode = "nearest"
	asnpTimeEps     = 1e-6
	asnpGridEps     = 1e-6
)

// AnimSnapOptions configures SnapAnimGLB, the Dope Sheet / Graph Editor frame-grid
// keyframe snapper and stepped-animation stylizer.
type AnimSnapOptions struct {
	// Clip names a single animation clip to snap; empty snaps all clips in the GLB.
	Clip string
	// FPS is the target frame-grid rate in Hz within [1, 240] (0 defaults to 30.0).
	FPS float64
	// Step snaps keyframes to every N-th frame within [1, 12] (0 defaults to 1: 1=on 1s, 2=on 2s, 3=on 3s).
	Step int
	// Mode selects timestamp rounding: "nearest" (default), "floor", or "ceil".
	Mode string
	// Stepped switches snapped sampler interpolation to glTF STEP (constant hold).
	Stepped bool
	// Dedup collapses keyframes that land on the same snapped timestamp so timestamps stay strictly increasing.
	// When DedupExplicit is false, Dedup defaults to true.
	Dedup         bool
	DedupExplicit bool
	// Channels is a comma-separated subset of "translation", "rotation", "scale", "weights", or "all" (default).
	Channels string
}

// DefaultAnimSnapOptions returns the default options for SnapAnimGLB.
func DefaultAnimSnapOptions() AnimSnapOptions {
	return AnimSnapOptions{
		FPS:           asnpDefaultFPS,
		Step:          asnpDefaultStep,
		Mode:          asnpDefaultMode,
		Dedup:         true,
		DedupExplicit: true,
		Channels:      "all",
	}
}

// AnimSnapReport summarizes the outcome of SnapAnimGLB.
type AnimSnapReport struct {
	Input             string  `json:"input"`
	Output            string  `json:"output"`
	ClipsProcessed    int     `json:"clipsProcessed"`
	ChannelsSnapped   int     `json:"channelsSnapped"`
	KeyframesBefore   int     `json:"keyframesBefore"`
	KeyframesAfter    int     `json:"keyframesAfter"`
	DuplicatesRemoved int     `json:"duplicatesRemoved"`
	MaxTimeShiftMs    float64 `json:"maxTimeShiftMs"`
	FPS               float64 `json:"fps"`
	Step              int     `json:"step"`
	Stepped           bool    `json:"stepped"`
	Mode              string  `json:"mode"`
	Dedup             bool    `json:"dedup"`
}

// SnapAnimGLB snaps animation keyframe timestamps in inPath onto a uniform frame grid
// (FPS / Step), optionally deduplicates collapsed timestamps and switches samplers to
// glTF STEP interpolation, and writes the deterministic GLB atomically to outPath.
// All meshes, materials, skins, nodes, and untouched clips are preserved.
func SnapAnimGLB(inPath, outPath string, opts AnimSnapOptions) (AnimSnapReport, error) {
	var rep AnimSnapReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animsnap: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animsnap: output path is required")
	}

	fps := opts.FPS
	if fps == 0 {
		fps = asnpDefaultFPS
	}
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps < asnpMinFPS || fps > asnpMaxFPS {
		return rep, fmt.Errorf("animsnap: fps must be in [%g, %g], got %v", asnpMinFPS, asnpMaxFPS, opts.FPS)
	}

	step := opts.Step
	if step == 0 {
		step = asnpDefaultStep
	}
	if step < asnpMinStep || step > asnpMaxStep {
		return rep, fmt.Errorf("animsnap: step must be in [%d, %d], got %d", asnpMinStep, asnpMaxStep, opts.Step)
	}

	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = asnpDefaultMode
	}
	switch mode {
	case "nearest", "floor", "ceil":
	default:
		return rep, fmt.Errorf("animsnap: invalid mode %q (want nearest, floor, or ceil)", opts.Mode)
	}

	useDedup := opts.Dedup
	if !opts.DedupExplicit && !opts.Dedup {
		useDedup = true
	}

	chanSet, err := asnpParseChannels(opts.Channels)
	if err != nil {
		return rep, err
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animsnap: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animsnap: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animsnap: input GLB contains no animations")
	}

	targetIdx := -1
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		targetIdx = animcore.FindClipIndex(doc, clipName)
		if targetIdx < 0 {
			return rep, diag.Usagef("animsnap: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
	}

	gridStep := float64(step) / fps
	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))

	var (
		clipsProcessed    int
		channelsSnapped   int
		keyframesBefore   int
		keyframesAfter    int
		duplicatesRemoved int
		maxTimeShiftMs    float64
	)

	for ai, srcAnim := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		extracted := animslice.AsliceExtractClip(srcAnim)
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

			channelsSnapped++
			snappedTimes, snappedVals, dups, shiftMs := asnpSnapChannel(ch, gridStep, mode, useDedup)
			keyframesAfter += len(snappedTimes)
			duplicatesRemoved += dups
			if shiftMs > maxTimeShiftMs {
				maxTimeShiftMs = shiftMs
			}

			interp := ch.Interpolation
			if opts.Stepped {
				interp = "STEP"
			}

			outChannels = append(outChannels, animcore.AsliceChannel{
				Node:          ch.Node,
				Path:          ch.Path,
				Interpolation: interp,
				Times:         snappedTimes,
				Values:        snappedVals,
				Stride:        ch.Stride,
			})
		}

		c := animcore.AsliceClip{
			Name:     extracted.Name,
			Channels: outChannels,
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animsnap: repack glb: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animsnap: verify output glb: %w", err)
	}
	if err := asnpWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animsnap: write %q: %w", outPath, err)
	}

	rep = AnimSnapReport{
		Input:             inPath,
		Output:            outPath,
		ClipsProcessed:    clipsProcessed,
		ChannelsSnapped:   channelsSnapped,
		KeyframesBefore:   keyframesBefore,
		KeyframesAfter:    keyframesAfter,
		DuplicatesRemoved: duplicatesRemoved,
		MaxTimeShiftMs:    animcore.R6(maxTimeShiftMs),
		FPS:               animcore.R6(fps),
		Step:              step,
		Stepped:           opts.Stepped,
		Mode:              mode,
		Dedup:             useDedup,
	}
	return rep, nil
}

func asnpParseChannels(raw string) (map[string]bool, error) {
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
			return nil, diag.Usagef("-channels: invalid channel %q (want all, translation, rotation, scale, or weights)", tok)
		}
	}
	if len(out) == 0 {
		return nil, diag.Usagef("-channels must not be empty")
	}
	return out, nil
}

func asnpSnapTime(t, gridStep float64, mode string) float64 {
	units := t / gridStep
	var snappedUnits float64
	switch mode {
	case "floor":
		snappedUnits = math.Floor(units + asnpGridEps)
	case "ceil":
		snappedUnits = math.Ceil(units - asnpGridEps)
	default: // nearest
		snappedUnits = math.Round(units)
	}
	snapped := snappedUnits * gridStep
	if snapped < 0 {
		snapped = 0
	}
	return snapped
}

func asnpSnapChannel(ch animcore.AsliceChannel, gridStep float64, mode string, dedup bool) ([]float32, []float32, int, float64) {
	n := len(ch.Times)
	stride := ch.Stride
	if n == 0 || stride <= 0 {
		return nil, nil, 0, 0
	}

	outTimes := make([]float32, 0, n)
	outVals := make([]float32, 0, n*stride)
	dups := 0
	var maxShiftMs float64

	for k := range n {
		origT := float64(ch.Times[k])
		snappedT := asnpSnapTime(origT, gridStep, mode)
		shiftMs := math.Abs(snappedT-origT) * 1000.0
		if shiftMs > maxShiftMs {
			maxShiftMs = shiftMs
		}

		t32 := asnpCleanZero(float32(snappedT))
		val := asnpCleanSlice(ch.Values[k*stride : (k+1)*stride])
		if ch.Path == "rotation" && len(val) == 4 {
			asnpNormalizeQuat(val)
		}

		if len(outTimes) > 0 && (t32 <= outTimes[len(outTimes)-1] || math.Abs(float64(t32)-float64(outTimes[len(outTimes)-1])) <= asnpTimeEps) {
			if dedup {
				// Collapse onto the existing snapped timestamp, keeping the latest pose.
				copy(outVals[(len(outTimes)-1)*stride:len(outTimes)*stride], val)
				dups++
				continue
			}
			if t32 <= outTimes[len(outTimes)-1] {
				// Preserve keyframe count while keeping glTF 2.0 strictly-increasing input timestamps.
				t32 = math.Nextafter32(outTimes[len(outTimes)-1], float32(math.Inf(1)))
			}
		}

		outTimes = append(outTimes, t32)
		outVals = append(outVals, val...)
	}

	if ch.Path == "rotation" {
		asnpUnwrapQuats(outVals)
	}
	return outTimes, outVals, dups, maxShiftMs
}

func asnpNormalizeQuat(q []float32) {
	x, y, z, w := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	if n < 1e-12 {
		q[0], q[1], q[2], q[3] = 0, 0, 0, 1
		return
	}
	inv := 1.0 / n
	q[0] = asnpCleanZero(float32(x * inv))
	q[1] = asnpCleanZero(float32(y * inv))
	q[2] = asnpCleanZero(float32(z * inv))
	q[3] = asnpCleanZero(float32(w * inv))
}

func asnpUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = asnpCleanZero(-vals[i])
			vals[i+1] = asnpCleanZero(-vals[i+1])
			vals[i+2] = asnpCleanZero(-vals[i+2])
			vals[i+3] = asnpCleanZero(-vals[i+3])
		}
	}
}

func asnpCleanSlice(src []float32) []float32 {
	out := slices.Clone(src)
	for i, v := range out {
		out[i] = asnpCleanZero(v)
	}
	return out
}

func asnpCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func asnpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animsnap-*.tmp")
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
