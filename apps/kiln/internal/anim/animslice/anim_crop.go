package animslice

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const acrpTimeEps = 1e-6

// AnimCropOptions configures CropAnimGLB and CropAnimGLBBytes.
type AnimCropOptions struct {
	// Start is the crop window start time in seconds (>= 0).
	Start float64
	// End is the crop window end time in seconds (> Start), or -1 to use each clip's end duration.
	End float64
	// Clip selects a single animation clip by name or 0-based index; empty crops all clips.
	Clip string
	// RebaseZero subtracts Start from all cropped timestamps so the output starts at t = 0.0.
	RebaseZero bool
	// Rename sets a new name for the cropped clip (valid only when targeting a single clip).
	Rename string
	// DropOthers drops all non-targeted animation clips when Clip is specified.
	DropOthers bool
}

// DefaultAnimCropOptions returns the default options for CropAnimGLB.
func DefaultAnimCropOptions() AnimCropOptions {
	return AnimCropOptions{
		Start:      0,
		End:        -1,
		RebaseZero: true,
	}
}

// AnimCropClipReport describes the crop outcome for one animation clip.
type AnimCropClipReport struct {
	Name          string  `json:"name"`
	OrigDuration  float64 `json:"origDuration"`
	NewDuration   float64 `json:"newDuration"`
	OrigKeyframes int     `json:"origKeyframes"`
	NewKeyframes  int     `json:"newKeyframes"`
	Channels      int     `json:"channels"`
}

// AnimCropReport summarizes the result of CropAnimGLB or CropAnimGLBBytes.
type AnimCropReport struct {
	Input        string               `json:"input,omitempty"`
	Output       string               `json:"output,omitempty"`
	InputClips   int                  `json:"inputClips"`
	OutputClips  int                  `json:"outputClips"`
	CroppedClips int                  `json:"croppedClips"`
	Start        float64              `json:"start"`
	End          float64              `json:"end"`
	RebaseZero   bool                 `json:"rebaseZero"`
	Clips        []AnimCropClipReport `json:"clips"`
}

// CropAnimGLB reads a binary glTF (.glb) from inPath, crops one or all animation clips to
// [opts.Start, opts.End] with exact linear/SLERP/STEP boundary keyframe sampling, and writes
// the deterministic output GLB atomically to outPath.
func CropAnimGLB(inPath, outPath string, opts AnimCropOptions) (AnimCropReport, error) {
	var rep AnimCropReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animcrop: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animcrop: output path is required")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animcrop: read %q: %w", inPath, err)
	}

	outGLB, rep, err := CropAnimGLBBytes(glb, opts)
	if err != nil {
		return rep, err
	}

	if err := acrpWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animcrop: write %q: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// CropAnimGLBBytes slices [opts.Start, opts.End] out of one or all animation clips in glb with
// exact linear/SLERP/STEP boundary interpolation, optional zero-time rebasing, and lossless
// preservation of all meshes, materials, skins, nodes, and untouched clips.
func CropAnimGLBBytes(glb []byte, opts AnimCropOptions) ([]byte, AnimCropReport, error) {
	var rep AnimCropReport

	if math.IsNaN(opts.Start) || math.IsInf(opts.Start, 0) || opts.Start < 0 {
		return nil, rep, fmt.Errorf("animcrop: start must be finite and >= 0, got %v", opts.Start)
	}
	if math.IsNaN(opts.End) || math.IsInf(opts.End, 0) {
		return nil, rep, fmt.Errorf("animcrop: end must be finite, got %v", opts.End)
	}
	if opts.End < 0 && opts.End != -1 {
		return nil, rep, fmt.Errorf("animcrop: end must be > start or -1 for clip end, got %v", opts.End)
	}
	if opts.End >= 0 && opts.End <= opts.Start {
		return nil, rep, fmt.Errorf("animcrop: end (%g) must be > start (%g)", opts.End, opts.Start)
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animcrop: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animcrop: input GLB contains no animations")
	}

	clipSpec := strings.TrimSpace(opts.Clip)
	targetIdx := -1
	if clipSpec != "" {
		targetIdx = acrpResolveClipIndex(doc, clipSpec)
		if targetIdx < 0 {
			return nil, rep, fmt.Errorf("animcrop: clip %q not found (available: %v)", clipSpec, animcore.AvailableClipNames(doc))
		}
	}

	rename := strings.TrimSpace(opts.Rename)
	if rename != "" && targetIdx < 0 && len(doc.Animations) > 1 {
		return nil, rep, errors.New("animcrop: rename requires targeting a single clip with -clip")
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimCropClipReport, 0, len(doc.Animations))

	for ai, a := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			if !opts.DropOthers {
				entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			}
			continue
		}

		origDur := acrpAnimDuration(a)
		origKeys := acrpCountKeyframes(a)
		clipLabel := acrpClipDisplayName(a, ai)

		winStart := opts.Start
		winEnd := origDur
		if opts.End >= 0 {
			winEnd = math.Min(opts.End, origDur)
		}
		if winStart >= origDur-acrpTimeEps && origDur > 0 {
			return nil, rep, fmt.Errorf("animcrop: start (%g) must be < clip %q duration (%.6g)", winStart, clipLabel, origDur)
		}
		if winEnd <= winStart+acrpTimeEps {
			return nil, rep, fmt.Errorf("animcrop: end (%g) must be > start (%g) for clip %q (duration %.6g)", winEnd, winStart, clipLabel, origDur)
		}

		cropped := acrpCropAnimation(a, winStart, winEnd, opts.RebaseZero)
		if rename != "" {
			cropped.Name = rename
		}

		c := cropped
		offset := 0.0
		at := winStart
		if opts.RebaseZero {
			offset = winStart
			at = 0
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c,
			Events:   []animcore.AsliceEventSource{{Anim: ai, Map: animcore.CevxWindow(winStart, winEnd, offset)}},
			Pointers: []animcore.PointerSpan{{Anim: ai, From: winStart, To: winEnd, Scale: 1, At: at}}})

		outName := cropped.Name
		if outName == "" {
			outName = clipLabel
		}
		clipReports = append(clipReports, AnimCropClipReport{
			Name:          outName,
			OrigDuration:  animcore.R6(origDur),
			NewDuration:   animcore.R6(math.Max(0, winEnd-winStart)),
			OrigKeyframes: origKeys,
			NewKeyframes:  acrpCountClipKeyframes(&cropped),
			Channels:      len(cropped.Channels),
		})
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animcrop: repack glb: %w", err)
	}
	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animcrop: verify output glb: %w", err)
	}

	rep = AnimCropReport{
		InputClips:   len(doc.Animations),
		OutputClips:  len(outDoc.Animations),
		CroppedClips: len(clipReports),
		Start:        animcore.R6(opts.Start),
		End:          animcore.R6(opts.End),
		RebaseZero:   opts.RebaseZero,
		Clips:        clipReports,
	}
	return outGLB, rep, nil
}

