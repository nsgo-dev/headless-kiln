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

// AnimSpeedScaleOptions configures ScaleAnimSpeedGLB and ScaleAnimSpeedGLBBytes.
type AnimSpeedScaleOptions struct {
	// Speed is the playback speed multiplier (> 0; 2.0 halves duration, 0.5 doubles duration).
	// Overridden per clip when TargetDuration > 0.
	Speed float64
	// TargetDuration optionally retimes each processed clip to finish at exact TargetDuration
	// seconds (> 0), computing effectiveSpeed = origDuration / TargetDuration per clip.
	TargetDuration float64
	// Clip optionally selects a single animation clip by name or 0-based index; empty processes all clips.
	Clip string
	// RebaseZero shifts each processed clip's earliest timestamp to 0.0 before scaling.
	RebaseZero bool
	// Reverse reverses keyframe order (t' = duration - t) and swaps/negates CUBICSPLINE tangents.
	Reverse bool
}

// DefaultAnimSpeedScaleOptions returns the default options for animation speed scaling.
func DefaultAnimSpeedScaleOptions() AnimSpeedScaleOptions {
	return AnimSpeedScaleOptions{
		Speed: 1.0,
	}
}

// AnimSpeedScaleClipReport summarizes the retiming result for one animation clip.
type AnimSpeedScaleClipReport struct {
	Name           string  `json:"name"`
	OrigDuration   float64 `json:"origDuration"`
	NewDuration    float64 `json:"newDuration"`
	EffectiveSpeed float64 `json:"effectiveSpeed"`
	Keyframes      int     `json:"keyframes"`
	Channels       int     `json:"channels"`
}

// AnimSpeedScaleReport summarizes the result of ScaleAnimSpeedGLB / ScaleAnimSpeedGLBBytes.
type AnimSpeedScaleReport struct {
	Input          string                     `json:"input,omitempty"`
	Output         string                     `json:"output,omitempty"`
	ProcessedClips int                        `json:"processedClips"`
	Speed          float64                    `json:"speed"`
	TargetDuration float64                    `json:"targetDuration"`
	Reverse        bool                       `json:"reverse"`
	RebaseZero     bool                       `json:"rebaseZero,omitempty"`
	Clips          []AnimSpeedScaleClipReport `json:"clips"`
}

// ScaleAnimSpeedGLB retimes one or all animation clips in a binary glTF (.glb) file by a speed
// multiplier or exact target duration, optionally rebasing to t=0 and reversing playback, and
// writes the deterministic result atomically to outPath while preserving meshes, skins, materials,
// and untouched animation clips.
func ScaleAnimSpeedGLB(inPath, outPath string, opts AnimSpeedScaleOptions) (AnimSpeedScaleReport, error) {
	var rep AnimSpeedScaleReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animspeedscale: input path must not be empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animspeedscale: output path must not be empty")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animspeedscale: read input: %w", err)
	}

	outGLB, rep, err := ScaleAnimSpeedGLBBytes(glb, opts)
	if err != nil {
		return rep, err
	}

	if err := asscWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animspeedscale: write output: %w", err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// ScaleAnimSpeedGLBBytes retimes one or all animation clips in a binary glTF (.glb) byte slice,
