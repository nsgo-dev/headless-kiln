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

const aphsDefaultFPS = 30.0

// AnimPhaseOptions configures ShiftAnimPhaseGLB, the cyclic phase shifter and
// staggered-crowd variant generator for looping glTF animation clips.
type AnimPhaseOptions struct {
	// Clip names the target animation clip in the GLB; when empty, the first clip is selected.
	Clip string
	// Phase is the normalized cyclic shift in [0, 1) (wrapped modulo 1), e.g. 0.25 shifts
	// the loop by 25% of its duration. Mutually exclusive with non-zero ShiftSec.
	Phase float64
	// ShiftSec is the cyclic shift in seconds (wrapped modulo clip duration).
	// Mutually exclusive with non-zero Phase.
	ShiftSec float64
	// Variants, when >= 2, appends N evenly phase-staggered clips at phases
	// 0, 1/N, 2/N, ..., (N-1)/N named <clip>_p0, <clip>_p1, ... without modifying the original clip.
	Variants int
	// FPS is the uniform resampling rate in frames per second for cyclic evaluation (0 defaults to 30.0).
	FPS float64
}

// AnimPhaseReport summarizes the result of ShiftAnimPhaseGLB.
type AnimPhaseReport struct {
	Input           string   `json:"input"`
	Output          string   `json:"output"`
	Clip            string   `json:"clip"`
	Duration        float64  `json:"duration"`
	Phase           float64  `json:"phase"`
	ShiftSec        float64  `json:"shiftSec"`
	VariantsCreated int      `json:"variantsCreated"`
	CreatedClips    []string `json:"createdClips"`
	TotalAnimations int      `json:"totalAnimations"`
}

// ShiftAnimPhaseGLB cyclically shifts a looping animation clip in a binary glTF (.glb)
// modulo its duration, or appends N evenly phase-staggered variant clips for crowd variety,
// writing the result atomically to outPath while preserving meshes, skins, materials,
// node hierarchy, and untouched clips.
func ShiftAnimPhaseGLB(inPath, outPath string, opts AnimPhaseOptions) (AnimPhaseReport, error) {
	var rep AnimPhaseReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animphase: input path must not be empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animphase: output path must not be empty")
	}
	if math.IsNaN(opts.Phase) || math.IsInf(opts.Phase, 0) {
		return rep, fmt.Errorf("animphase: phase must be finite, got %v", opts.Phase)
	}
	if math.IsNaN(opts.ShiftSec) || math.IsInf(opts.ShiftSec, 0) {
		return rep, fmt.Errorf("animphase: shift-sec must be finite, got %v", opts.ShiftSec)
	}
	if opts.Phase != 0 && opts.ShiftSec != 0 {
		return rep, errors.New("animphase: phase and shift-sec are mutually exclusive")
	}
	if opts.Variants < 0 || opts.Variants == 1 {
		return rep, fmt.Errorf("animphase: variants must be 0 or >= 2, got %d", opts.Variants)
	}
	if opts.Variants >= 2 && (opts.Phase != 0 || opts.ShiftSec != 0) {
		return rep, errors.New("animphase: variants cannot be combined with non-zero phase or shift-sec")
	}

	fps := opts.FPS
	if fps == 0 {
		fps = aphsDefaultFPS
	}
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
		return rep, fmt.Errorf("animphase: fps must be finite and > 0, got %v", opts.FPS)
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animphase: read input: %w", err)
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animphase: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animphase: input GLB contains no animations")
	}

	targetIdx := 0
	if clipFilter := strings.TrimSpace(opts.Clip); clipFilter != "" {
		targetIdx = animcore.FindAnimationIndex(doc, clipFilter)
		if targetIdx < 0 {
			return rep, fmt.Errorf("animphase: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
	}

	srcAnim := doc.Animations[targetIdx]
	duration := animcore.AsliceAnimDuration(srcAnim)
	if duration <= 0 {
		return rep, fmt.Errorf("animphase: clip %q has zero duration and cannot be phase-shifted", srcAnim.Name)
	}

	var (
		entries         []animcore.AsliceAnimEntry
		normPhase       float64
		normShiftSec    float64
		variantsCreated int
		createdClips    []string
	)

	if opts.Variants >= 2 {
		entries = make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+opts.Variants)
		for ai := range doc.Animations {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		}
		baseName := srcAnim.Name
		if baseName == "" {
			baseName = fmt.Sprintf("clip%d", targetIdx)
		}
		createdClips = make([]string, 0, opts.Variants)
		for i := range opts.Variants {
			p := float64(i) / float64(opts.Variants)
			s := p * duration
			vName := fmt.Sprintf("%s_p%d", baseName, i)
			shifted := aphsShiftClip(srcAnim, vName, duration, s, fps)
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: targetIdx, New: &shifted,
				Events: animcore.CevxPhaseEvents(targetIdx, s, duration), Pointers: animcore.PointerCycleSpans(targetIdx, duration, s)})
			createdClips = append(createdClips, vName)
		}
		variantsCreated = opts.Variants
	} else {
		if opts.ShiftSec != 0 {
			normShiftSec = aphsMod(opts.ShiftSec, duration)
			normPhase = aphsMod(normShiftSec/duration, 1.0)
		} else {
			normPhase = aphsMod(opts.Phase, 1.0)
			normShiftSec = normPhase * duration
		}
		shifted := aphsShiftClip(srcAnim, srcAnim.Name, duration, normShiftSec, fps)
		entries = make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
		for ai := range doc.Animations {
			if ai != targetIdx {
				entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
				continue
			}
			c := shifted
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c,
				Events: animcore.CevxPhaseEvents(ai, normShiftSec, duration), Pointers: animcore.PointerCycleSpans(ai, duration, normShiftSec)})
		}
		createdClips = []string{}
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animphase: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animphase: verify output glb: %w", err)
	}
	if err := aphsWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animphase: write output: %w", err)
	}

	rep = AnimPhaseReport{
		Input:           inPath,
		Output:          outPath,
		Clip:            srcAnim.Name,
		Duration:        animcore.R6(duration),
		Phase:           animcore.R6(normPhase),
		ShiftSec:        animcore.R6(normShiftSec),
		VariantsCreated: variantsCreated,
		CreatedClips:    createdClips,
		TotalAnimations: len(entries),
	}
	return rep, nil
}