func acrpResolveClipIndex(doc *gltf.Document, spec string) int {
	if idx := animcore.FindAnimationIndex(doc, spec); idx >= 0 {
		return idx
	}
	if idx, err := strconv.Atoi(spec); err == nil && idx >= 0 && idx < len(doc.Animations) {
		return idx
	}
	return -1
}

// acrpCropAnimation slices src to [start, end], sampling exact boundary values at start and end
// (SLERP for quaternion rotations, linear for translation/scale/weights, step for STEP channels),
// keeping all interior keyframes strictly inside (start, end), and optionally rebasing to t = 0.
func acrpCropAnimation(src gltf.Animation, start, end float64, rebaseZero bool) animcore.AsliceClip {
	offset := 0.0
	if rebaseZero {
		offset = start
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

		times := make([]float32, 0, len(ch.Times)+2)
		vals := make([]float32, 0, (len(ch.Times)+2)*stride)

		// Exact start boundary keyframe.
		vStart := acrpCleanSlice(animcore.SampleOrigChannelFlat(ch, float32(start)))
		times = append(times, acrpCleanZero(float32(start-offset)))
		vals = append(vals, vStart...)

		// Strictly interior original keyframes.
		for k, kt := range ch.Times {
			tf := float64(kt)
			if tf <= start+acrpTimeEps || tf >= end-acrpTimeEps {
				continue
			}
			times = append(times, acrpCleanZero(float32(tf-offset)))
			if ch.Interpolation == gltf.InterpolationCubicSpline {
				vals = append(vals, acrpCleanSlice(animcore.SampleOrigChannelFlat(ch, kt))...)
			} else {
				vals = append(vals, acrpCleanSlice(ch.Values[k*stride:(k+1)*stride])...)
			}
		}

		// Exact end boundary keyframe.
		if end > start+acrpTimeEps {
			vEnd := acrpCleanSlice(animcore.SampleOrigChannelFlat(ch, float32(end)))
			times = append(times, acrpCleanZero(float32(end-offset)))
			vals = append(vals, vEnd...)
		}

		if ch.Path == gltf.PathRotation {
			acrpUnwrapQuats(vals)
		}

		channels = append(channels, animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         times,
			Values:        vals,
			Stride:        stride,
		})
	}

	return animcore.AsliceClip{
		Name:     src.Name,
		Channels: channels,
	}
}

func acrpAnimDuration(a gltf.Animation) float64 {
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

func acrpCountKeyframes(a gltf.Animation) int {
	total := 0
	for _, ch := range a.Channels {
		total += len(ch.Times)
	}
	return total
}

func acrpCountClipKeyframes(c *animcore.AsliceClip) int {
	total := 0
	for _, ch := range c.Channels {
		total += len(ch.Times)
	}
	return total
}

func acrpClipDisplayName(a gltf.Animation, idx int) string {
	if a.Name != "" {
		return a.Name
	}
	return fmt.Sprintf("#%d", idx)
}

func acrpUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = acrpCleanZero(-vals[i])
			vals[i+1] = acrpCleanZero(-vals[i+1])
			vals[i+2] = acrpCleanZero(-vals[i+2])
			vals[i+3] = acrpCleanZero(-vals[i+3])
		}
	}
}

func acrpCleanSlice(src []float32) []float32 {
	out := slices.Clone(src)
	for i, v := range out {
		out[i] = acrpCleanZero(v)
	}
	return out
}

func acrpCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func acrpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animcrop-*.tmp")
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