// scaling timestamps and CUBICSPLINE tangents according to opts and returning the repacked GLB bytes.
func ScaleAnimSpeedGLBBytes(in []byte, opts AnimSpeedScaleOptions) ([]byte, AnimSpeedScaleReport, error) {
	var rep AnimSpeedScaleReport

	if len(in) == 0 {
		return nil, rep, errors.New("animspeedscale: input GLB is empty")
	}
	if math.IsNaN(opts.TargetDuration) || math.IsInf(opts.TargetDuration, 0) || opts.TargetDuration < 0 {
		return nil, rep, fmt.Errorf("animspeedscale: target duration must be finite and >= 0, got %v", opts.TargetDuration)
	}
	if math.IsNaN(opts.Speed) || math.IsInf(opts.Speed, 0) {
		return nil, rep, fmt.Errorf("animspeedscale: speed must be finite, got %v", opts.Speed)
	}
	if opts.TargetDuration == 0 && opts.Speed <= 0 {
		return nil, rep, fmt.Errorf("animspeedscale: speed must be finite and > 0, got %v", opts.Speed)
	}
	if opts.TargetDuration > 0 && opts.Speed < 0 {
		return nil, rep, fmt.Errorf("animspeedscale: speed must be finite and >= 0, got %v", opts.Speed)
	}

	doc, err := gltf.Load(in, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animspeedscale: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animspeedscale: input GLB contains no animations")
	}

	clipFilter := strings.TrimSpace(opts.Clip)
	targetSet := make(map[int]bool, len(doc.Animations))
	if clipFilter != "" {
		idx := asscFindClipIndex(doc, clipFilter)
		if idx < 0 {
			return nil, rep, fmt.Errorf("animspeedscale: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
		targetSet[idx] = true
	} else {
		for ai := range doc.Animations {
			targetSet[ai] = true
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimSpeedScaleClipReport, 0, len(targetSet))

	for ai, srcAnim := range doc.Animations {
		if !targetSet[ai] {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		clip := asscExtractClip(srcAnim)
		tStart, tEnd, hasKeys := asscClipTimeRange(&clip)
		rebase := 0.0

		if opts.RebaseZero && hasKeys && tStart != 0 {
			rebase = tStart
			asscShiftClipTimes(&clip, -tStart)
			tEnd -= tStart
			if tEnd < 0 && math.Abs(tEnd) < 1e-6 {
				tEnd = 0
			}
			tStart = 0
		}

		origDur := 0.0
		if hasKeys && tEnd > 0 {
			origDur = tEnd
		}

		effSpeed := opts.Speed
		if opts.TargetDuration > 0 {
			if origDur <= 0 {
				return nil, rep, fmt.Errorf("animspeedscale: clip %q has zero duration and cannot be retimed to duration %g",
					asscClipDisplayName(srcAnim.Name, ai), opts.TargetDuration)
			}
			effSpeed = origDur / opts.TargetDuration
		}

		if hasKeys {
			if opts.Reverse {
				asscReverseClip(&clip, tStart, tEnd)
			}
			if math.Abs(effSpeed-1.0) > 1e-12 {
				asscScaleClip(&clip, effSpeed)
			}
		}

		_, newEnd, hasNew := asscClipTimeRange(&clip)
		newDur := 0.0
		if hasNew && newEnd > 0 {
			newDur = newEnd
		}

		clipReports = append(clipReports, AnimSpeedScaleClipReport{
			Name:           asscClipDisplayName(srcAnim.Name, ai),
			OrigDuration:   animcore.R6(origDur),
			NewDuration:    animcore.R6(newDur),
			EffectiveSpeed: animcore.R6(effSpeed),
			Keyframes:      asscCountClipKeyframes(&clip),
			Channels:       len(clip.Channels),
		})

		c := clip
		retime := func(t float64) (float64, bool) {
			t -= rebase
			if hasKeys && opts.Reverse {
				t = tStart + (tEnd - t)
			}
			if hasKeys && math.Abs(effSpeed-1.0) > 1e-12 {
				t /= effSpeed
			}
			return t, t >= -animcore.CevxTimeEps
		}
		from, to := 0.0, math.Inf(1)
		if hasKeys && opts.Reverse {
			from, to = tStart+rebase, tEnd+rebase
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, Events: []animcore.AsliceEventSource{{Anim: ai, Map: retime}}, Pointers: []animcore.PointerSpan{animcore.PointerSpanMap(ai, from, to, retime)}})
	}

	outGLB, err := AsliceRepackGLB(in, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animspeedscale: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animspeedscale: verify output glb: %w", err)
	}

	rep = AnimSpeedScaleReport{
		ProcessedClips: len(clipReports),
		Speed:          animcore.R6(opts.Speed),
		TargetDuration: animcore.R6(opts.TargetDuration),
		Reverse:        opts.Reverse,
		RebaseZero:     opts.RebaseZero,
		Clips:          clipReports,
	}
	return outGLB, rep, nil
}

func asscFindClipIndex(doc *gltf.Document, clip string) int {
	if idx := animcore.FindAnimationIndex(doc, clip); idx >= 0 {
		return idx
	}
	if idx, err := strconv.Atoi(clip); err == nil && idx >= 0 && idx < len(doc.Animations) {
		return idx
	}
	return -1
}

func asscClipDisplayName(name string, idx int) string {
	if name != "" {
		return name
	}
	return fmt.Sprintf("#%d", idx)
}

func asscExtractClip(a gltf.Animation) animcore.AsliceClip {
	channels := make([]animcore.AsliceChannel, 0, len(a.Channels))
	for _, ch := range a.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		interp := "LINEAR"
		switch ch.Interpolation {
		case gltf.InterpolationStep:
			interp = "STEP"
		case gltf.InterpolationCubicSpline:
			if len(ch.Values) == 3*ch.Stride*len(ch.Times) {
				interp = "CUBICSPLINE"
			}
		}
		times := slices.Clone(ch.Times)
		var vals []float32
		if ch.Interpolation == gltf.InterpolationCubicSpline && interp != "CUBICSPLINE" {
			vals = make([]float32, 0, len(times)*ch.Stride)
			for _, t := range times {
				vals = append(vals, animcore.SampleOrigChannelFlat(ch, t)...)
			}
		} else {
			vals = slices.Clone(ch.Values)
		}
		channels = append(channels, animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         times,
			Values:        vals,
			Stride:        ch.Stride,
		})
	}
	return animcore.AsliceClip{
		Name:     a.Name,
		Channels: channels,
	}
}

func asscClipTimeRange(c *animcore.AsliceClip) (minT, maxT float64, ok bool) {
	for _, ch := range c.Channels {
		for _, t := range ch.Times {
			tf := float64(t)
			if !ok {
				minT, maxT, ok = tf, tf, true
				continue
			}
			if tf < minT {
				minT = tf
			}
			if tf > maxT {
				maxT = tf
			}
		}
	}
	return minT, maxT, ok
}

func asscCountClipKeyframes(c *animcore.AsliceClip) int {
	total := 0
	for _, ch := range c.Channels {
		total += len(ch.Times)
	}
	return total
}

func asscShiftClipTimes(c *animcore.AsliceClip, delta float64) {
	for ci := range c.Channels {
		ch := &c.Channels[ci]
		for k := range ch.Times {
			tNew := float64(ch.Times[k]) + delta
			if tNew < 0 && math.Abs(tNew) < 1e-6 {
				tNew = 0
			}
			ch.Times[k] = asscCleanZero(float32(tNew))
		}
	}
}

func asscReverseClip(c *animcore.AsliceClip, tStart, tEnd float64) {
	for ci := range c.Channels {
		ch := &c.Channels[ci]
		n := len(ch.Times)
		if n == 0 {
			continue
		}
		stride := ch.Stride
		cubic := ch.Interpolation == "CUBICSPLINE" && len(ch.Values) == 3*stride*n

		revTimes := make([]float32, n)
		for i := range n {
			src := n - 1 - i
			tNew := tStart + (tEnd - float64(ch.Times[src]))
			if tNew < 0 && math.Abs(tNew) < 1e-6 {
				tNew = 0
			}
			tf := asscCleanZero(float32(tNew))
			if i > 0 && tf < revTimes[i-1] {
				tf = revTimes[i-1]
			}
			revTimes[i] = tf
		}

		if cubic {
			keySpan := 3 * stride
			revVals := make([]float32, n*keySpan)
			for i := range n {
				src := n - 1 - i
				srcOff := src * keySpan
				dstOff := i * keySpan
				// Swap inTangent and outTangent and negate both for reversed time direction.
				for d := range stride {
					revVals[dstOff+d] = asscCleanZero(-ch.Values[srcOff+2*stride+d])
					revVals[dstOff+stride+d] = asscCleanZero(ch.Values[srcOff+stride+d])
					revVals[dstOff+2*stride+d] = asscCleanZero(-ch.Values[srcOff+d])
				}
			}
			if ch.Path == "rotation" {
				asscUnwrapCubicQuats(revVals, n)
			}
			ch.Times = revTimes
			ch.Values = revVals
			continue
		}

		revVals := make([]float32, n*stride)
		for i := range n {
			src := n - 1 - i
			srcOff := src * stride
			dstOff := i * stride
			for d := range stride {
				revVals[dstOff+d] = asscCleanZero(ch.Values[srcOff+d])
			}
		}
		if ch.Path == "rotation" {
			asscUnwrapQuats(revVals)
		}
		ch.Times = revTimes
		ch.Values = revVals
	}
}

func asscScaleClip(c *animcore.AsliceClip, speed float64) {
	inv := 1.0 / speed
	for ci := range c.Channels {
		ch := &c.Channels[ci]
		n := len(ch.Times)
		for k := range n {
			tNew := float64(ch.Times[k]) * inv
			if tNew < 0 && math.Abs(tNew) < 1e-6 {
				tNew = 0
			}
			tf := asscCleanZero(float32(tNew))
			if k > 0 && tf < ch.Times[k-1] {
				tf = ch.Times[k-1]
			}
			ch.Times[k] = tf
		}
		if ch.Interpolation == "CUBICSPLINE" && len(ch.Values) == 3*ch.Stride*n {
			// By the chain rule, t_new = t_old / speed implies df/dt_new = df/dt_old * speed,
			// so CUBICSPLINE in/out tangents scale by speed while key values remain unchanged.
			stride := ch.Stride
			keySpan := 3 * stride
			for k := range n {
				base := k * keySpan
				for d := range stride {
					ch.Values[base+d] = asscCleanZero(float32(float64(ch.Values[base+d]) * speed))
					ch.Values[base+2*stride+d] = asscCleanZero(float32(float64(ch.Values[base+2*stride+d]) * speed))
				}
			}
		}
	}
}

func asscUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i+0] = asscCleanZero(-vals[i+0])
			vals[i+1] = asscCleanZero(-vals[i+1])
			vals[i+2] = asscCleanZero(-vals[i+2])
			vals[i+3] = asscCleanZero(-vals[i+3])
		}
	}
}

func asscUnwrapCubicQuats(vals []float32, numKeys int) {
	for k := 1; k < numKeys; k++ {
		prev := (3*(k-1) + 1) * 4
		cur := (3*k + 1) * 4
		if cur+3 >= len(vals) {
			break
		}
		dot := vals[prev]*vals[cur] + vals[prev+1]*vals[cur+1] + vals[prev+2]*vals[cur+2] + vals[prev+3]*vals[cur+3]
		if dot < 0 {
			inOff := (3 * k) * 4
			outOff := (3*k + 2) * 4
			for d := range 4 {
				vals[inOff+d] = asscCleanZero(-vals[inOff+d])
				vals[cur+d] = asscCleanZero(-vals[cur+d])
				vals[outOff+d] = asscCleanZero(-vals[outOff+d])
			}
		}
	}
}

func asscCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func asscWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animspeedscale-*.tmp")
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
