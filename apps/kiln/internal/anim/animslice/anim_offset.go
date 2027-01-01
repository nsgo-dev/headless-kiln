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
	aofsDefaultFPS = 30.0
	aofsTimeEps    = 1e-6
)

// AnimOffsetOptions configures OffsetAnimGLB.
type AnimOffsetOptions struct {
	// Clip names a single animation clip to phase-shift; empty processes all clips in the GLB.
	Clip string
	// Name overrides the output clip name (or base name when Count > 1).
	// Only valid when a single clip is targeted.
	Name string
	// Phase is the normalized cyclic phase offset in [0, 1), wrapped modulo 1.
	Phase    float64
	HasPhase bool
	// ShiftSec is the cyclic time offset in seconds, wrapped modulo each clip's duration.
	ShiftSec    float64
	HasShiftSec bool
	// FPS is the uniform output resampling rate in frames per second.
	// Zero preserves keyframe density using max(origKeyframes, 2) evenly-spaced samples.
	FPS float64
	// Count is the number of evenly staggered phase-offset variants to generate (>= 1; 0 defaults to 1).
	// When > 1, variants are named <base>_p1 .. <base>_pN at phases basePhase + i/Count.
	Count int
	// Append keeps original clips and appends the shifted clip(s) instead of replacing in place.
	Append bool
}

// DefaultAnimOffsetOptions returns the default options for OffsetAnimGLB.
func DefaultAnimOffsetOptions() AnimOffsetOptions {
	return AnimOffsetOptions{
		FPS:   aofsDefaultFPS,
		Count: 1,
	}
}

// AnimOffsetClipReport describes the phase-shift outcome for one processed animation clip.
type AnimOffsetClipReport struct {
	Clip             string    `json:"clip"`
	OriginalDuration float64   `json:"originalDuration"`
	Phase            float64   `json:"phase"`
	ShiftSec         float64   `json:"shiftSec"`
	Frames           int       `json:"frames"`
	Channels         int       `json:"channels"`
	OutputClips      []string  `json:"outputClips"`
	AppliedPhases    []float64 `json:"appliedPhases"`
	AppliedShiftsSec []float64 `json:"appliedShiftsSec"`
}

// AnimOffsetReport summarizes the result of OffsetAnimGLB.
type AnimOffsetReport struct {
	Input           string                 `json:"input"`
	Output          string                 `json:"output"`
	FPS             float64                `json:"fps"`
	Count           int                    `json:"count"`
	Append          bool                   `json:"append"`
	TotalAnimations int                    `json:"totalAnimations"`
	ClipsProcessed  int                    `json:"clipsProcessed"`
	Clips           []AnimOffsetClipReport `json:"clips"`
}

