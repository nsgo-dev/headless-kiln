package anim

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
)

// AnimSplitSpec defines one named sub-clip time range [Start, End] in seconds.
type AnimSplitSpec struct {
	Name  string  `json:"name"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// AnimClipOptions configures ProcessGLBAnimClips.
type AnimClipOptions struct {
	// Clip names the target animation clip in the GLB; empty selects the first animation.
	Clip string
	// Split slices the target clip into named sub-clips.
	Split []AnimSplitSpec
	// KeepSource retains the original unsliced clip alongside newly split sub-clips.
	KeepSource bool
	// Start and End trim the target clip to [Start, End] seconds when HasStart or HasEnd is set.
	Start    float64
	HasStart bool
	End      float64
	HasEnd   bool
	// Speed scales playback speed (> 0; 0 defaults to 1.0). Timestamps are divided by Speed.
	Speed float64
	// Reverse mirrors keyframe timestamps (t' = duration - t) and reverses keyframe order.
	Reverse bool
	// Rename sets a new name for the target clip in single-clip mode.
	Rename string
}

// AnimClipInfo describes one animation clip in a GLB.
type AnimClipInfo struct {
	Index     int     `json:"index"`
	Name      string  `json:"name"`
	Duration  float64 `json:"duration"`
	Channels  int     `json:"channels"`
	Keyframes int     `json:"keyframes"`
}

// AnimClipReport summarizes animation clips before and after processing or listing.
type AnimClipReport struct {
	InputClips  int            `json:"inputClips"`
	OutputClips int            `json:"outputClips"`
	Clips       []AnimClipInfo `json:"clips"`
}

type asliceChannel struct {
	Node          int
	Path          string
	Interpolation string
	Times         []float32
	Values        []float32
	Stride        int
}

type asliceClip struct {
	Name     string
	Channels []asliceChannel
}

type asliceAnimEntry struct {
	KeepIndex  int
	ExtrasFrom int
	New        *asliceClip
	// Events, when set, replaces the clip events in the copied extras with those of each source mapped onto New's timeline.
	Events []asliceEventSource
	// Extras, when ExtrasFrom is negative, is written as the clip's extras: a clip brought in from another file keeps its own.
	Extras json.RawMessage
	// Pointers places the KHR_animation_pointer channels of each source on New's timeline. Without it New keeps those of ExtrasFrom unchanged, except that an entry with Events or DropPointers drops them.
	Pointers []pointerSpan
	// DropPointers names the edit that changes New's timing in a way its pointer channels cannot follow, so they are dropped with a note.
	DropPointers string
}

// ParseAnimSplitSpecs parses a comma-separated list of "name:start-end" clip ranges in seconds,
// e.g. "idle:0-1.5,walk:1.5-2.5,attack:2.5-3.4".
func ParseAnimSplitSpecs(spec string) ([]AnimSplitSpec, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, errors.New("empty split specification")
	}
	parts := strings.Split(spec, ",")
	out := make([]AnimSplitSpec, 0, len(parts))
	for _, raw := range parts {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			return nil, fmt.Errorf("empty entry in split specification %q", spec)
		}
		colon := strings.LastIndex(entry, ":")
		if colon <= 0 || colon == len(entry)-1 {
			return nil, fmt.Errorf("invalid split entry %q (want name:start-end)", entry)
		}
		name := strings.TrimSpace(entry[:colon])
		if name == "" {
			return nil, fmt.Errorf("empty clip name in split entry %q", entry)
		}
		rangeStr := strings.TrimSpace(entry[colon+1:])
		dash := strings.Index(rangeStr, "-")
		if dash <= 0 || dash == len(rangeStr)-1 {
			return nil, fmt.Errorf("invalid time range %q in split entry %q (want start-end)", rangeStr, entry)
		}
		startStr := strings.TrimSpace(rangeStr[:dash])
		endStr := strings.TrimSpace(rangeStr[dash+1:])
		start, err := strconv.ParseFloat(startStr, 64)
		if err != nil || math.IsNaN(start) || math.IsInf(start, 0) {
			return nil, fmt.Errorf("invalid start time %q in split entry %q", startStr, entry)
		}
		end, err := strconv.ParseFloat(endStr, 64)
		if err != nil || math.IsNaN(end) || math.IsInf(end, 0) {
			return nil, fmt.Errorf("invalid end time %q in split entry %q", endStr, entry)
		}
		if start < 0 {
			return nil, fmt.Errorf("start time must be >= 0 in split entry %q, got %g", entry, start)
		}
		if end <= start {
			return nil, fmt.Errorf("end time (%g) must be greater than start time (%g) in split entry %q", end, start, entry)
		}
		out = append(out, AnimSplitSpec{
			Name:  name,
			Start: start,
			End:   end,
		})
	}
	return out, nil
}

// ListGLBAnimClips inspects a binary glTF (.glb) and returns metadata for every animation clip.
func ListGLBAnimClips(glb []byte) (AnimClipReport, error) {
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return AnimClipReport{}, fmt.Errorf("animclip: load glb: %w", err)
	}
	clips := asliceBuildReportClips(doc)
	return AnimClipReport{
		InputClips:  len(clips),
		OutputClips: len(clips),
		Clips:       clips,
	}, nil
}

// ProcessGLBAnimClips applies Blender-style Action/Timeline operations (split, trim, speed scale,
// reverse, rename) to animations in a binary glTF (.glb) while preserving all meshes, materials,
// skins, node hierarchies, and untouched animation clips.
func ProcessGLBAnimClips(glb []byte, opts AnimClipOptions) ([]byte, AnimClipReport, error) {
	var rep AnimClipReport

	speed := opts.Speed
	if speed == 0 {
		speed = 1.0
	}
	if math.IsNaN(speed) || math.IsInf(speed, 0) || speed <= 0 {
		return nil, rep, fmt.Errorf("animclip: speed must be finite and > 0, got %v", opts.Speed)
	}
	if opts.HasStart && (math.IsNaN(opts.Start) || math.IsInf(opts.Start, 0) || opts.Start < 0) {
		return nil, rep, fmt.Errorf("animclip: start must be finite and >= 0, got %v", opts.Start)
	}
	if opts.HasEnd && (math.IsNaN(opts.End) || math.IsInf(opts.End, 0) || opts.End <= 0) {
		return nil, rep, fmt.Errorf("animclip: end must be finite and > 0, got %v", opts.End)
	}
	if len(opts.Split) > 0 {
		if opts.HasStart || opts.HasEnd {
			return nil, rep, errors.New("animclip: split cannot be combined with start/end trim")
		}
		if strings.TrimSpace(opts.Rename) != "" {
			return nil, rep, errors.New("animclip: split cannot be combined with rename")
		}
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animclip: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animclip: input GLB contains no animations")
	}

	targetIdx := 0
	if strings.TrimSpace(opts.Clip) != "" {
		targetIdx = findAnimationIndex(doc, opts.Clip)
		if targetIdx < 0 {
			return nil, rep, fmt.Errorf("animclip: clip %q not found (available: %v)", opts.Clip, availableClipNames(doc))
		}
	}

	srcAnim := doc.Animations[targetIdx]
	srcDur := asliceAnimDuration(srcAnim)
	const eps = 1e-5

	entries := make([]asliceAnimEntry, 0, len(doc.Animations)+len(opts.Split))
	for ai := range doc.Animations {
		if ai != targetIdx {
			entries = append(entries, asliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		if len(opts.Split) > 0 {
			if opts.KeepSource {
				entries = append(entries, asliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			}
			splitStarts := make([]float64, len(opts.Split))
			for i, sp := range opts.Split {
				splitStarts[i] = sp.Start
			}
			for _, sp := range opts.Split {
				if sp.Name == "" {
					return nil, rep, errors.New("animclip: split clip name must not be empty")
				}
				if math.IsNaN(sp.Start) || math.IsInf(sp.Start, 0) || sp.Start < 0 {
					return nil, rep, fmt.Errorf("animclip: split %q start must be finite and >= 0, got %v", sp.Name, sp.Start)
				}
				if math.IsNaN(sp.End) || math.IsInf(sp.End, 0) || sp.End <= sp.Start {
					return nil, rep, fmt.Errorf("animclip: split %q end (%g) must be > start (%g)", sp.Name, sp.End, sp.Start)
				}
				if srcDur > 0 && sp.End > srcDur+eps {
					return nil, rep, fmt.Errorf("animclip: split %q end (%g) exceeds clip %q duration (%.6g)", sp.Name, sp.End, srcAnim.Name, srcDur)
				}
				sliced := asliceSliceAnimation(srcAnim, sp.Name, sp.Start, sp.End)
				win := cevxSplitWindow(splitStarts, sp.Start, sp.End, sp.Start)
				span := pointerSpan{Anim: ai, From: sp.Start, To: sp.End, Scale: 1}
				if speed != 1.0 {
					asliceScaleSpeed(&sliced, speed)
					span.Scale = 1 / speed
				}
				events := asliceEditEvents(ai, win, speed, opts.Reverse, asliceClipDuration(&sliced))
				if opts.Reverse {
					span = reversePointerSpan(span, asliceClipDuration(&sliced))
					asliceReverseClip(&sliced)
				}
				c := sliced
				entries = append(entries, asliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c, Events: events, Pointers: []pointerSpan{span}})
			}
			continue
		}

		// Single-clip edit mode: trim -> speed -> reverse -> rename.
		var edited asliceClip
		var win func(float64) (float64, bool)
		span := pointerSpan{Anim: ai, From: 0, To: math.Inf(1), Scale: 1}
		if opts.HasStart || opts.HasEnd {
			start := 0.0
			if opts.HasStart {
				start = opts.Start
			}
			end := srcDur
			if opts.HasEnd {
				end = opts.End
			}
			if end <= start {
				return nil, rep, fmt.Errorf("animclip: end (%g) must be greater than start (%g)", end, start)
			}
			if srcDur > 0 && end > srcDur+eps {
				return nil, rep, fmt.Errorf("animclip: end (%g) exceeds clip %q duration (%.6g)", end, srcAnim.Name, srcDur)
			}
			edited = asliceSliceAnimation(srcAnim, srcAnim.Name, start, end)
			win = cevxWindow(start, end, start)
			span.From, span.To = start, end
		} else {
			edited = asliceExtractClip(srcAnim)
		}

		if speed != 1.0 {
			asliceScaleSpeed(&edited, speed)
			span.Scale = 1 / speed
		}
		var events []asliceEventSource
		if win != nil || speed != 1.0 || opts.Reverse {
			if win == nil {
				win = func(t float64) (float64, bool) { return t, true }
			}
			events = asliceEditEvents(ai, win, speed, opts.Reverse, asliceClipDuration(&edited))
		}
		if opts.Reverse {
			span = reversePointerSpan(span, asliceClipDuration(&edited))
			asliceReverseClip(&edited)
		}
		if newName := strings.TrimSpace(opts.Rename); newName != "" {
			edited.Name = newName
		}
		c := edited
		entries = append(entries, asliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, Events: events, Pointers: []pointerSpan{span}})
	}

	outGLB, err := asliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animclip: repack glb: %w", err)
	}

	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animclip: verify output glb: %w", err)
	}
	outClips := asliceBuildReportClips(outDoc)
	rep = AnimClipReport{
		InputClips:  len(doc.Animations),
		OutputClips: len(outClips),
		Clips:       outClips,
	}
	return outGLB, rep, nil
}

// asliceEditEvents maps the events of animation ai through an animclip edit: the trim or split window, then the speed scale, then a reversal over the scaled clip's length dur.
func asliceEditEvents(ai int, win func(float64) (float64, bool), speed float64, reverse bool, dur float64) []asliceEventSource {
	return []asliceEventSource{{Anim: ai, Map: func(t float64) (float64, bool) {
		t, ok := win(t)
		if !ok {
			return 0, false
		}
		t /= speed
		if reverse {
			t = max(0, dur-t)
		}
		return t, true
	}}}
}

func asliceBuildReportClips(doc *gltf.Document) []AnimClipInfo {
	out := make([]AnimClipInfo, 0, len(doc.Animations))
	for i, a := range doc.Animations {
		maxKeys := 0
		for _, ch := range a.Channels {
			if len(ch.Times) > maxKeys {
				maxKeys = len(ch.Times)
			}
		}
		out = append(out, AnimClipInfo{
			Index:     i,
			Name:      a.Name,
			Duration:  r6(asliceAnimDuration(a)),
			Channels:  len(a.Channels),
			Keyframes: maxKeys,
		})
	}
	return out
}

func asliceAnimDuration(a gltf.Animation) float64 {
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

func asliceClipDuration(c *asliceClip) float64 {
	var dur float64
	for _, ch := range c.Channels {
		for _, t := range ch.Times {
			if float64(t) > dur {
				dur = float64(t)
			}
		}
	}
	return dur
}

func asliceExtractClip(a gltf.Animation) asliceClip {
	channels := make([]asliceChannel, 0, len(a.Channels))
	for _, ch := range a.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		interp := "LINEAR"
		if ch.Interpolation == gltf.InterpolationStep {
			interp = "STEP"
		}
		times := slices.Clone(ch.Times)
		var vals []float32
		if ch.Interpolation == gltf.InterpolationCubicSpline {
			vals = make([]float32, 0, len(times)*ch.Stride)
			for _, t := range times {
				vals = append(vals, sampleOrigChannelFlat(ch, t)...)
			}
		} else {
			vals = slices.Clone(ch.Values)
		}
		if ch.Path == gltf.PathRotation {
			asliceUnwrapQuats(vals)
		}
		channels = append(channels, asliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         times,
			Values:        vals,
			Stride:        ch.Stride,
		})
	}
	return asliceClip{
		Name:     a.Name,
		Channels: channels,
	}
}

// asliceSliceAnimation extracts [start, end] from src, shifting timestamps to start at t = 0
// and linearly/SLERP-interpolating exact boundary poses at start and end.
func asliceSliceAnimation(src gltf.Animation, name string, start, end float64) asliceClip {
	const eps = 1e-6
	dur := end - start
	channels := make([]asliceChannel, 0, len(src.Channels))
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

		// Exact start boundary keyframe at t = 0.0.
		vStart := sampleOrigChannelFlat(ch, float32(start))
		times = append(times, 0)
		vals = append(vals, vStart...)

		// Strictly interior keyframes shifted by -start.
		for k, kt := range ch.Times {
			tf := float64(kt)
			if tf <= start+eps || tf >= end-eps {
				continue
			}
			times = append(times, float32(tf-start))
			if ch.Interpolation == gltf.InterpolationCubicSpline {
				vals = append(vals, sampleOrigChannelFlat(ch, kt)...)
			} else {
				vals = append(vals, ch.Values[k*stride:(k+1)*stride]...)
			}
		}

		// Exact end boundary keyframe at t = end - start.
		vEnd := sampleOrigChannelFlat(ch, float32(end))
		times = append(times, float32(dur))
		vals = append(vals, vEnd...)

		if ch.Path == gltf.PathRotation {
			asliceUnwrapQuats(vals)
		}

		channels = append(channels, asliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         times,
			Values:        vals,
			Stride:        stride,
		})
	}
	return asliceClip{
		Name:     name,
		Channels: channels,
	}
}

func asliceScaleSpeed(c *asliceClip, speed float64) {
	inv := 1.0 / speed
	for ci := range c.Channels {
		ch := &c.Channels[ci]
		for k := range ch.Times {
			ch.Times[k] = float32(float64(ch.Times[k]) * inv)
		}
	}
}

func asliceReverseClip(c *asliceClip) {
	dur := asliceClipDuration(c)
	for ci := range c.Channels {
		ch := &c.Channels[ci]
		n := len(ch.Times)
		if n <= 1 {
			continue
		}
		stride := ch.Stride
		revTimes := make([]float32, n)
		revVals := make([]float32, n*stride)
		for i := range n {
			src := n - 1 - i
			tNew := dur - float64(ch.Times[src])
			if tNew < 0 {
				tNew = 0
			}
			revTimes[i] = float32(tNew)
			copy(revVals[i*stride:(i+1)*stride], ch.Values[src*stride:(src+1)*stride])
		}
		if ch.Path == "rotation" {
			asliceUnwrapQuats(revVals)
		}
		ch.Times = revTimes
		ch.Values = revVals
	}
}

func asliceUnwrapQuats(vals []float32) {
	normalizeAndUnwrapQuats(vals)
}

// asliceRepackGLB writes the ordered animation entries into glb, reclaiming unused animation
// bufferViews and accessors from the BIN chunk while preserving all non-animation data
// (meshes, skins, materials, images, sockets, extensions, extras) with stable indices.
func asliceRepackGLB(glb []byte, entries []asliceAnimEntry) ([]byte, error) {
	out, _, err := asliceRepackGLBNotes(glb, entries)
	return out, err
}

// asliceRepackGLBNotes is asliceRepackGLB that also returns a note for each rewritten clip whose KHR_animation_pointer channels it dropped.
func asliceRepackGLBNotes(glb []byte, entries []asliceAnimEntry) ([]byte, []string, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, nil, errors.New("truncated JSON chunk")
	}
	var oldBin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, nil, errors.New("malformed BIN chunk")
		}
		oldBin = rest[8 : 8+bLen]
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, nil, err
	}

	var (
		buffers     []map[string]json.RawMessage
		bufferViews []map[string]json.RawMessage
		accessors   []map[string]json.RawMessage
		animations  []map[string]json.RawMessage
	)
	for key, dst := range map[string]any{
		"buffers":     &buffers,
		"bufferViews": &bufferViews,
		"accessors":   &accessors,
		"animations":  &animations,
	} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, nil, fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	if len(buffers) == 0 {
		buffers = []map[string]json.RawMessage{{}}
	} else if _, external := buffers[0]["uri"]; external {
		return nil, nil, errors.New("the first buffer has a uri, so it is not the GLB's BIN chunk")
	}

	keptAcc := make([]bool, len(accessors))
	keptBV := make([]bool, len(bufferViews))

	markAccessor := func(idx int) {
		if idx >= 0 && idx < len(keptAcc) {
			keptAcc[idx] = true
		}
	}
	markBV := func(idx int) {
		if idx >= 0 && idx < len(keptBV) {
			keptBV[idx] = true
		}
	}

	// 1. Meshes (attributes, indices, morph targets).
	if raw, ok := doc["meshes"]; ok {
		var meshes []struct {
			Primitives []struct {
				Attributes map[string]int   `json:"attributes"`
				Indices    *int             `json:"indices"`
				Targets    []map[string]int `json:"targets"`
			} `json:"primitives"`
		}
		if err := json.Unmarshal(raw, &meshes); err == nil {
			for _, m := range meshes {
				for _, p := range m.Primitives {
					for _, acc := range p.Attributes {
						markAccessor(acc)
					}
					if p.Indices != nil {
						markAccessor(*p.Indices)
					}
					for _, t := range p.Targets {
						for _, acc := range t {
							markAccessor(acc)
						}
					}
				}
			}
		}
	}
	// 2. Skins (inverseBindMatrices).
	if raw, ok := doc["skins"]; ok {
		var skins []struct {
			InverseBindMatrices *int `json:"inverseBindMatrices"`
		}
		if err := json.Unmarshal(raw, &skins); err == nil {
			for _, s := range skins {
				if s.InverseBindMatrices != nil {
					markAccessor(*s.InverseBindMatrices)
				}
			}
		}
	}
	// 3. Animations kept verbatim.
	keptAnimSet := make(map[int]bool)
	for _, entry := range entries {
		if entry.KeepIndex >= 0 && entry.KeepIndex < len(animations) {
			keptAnimSet[entry.KeepIndex] = true
		}
	}
	for ai, rawAnim := range animations {
		if !keptAnimSet[ai] {
			continue
		}
		if sRaw, ok := rawAnim["samplers"]; ok {
			var samplers []struct {
				Input  int `json:"input"`
				Output int `json:"output"`
			}
			if err := json.Unmarshal(sRaw, &samplers); err == nil {
				for _, s := range samplers {
					markAccessor(s.Input)
					markAccessor(s.Output)
				}
			}
		}
	}
	// 4. Conservative walk over all non-animation top-level sections.
	for k, raw := range doc {
		if k == "animations" || k == "accessors" || k == "bufferViews" || k == "buffers" {
			continue
		}
		var tree any
		if err := json.Unmarshal(raw, &tree); err == nil {
			collectJSONBufferViews(tree, markBV, markAccessor)
		}
	}
	// 5. Mark bufferViews used by kept accessors (including sparse accessors).
	for i, acc := range accessors {
		if !keptAcc[i] {
			continue
		}
		if bvRaw, ok := acc["bufferView"]; ok {
			var bv int
			if err := json.Unmarshal(bvRaw, &bv); err == nil {
				markBV(bv)
			}
		}
		if spRaw, ok := acc["sparse"]; ok {
			var sp struct {
				Indices struct {
					BufferView *int `json:"bufferView"`
				} `json:"indices"`
				Values struct {
					BufferView *int `json:"bufferView"`
				} `json:"values"`
			}
			if err := json.Unmarshal(spRaw, &sp); err == nil {
				if sp.Indices.BufferView != nil {
					markBV(*sp.Indices.BufferView)
				}
				if sp.Values.BufferView != nil {
					markBV(*sp.Values.BufferView)
				}
			}
		}
	}

	// Compact BIN chunk with only kept bufferViews.
	var newBin []byte
	for i, bv := range bufferViews {
		if !keptBV[i] {
			continue
		}
		bufIdx := 0
		if raw, ok := bv["buffer"]; ok {
			_ = json.Unmarshal(raw, &bufIdx)
		}
		if bufIdx != 0 {
			continue
		}
		byteOff, byteLen := 0, 0
		if raw, ok := bv["byteOffset"]; ok {
			_ = json.Unmarshal(raw, &byteOff)
		}
		if raw, ok := bv["byteLength"]; ok {
			_ = json.Unmarshal(raw, &byteLen)
		}
		if byteOff < 0 || byteLen < 0 || byteOff+byteLen > len(oldBin) {
			return nil, nil, fmt.Errorf("bufferView %d out of BIN bounds", i)
		}
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		newOff := len(newBin)
		newBin = append(newBin, oldBin[byteOff:byteOff+byteLen]...)
		bv["byteOffset"], _ = json.Marshal(newOff)
	}

	var freeBVs []int
	for i, kept := range keptBV {
		if !kept {
			freeBVs = append(freeBVs, i)
		}
	}
	var freeAccs []int
	for i, kept := range keptAcc {
		if !kept {
			freeAccs = append(freeAccs, i)
		}
	}

	allocBV := func(bvObj map[string]json.RawMessage) int {
		if len(freeBVs) > 0 {
			idx := freeBVs[0]
			freeBVs = freeBVs[1:]
			bufferViews[idx] = bvObj
			keptBV[idx] = true
			return idx
		}
		bufferViews = append(bufferViews, bvObj)
		keptBV = append(keptBV, true)
		return len(bufferViews) - 1
	}

	allocAcc := func(accObj map[string]json.RawMessage) int {
		if len(freeAccs) > 0 {
			idx := freeAccs[0]
			freeAccs = freeAccs[1:]
			accessors[idx] = accObj
			keptAcc[idx] = true
			return idx
		}
		accessors = append(accessors, accObj)
		keptAcc = append(keptAcc, true)
		return len(accessors) - 1
	}

	addFloatAccessor := func(values []float32, typ string, comps int, minmax bool) int {
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		off := len(newBin)
		for _, v := range values {
			newBin = binary.LittleEndian.AppendUint32(newBin, math.Float32bits(v))
		}
		bvMap := map[string]json.RawMessage{}
		bvMap["buffer"], _ = json.Marshal(0)
		bvMap["byteOffset"], _ = json.Marshal(off)
		bvMap["byteLength"], _ = json.Marshal(4 * len(values))
		bvIdx := allocBV(bvMap)

		accMap := map[string]json.RawMessage{}
		accMap["bufferView"], _ = json.Marshal(bvIdx)
		accMap["componentType"], _ = json.Marshal(5126)
		accMap["count"], _ = json.Marshal(len(values) / comps)
		accMap["type"], _ = json.Marshal(typ)
		if minmax && len(values) > 0 {
			lo, hi := values[0], values[0]
			for _, v := range values[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			accMap["min"], _ = json.Marshal([]float32{lo})
			accMap["max"], _ = json.Marshal([]float32{hi})
		}
		return allocAcc(accMap)
	}

	timeCache := make(map[string]int)
	getTimeAccessor := func(times []float32) int {
		buf := make([]byte, len(times)*4)
		for i, t := range times {
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(t))
		}
		key := string(buf)
		if idx, ok := timeCache[key]; ok {
			return idx
		}
		idx := addFloatAccessor(times, "SCALAR", 1, true)
		timeCache[key] = idx
		return idx
	}

	type asliceGLTFSampler struct {
		Input         int    `json:"input"`
		Output        int    `json:"output"`
		Interpolation string `json:"interpolation"`
	}
	type asliceGLTFTarget struct {
		Node int    `json:"node"`
		Path string `json:"path"`
	}
	type asliceGLTFChannel struct {
		Sampler int              `json:"sampler"`
		Target  asliceGLTFTarget `json:"target"`
	}

	var (
		notes    []string
		pointers asliceSourcePointers
	)
	outAnimations := make([]map[string]json.RawMessage, 0, len(entries))
	for _, entry := range entries {
		if entry.KeepIndex >= 0 {
			outAnimations = append(outAnimations, animations[entry.KeepIndex])
			continue
		}
		clip := entry.New
		animObj := map[string]json.RawMessage{}
		if entry.ExtrasFrom >= 0 && entry.ExtrasFrom < len(animations) {
			if raw, ok := animations[entry.ExtrasFrom]["extras"]; ok {
				animObj["extras"] = raw
			}
			if raw, ok := animations[entry.ExtrasFrom]["extensions"]; ok {
				animObj["extensions"] = raw
			}
		}
		if entry.ExtrasFrom < 0 && len(entry.Extras) > 0 {
			animObj["extras"] = entry.Extras
		}
		if entry.Events != nil {
			extras, err := cevxRetimeExtras(animObj["extras"], animations, entry.Events)
			if err != nil {
				return nil, nil, fmt.Errorf("clip events: %w", err)
			}
			if extras == nil {
				delete(animObj, "extras")
			} else {
				animObj["extras"] = extras
			}
		}
		if clip.Name != "" {
			animObj["name"], _ = json.Marshal(clip.Name)
		}
		samplers := make([]asliceGLTFSampler, 0, len(clip.Channels))
		channels := make([]asliceGLTFChannel, 0, len(clip.Channels))
		for _, ch := range clip.Channels {
			inputAcc := getTimeAccessor(ch.Times)
			typ, comps := "VEC3", 3
			switch ch.Path {
			case "translation", "scale":
			case "rotation":
				typ, comps = "VEC4", 4
			case "weights":
				typ, comps = "SCALAR", 1
			}
			outputAcc := addFloatAccessor(ch.Values, typ, comps, false)
			samplers = append(samplers, asliceGLTFSampler{
				Input:         inputAcc,
				Output:        outputAcc,
				Interpolation: ch.Interpolation,
			})
			channels = append(channels, asliceGLTFChannel{
				Sampler: len(samplers) - 1,
				Target:  asliceGLTFTarget{Node: ch.Node, Path: ch.Path},
			})
		}
		ptrs, note, err := pointers.forEntry(glb, doc, entry)
		if err != nil {
			return nil, nil, fmt.Errorf("pointer channels: %w", err)
		}
		if note != "" {
			notes = append(notes, note)
		}
		animObj["samplers"], animObj["channels"] = marshalWithPointers(samplers, channels, ptrs, getTimeAccessor, addFloatAccessor)
		outAnimations = append(outAnimations, animObj)
	}

	// Trim trailing unused accessors and bufferViews so the JSON table shrinks cleanly.
	for len(accessors) > 0 && !keptAcc[len(accessors)-1] {
		accessors = accessors[:len(accessors)-1]
		keptAcc = keptAcc[:len(keptAcc)-1]
	}
	for len(bufferViews) > 0 && !keptBV[len(bufferViews)-1] {
		bufferViews = bufferViews[:len(bufferViews)-1]
		keptBV = keptBV[:len(keptBV)-1]
	}

	dummyBV := -1
	ensureDummyBV := func() int {
		if dummyBV >= 0 {
			return dummyBV
		}
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		off := len(newBin)
		newBin = append(newBin, 0, 0, 0, 0)
		bvMap := map[string]json.RawMessage{}
		bvMap["buffer"], _ = json.Marshal(0)
		bvMap["byteOffset"], _ = json.Marshal(off)
		bvMap["byteLength"], _ = json.Marshal(4)
		bufferViews = append(bufferViews, bvMap)
		keptBV = append(keptBV, true)
		dummyBV = len(bufferViews) - 1
		return dummyBV
	}
	for i := range keptBV {
		if !keptBV[i] {
			bvMap := map[string]json.RawMessage{}
			bvMap["buffer"], _ = json.Marshal(0)
			bvMap["byteOffset"], _ = json.Marshal(0)
			bvMap["byteLength"], _ = json.Marshal(min(4, len(newBin)))
			bufferViews[i] = bvMap
		}
	}
	for i := range keptAcc {
		if !keptAcc[i] {
			bvIdx := ensureDummyBV()
			accMap := map[string]json.RawMessage{}
			accMap["bufferView"], _ = json.Marshal(bvIdx)
			accMap["componentType"], _ = json.Marshal(5126)
			accMap["count"], _ = json.Marshal(1)
			accMap["type"], _ = json.Marshal("SCALAR")
			accessors[i] = accMap
		}
	}

	buffers[0]["byteLength"], _ = json.Marshal(len(newBin))
	for key, v := range map[string]any{
		"buffers":     buffers,
		"bufferViews": bufferViews,
		"accessors":   accessors,
		"animations":  outAnimations,
	} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, nil, err
		}
		doc[key] = raw
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, err
	}
	return packAnimGLB(jb, newBin), notes, nil
}