func aphsMod(x, m float64) float64 {
	if m <= 0 {
		return 0
	}
	r := math.Mod(x, m)
	if r < 0 {
		r += m
	}
	if r >= m || math.Abs(r-m) < 1e-12 {
		return 0
	}
	return r
}

func aphsShiftClip(src gltf.Animation, name string, duration, shiftSec, fps float64) animcore.AsliceClip {
	steps := max(1, int(math.Round(duration*fps)))
	times := make([]float32, steps+1)
	for k := 0; k <= steps; k++ {
		if k == steps {
			times[k] = aphsCleanZero(float32(duration))
		} else {
			times[k] = aphsCleanZero(float32(float64(k) * duration / float64(steps)))
		}
	}

	outChannels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		stride := ch.Stride
		interp := "LINEAR"
		if ch.Interpolation == gltf.InterpolationStep {
			interp = "STEP"
		}

		vals := make([]float32, (steps+1)*stride)
		for k := range steps {
			t := float64(k) * duration / float64(steps)
			tSrc := aphsMod(t+shiftSec, duration)
			sample := animcore.SampleOrigChannelFlat(ch, float32(tSrc))
			base := k * stride
			for c := 0; c < stride && c < len(sample); c++ {
				vals[base+c] = aphsCleanZero(sample[c])
			}
		}
		// Copy the exact t=0 sample to t=duration so the loop seam is bit-exact.
		copy(vals[steps*stride:(steps+1)*stride], vals[0:stride])

		if ch.Path == gltf.PathRotation {
			aphsUnwrapQuats(vals)
		}

		outChannels = append(outChannels, animcore.AsliceChannel{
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
		Channels: outChannels,
	}
}

func aphsUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = aphsCleanZero(-vals[i])
			vals[i+1] = aphsCleanZero(-vals[i+1])
			vals[i+2] = aphsCleanZero(-vals[i+2])
			vals[i+3] = aphsCleanZero(-vals[i+3])
		}
	}
}

func aphsCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func aphsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animphase-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