// OffsetAnimGLB shifts one or all cyclic animation clips in inPath by a normalized phase or time
// offset with exact periodic wrap-around (t_src = mod(t_dst + shiftSec, dur)), resamples onto a
// uniform frame grid with linear lerp and shortest-path quaternion SLERP + hemisphere continuity,
// guarantees exact loop closure (pose(0) == pose(dur)), and writes the deterministic GLB atomically
// to outPath while preserving all meshes, materials, skins, nodes, and untouched clips.
func OffsetAnimGLB(inPath, outPath string, opts AnimOffsetOptions) (AnimOffsetReport, error) {
	var rep AnimOffsetReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animoffset: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animoffset: output path is required")
	}
	if opts.HasPhase && opts.HasShiftSec {
		return rep, errors.New("animoffset: -phase and -shift-sec are mutually exclusive")
	}
	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return rep, fmt.Errorf("animoffset: phase must be finite, got %v", opts.Phase)
	}
	if math.IsNaN(opts.ShiftSec) || math.IsInf(opts.ShiftSec, 0) {
		return rep, fmt.Errorf("animoffset: shift-sec must be finite, got %v", opts.ShiftSec)
	}
	if math.IsNaN(opts.FPS) || math.IsInf(opts.FPS, 0) || opts.FPS < 0 {
		return rep, fmt.Errorf("animoffset: fps must be finite and >= 0, got %v", opts.FPS)
	}

	count := opts.Count
	if count == 0 {
		count = 1
	}
	if count < 1 {
		return rep, fmt.Errorf("animoffset: count must be >= 1, got %d", opts.Count)
	}

	useShiftSec := opts.HasShiftSec || (!opts.HasPhase && opts.Phase == 0 && opts.ShiftSec != 0)

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animoffset: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animoffset: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animoffset: input GLB contains no animations")
	}

	targetIdx := -1
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		targetIdx = animcore.FindClipIndex(doc, clipName)
		if targetIdx < 0 {
			return rep, diag.Usagef("animoffset: clip %q not found (available: %v)", clipName, animcore.AvailableClipNames(doc))
		}
	}

	targetCount := len(doc.Animations)
	if targetIdx >= 0 {
		targetCount = 1
	}
	customName := strings.TrimSpace(opts.Name)
	if customName != "" && targetCount > 1 {
		return rep, errors.New("animoffset: -name cannot be used when offsetting multiple clips; specify -clip")
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+targetCount*count)
	var appended []animcore.AsliceAnimEntry
	clipReports := make([]AnimOffsetClipReport, 0, targetCount)

	for ai, a := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}
		if opts.Append {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		}

		dur := aofsAnimDuration(a)
		baseName := aofsClipBaseName(a, ai)
		var basePhase float64
		var baseShift float64
		if dur > aofsTimeEps {
			if useShiftSec {
				baseShift = aofsWrapMod(opts.ShiftSec, dur)
				basePhase = aofsWrapMod(baseShift/dur, 1.0)
			} else {
				basePhase = aofsWrapMod(opts.Phase, 1.0)
				baseShift = basePhase * dur
			}
		}

		outNames := make([]string, 0, count)
		appliedPhases := make([]float64, 0, count)
		appliedShifts := make([]float64, 0, count)
		var frames int
		var chCount int

		for vi := range count {
			var phase float64
			var shiftSec float64
			if dur > aofsTimeEps {
				phase = aofsWrapMod(basePhase+float64(vi)/float64(count), 1.0)
				shiftSec = phase * dur
			}

			var outName string
			switch {
			case count > 1:
				prefix := baseName
				if customName != "" {
					prefix = customName
				}
				outName = fmt.Sprintf("%s_p%d", prefix, vi+1)
			case customName != "":
				outName = customName
			case opts.Append:
				outName = baseName + "_offset"
			default:
				outName = a.Name
			}

			shifted, nFrames := aofsShiftAnimation(a, outName, dur, shiftSec, opts.FPS)
			frames = nFrames
			chCount = len(shifted.Channels)
			c := shifted
			entry := animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, Events: animcore.CevxPhaseEvents(ai, shiftSec, dur), Pointers: animcore.PointerCycleSpans(ai, dur, shiftSec)}
			if opts.Append {
				appended = append(appended, entry)
			} else {
				entries = append(entries, entry)
			}

			displayOut := outName
			if displayOut == "" {
				displayOut = baseName
			}
			outNames = append(outNames, displayOut)
			appliedPhases = append(appliedPhases, animcore.R6(phase))
			appliedShifts = append(appliedShifts, animcore.R6(shiftSec))
		}

		clipReports = append(clipReports, AnimOffsetClipReport{
			Clip:             baseName,
			OriginalDuration: animcore.R6(dur),
			Phase:            animcore.R6(basePhase),
			ShiftSec:         animcore.R6(baseShift),
			Frames:           frames,
			Channels:         chCount,
			OutputClips:      outNames,
			AppliedPhases:    appliedPhases,
			AppliedShiftsSec: appliedShifts,
		})
	}

	if opts.Append {
		entries = append(entries, appended...)
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animoffset: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animoffset: verify output glb: %w", err)
	}
	if err := aofsWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animoffset: write %q: %w", outPath, err)
	}

	rep = AnimOffsetReport{
		Input:           inPath,
		Output:          outPath,
		FPS:             animcore.R6(opts.FPS),
		Count:           count,
		Append:          opts.Append,
		TotalAnimations: len(outDoc.Animations),
		ClipsProcessed:  len(clipReports),
		Clips:           clipReports,
	}
	return rep, nil
}

// aofsShiftAnimation resamples every channel of src onto a uniform cyclic frame grid shifted by
// shiftSec with exact periodic wrap-around (t_src = mod(t_dst + shiftSec, dur)) and exact loop
// closure (pose(0) == pose(dur)).
func aofsShiftAnimation(src gltf.Animation, name string, dur, shiftSec, fps float64) (animcore.AsliceClip, int) {
	var frames int
	if dur <= aofsTimeEps {
		frames = 1
	} else if fps > 0 {
		intervals := max(int(math.Round(dur*fps)), 1)
		frames = intervals + 1
	} else {
		frames = max(aofsMaxChannelKeyframes(src), 2)
	}

	times := make([]float32, frames)
	if frames > 1 {
		intervals := float64(frames - 1)
		for k := range frames {
			times[k] = aofsCleanZero(float32(dur * float64(k) / intervals))
		}
	}

	channels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		stride := ch.Stride
		interp := "LINEAR"
		if ch.Interpolation == gltf.InterpolationStep {
			interp = "STEP"
		}

		vals := make([]float32, frames*stride)
		if frames == 1 {
			v0 := aofsCleanSlice(animcore.SampleOrigChannelFlat(ch, ch.Times[0]))
			copy(vals[:stride], v0)
		} else {
			intervals := frames - 1
			for k := range intervals {
				tDst := dur * float64(k) / float64(intervals)
				tSrc := aofsWrapMod(tDst+shiftSec, dur)
				v := aofsCleanSlice(animcore.SampleOrigChannelFlat(ch, float32(tSrc)))
				copy(vals[k*stride:(k+1)*stride], v)
			}
			// Exact loop closure: final frame at t = dur matches t = 0 verbatim.
			copy(vals[intervals*stride:(intervals+1)*stride], vals[:stride])
		}

		if ch.Path == gltf.PathRotation {
			aofsUnwrapQuats(vals)
		}

		channels = append(channels, animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         slices.Clone(times),
			Values:        vals,
			Stride:        stride,
		})
	}

	return animcore.AsliceClip{
		Name:     name,
		Channels: channels,
	}, frames
}

func aofsWrapMod(x, period float64) float64 {
	if period <= 0 {
		return 0
	}
	m := math.Mod(x, period)
	if m < 0 {
		m += period
	}
	if m >= period || math.Abs(m-period) <= aofsTimeEps {
		return 0
	}
	return m
}

func aofsAnimDuration(a gltf.Animation) float64 {
	var dur float64
	for _, ch := range a.Channels {
		for _, t := range ch.Times {
			if float64(t) > dur {
				dur = float64(t)
			}
		}
	}
	return dur
}

func aofsMaxChannelKeyframes(a gltf.Animation) int {
	n := 0
	for _, ch := range a.Channels {
		if len(ch.Times) > n {
			n = len(ch.Times)
		}
	}
	return n
}

func aofsClipBaseName(a gltf.Animation, idx int) string {
	if a.Name != "" {
		return a.Name
	}
	return fmt.Sprintf("anim_%d", idx)
}

func aofsUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = aofsCleanZero(-vals[i])
			vals[i+1] = aofsCleanZero(-vals[i+1])
			vals[i+2] = aofsCleanZero(-vals[i+2])
			vals[i+3] = aofsCleanZero(-vals[i+3])
		}
	}
}

func aofsCleanSlice(src []float32) []float32 {
	out := slices.Clone(src)
	for i, v := range out {
		out[i] = aofsCleanZero(v)
	}
	return out
}

func aofsCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func aofsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animoffset-*.tmp")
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
