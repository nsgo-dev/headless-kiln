package animimport

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// AnimSplitRange defines one named animation clip range [Start, End] in seconds.
type AnimSplitRange struct {
	Name  string  `json:"name"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// AnimSplitOptions configures SplitAnimGLB.
type AnimSplitOptions struct {
	// SourceClip names the source animation clip in the GLB; empty selects the first animation.
	SourceClip string
	// Ranges lists the named time ranges to extract from SourceClip.
	Ranges []AnimSplitRange
	// KeepSource retains the original monolithic clip alongside the newly split clips.
	KeepSource bool
	// ZeroStart shifts each split clip's timestamps by -Start so it begins at t = 0.0.
	ZeroStart bool
}

// DefaultAnimSplitOptions returns the default options for SplitAnimGLB.
func DefaultAnimSplitOptions() AnimSplitOptions {
	return AnimSplitOptions{
		ZeroStart: true,
	}
}

// AnimSplitClipInfo summarizes one split animation clip produced by SplitAnimGLB.
type AnimSplitClipInfo struct {
	Name      string  `json:"name"`
	Start     float64 `json:"start"`
	End       float64 `json:"end"`
	Duration  float64 `json:"duration"`
	Channels  int     `json:"channels"`
	Keyframes int     `json:"keyframes"`
}

// AnimSplitReport summarizes the result of SplitAnimGLB.
type AnimSplitReport struct {
	Input           string              `json:"input"`
	Output          string              `json:"output"`
	SourceClip      string              `json:"sourceClip"`
	ClipsCreated    int                 `json:"clipsCreated"`
	TotalAnimations int                 `json:"totalAnimations"`
	Clips           []AnimSplitClipInfo `json:"clips"`
}

// ParseAnimSplitRanges parses a comma-separated list of "name:start-end" clip ranges in seconds,
// e.g. "idle:0-1.2,walk:1.2-2.0,attack:2.0-2.8".
func ParseAnimSplitRanges(spec string) ([]AnimSplitRange, error) {
	return asplParseRanges(spec, 1.0, "time")
}

// ParseAnimSplitFrames parses a comma-separated list of "name:start-end" frame ranges at fps
// (e.g. "idle:0-36,walk:36-60" at 30 fps) and converts them into second-based AnimSplitRanges.
func ParseAnimSplitFrames(spec string, fps float64) ([]AnimSplitRange, error) {
	if math.IsNaN(fps) || math.IsInf(fps, 0) || fps <= 0 {
		return nil, fmt.Errorf("fps must be finite and > 0, got %v", fps)
	}
	return asplParseRanges(spec, fps, "frame")
}

func asplParseRanges(spec string, divisor float64, unit string) ([]AnimSplitRange, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, errors.New("empty split range specification")
	}
	parts := strings.Split(spec, ",")
	out := make([]AnimSplitRange, 0, len(parts))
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
			return nil, fmt.Errorf("invalid %s range %q in split entry %q (want start-end)", unit, rangeStr, entry)
		}
		startStr := strings.TrimSpace(rangeStr[:dash])
		endStr := strings.TrimSpace(rangeStr[dash+1:])
		startVal, err := strconv.ParseFloat(startStr, 64)
		if err != nil || math.IsNaN(startVal) || math.IsInf(startVal, 0) {
			return nil, fmt.Errorf("invalid start %s %q in split entry %q", unit, startStr, entry)
		}
		endVal, err := strconv.ParseFloat(endStr, 64)
		if err != nil || math.IsNaN(endVal) || math.IsInf(endVal, 0) {
			return nil, fmt.Errorf("invalid end %s %q in split entry %q", unit, endStr, entry)
		}
		if startVal < 0 {
			return nil, fmt.Errorf("start %s must be >= 0 in split entry %q, got %g", unit, entry, startVal)
		}
		if endVal <= startVal {
			return nil, fmt.Errorf("end %s (%g) must be greater than start %s (%g) in split entry %q", unit, endVal, unit, startVal, entry)
		}
		out = append(out, AnimSplitRange{
			Name:  name,
			Start: startVal / divisor,
			End:   endVal / divisor,
		})
	}
	return out, nil
}

// SplitAnimGLB splits a monolithic animation timeline in inPath into multiple named glTF animation
// clips using exact boundary interpolation (linear lerp for translation/scale/weights, shortest-arc
// normalized SLERP for rotation), preserving all meshes, skins, materials, node hierarchy, and
// untouched animations, and writes the resulting deterministic GLB atomically to outPath.
func SplitAnimGLB(inPath, outPath string, opts AnimSplitOptions) (AnimSplitReport, error) {
	var rep AnimSplitReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animsplit: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animsplit: output path is required")
	}
	if len(opts.Ranges) == 0 {
		return rep, errors.New("animsplit: at least one split range is required")
	}
	for i, r := range opts.Ranges {
		if strings.TrimSpace(r.Name) == "" {
			return rep, fmt.Errorf("animsplit: range[%d] name must not be empty", i)
		}
		if math.IsNaN(r.Start) || math.IsInf(r.Start, 0) || r.Start < 0 {
			return rep, fmt.Errorf("animsplit: range %q start must be finite and >= 0, got %v", r.Name, r.Start)
		}
		if math.IsNaN(r.End) || math.IsInf(r.End, 0) || r.End <= r.Start {
			return rep, fmt.Errorf("animsplit: range %q end (%g) must be > start (%g)", r.Name, r.End, r.Start)
		}
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animsplit: read %q: %w", inPath, err)
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animsplit: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animsplit: input GLB contains no animations")
	}

	targetIdx := 0
	if strings.TrimSpace(opts.SourceClip) != "" {
		targetIdx = animcore.FindAnimationIndex(doc, opts.SourceClip)
		if targetIdx < 0 {
			return rep, fmt.Errorf("animsplit: clip %q not found (available: %v)", opts.SourceClip, animcore.AvailableClipNames(doc))
		}
	}

	srcAnim := doc.Animations[targetIdx]
	srcDur := asplAnimDuration(srcAnim)
	const eps = 1e-5

	for _, r := range opts.Ranges {
		if srcDur > 0 && r.End > srcDur+eps {
			return rep, fmt.Errorf("animsplit: range %q end (%g) exceeds clip %q duration (%.6g)", r.Name, r.End, srcAnim.Name, srcDur)
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+len(opts.Ranges))
	clipInfos := make([]AnimSplitClipInfo, 0, len(opts.Ranges))

	for ai := range doc.Animations {
		if ai != targetIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}
		if opts.KeepSource {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		}
		starts := make([]float64, len(opts.Ranges))
		for i, r := range opts.Ranges {
			starts[i] = r.Start
		}
		for _, r := range opts.Ranges {
			name := strings.TrimSpace(r.Name)
			sliced := asplSliceAnimation(srcAnim, name, r.Start, r.End, opts.ZeroStart)
			c := sliced
			offset := 0.0
			at := r.Start
			if opts.ZeroStart {
				offset = r.Start
				at = 0
			}
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &c,
				Events:   []animcore.AsliceEventSource{{Anim: ai, Map: animcore.CevxSplitWindow(starts, r.Start, r.End, offset)}},
				Pointers: []animcore.PointerSpan{{Anim: ai, From: r.Start, To: r.End, Scale: 1, At: at}}})
			clipInfos = append(clipInfos, AnimSplitClipInfo{
				Name:      name,
				Start:     animcore.R6(r.Start),
				End:       animcore.R6(r.End),
				Duration:  animcore.R6(r.End - r.Start),
				Channels:  len(c.Channels),
				Keyframes: asplMaxKeyframes(&c),
			})
		}
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animsplit: repack glb: %w", err)
	}
	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animsplit: verify output glb: %w", err)
	}
	if err := asplWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animsplit: write %q: %w", outPath, err)
	}

	rep = AnimSplitReport{
		Input:           inPath,
		Output:          outPath,
		SourceClip:      srcAnim.Name,
		ClipsCreated:    len(clipInfos),
		TotalAnimations: len(outDoc.Animations),
		Clips:           clipInfos,
	}
	return rep, nil
}

func asplAnimDuration(a gltf.Animation) float64 {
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

func asplMaxKeyframes(c *animcore.AsliceClip) int {
	maxKeys := 0
	for _, ch := range c.Channels {
		if len(ch.Times) > maxKeys {
			maxKeys = len(ch.Times)
		}
	}
	return maxKeys
}

// asplSliceAnimation extracts [start, end] from src with exact boundary interpolation
// (linear lerp for translation/scale/weights, shortest-arc normalized SLERP for rotation).
// When zeroStart is true, timestamps are shifted by -start so the clip begins at t = 0.0.
func asplSliceAnimation(src gltf.Animation, name string, start, end float64, zeroStart bool) animcore.AsliceClip {
	const eps = 1e-6
	offset := 0.0
	if zeroStart {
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
		vStart := animcore.SampleOrigChannelFlat(ch, float32(start))
		times = append(times, float32(start-offset))
		vals = append(vals, vStart...)

		// Strictly interior keyframes.
		for k, kt := range ch.Times {
			tf := float64(kt)
			if tf <= start+eps || tf >= end-eps {
				continue
			}
			times = append(times, float32(tf-offset))
			if ch.Interpolation == gltf.InterpolationCubicSpline {
				vals = append(vals, animcore.SampleOrigChannelFlat(ch, kt)...)
			} else {
				vals = append(vals, ch.Values[k*stride:(k+1)*stride]...)
			}
		}

		// Exact end boundary keyframe.
		vEnd := animcore.SampleOrigChannelFlat(ch, float32(end))
		times = append(times, float32(end-offset))
		vals = append(vals, vEnd...)

		if ch.Path == gltf.PathRotation {
			animcore.NormalizeAndUnwrapQuats(vals)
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
		Name:     name,
		Channels: channels,
	}
}

func asplWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animsplit-*.tmp")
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

// Marker conventions AnimSplitMarkerRanges reads from a clip's events.
const (
	// AnimSplitMarkersStart starts a clip at each marker, running to the next marker or the clip's end.
	AnimSplitMarkersStart = "start"
	// AnimSplitMarkersPairs bounds each clip <name> by a <name>_start and a <name>_end marker.
	AnimSplitMarkersPairs = "pairs"
)

type asplMarker struct {
	name string
	time float64
}

// AnimSplitMarkerRanges turns the markers of sourceClip, its clip events, into split ranges under mode. Names, when set, picks the markers (start) or clip names (pairs) to use, each of which must be present; other events are not cuts and move with the clip that holds them. In start mode a marker on the clip's last key only ends the clip before it, and time before the first marker belongs to no clip; in pairs mode gaps between pairs are skipped.
func AnimSplitMarkerRanges(doc *gltf.Document, sourceClip, mode string, names []string) ([]AnimSplitRange, error) {
	if mode != AnimSplitMarkersStart && mode != AnimSplitMarkersPairs {
		return nil, fmt.Errorf("marker mode must be %s or %s, got %q", AnimSplitMarkersStart, AnimSplitMarkersPairs, mode)
	}
	if len(doc.Animations) == 0 {
		return nil, errors.New("input GLB contains no animations")
	}
	ai := 0
	if strings.TrimSpace(sourceClip) != "" {
		if ai = animcore.FindAnimationIndex(doc, sourceClip); ai < 0 {
			return nil, fmt.Errorf("clip %q not found (available: %v)", sourceClip, animcore.AvailableClipNames(doc))
		}
	}
	src := doc.Animations[ai]
	_, events, err := animcore.CevxParseExtras(src.Extras)
	if err != nil {
		return nil, fmt.Errorf("clip %q: %w", src.Name, err)
	}
	animcore.CevxSort(events)
	var markers []asplMarker
	for _, e := range events {
		// The same marker under both "events" and "nsgo_events" is one cut.
		if slices.ContainsFunc(markers, func(m asplMarker) bool { return m.name == e.Name && math.Abs(m.time-e.Time) <= animcore.CevxTimeEps }) {
			continue
		}
		markers = append(markers, asplMarker{e.Name, e.Time})
	}
	if len(markers) == 0 {
		return nil, fmt.Errorf("clip %q has no markers; add them with kiln clip events -add", src.Name)
	}
	dur := asplAnimDuration(src)
	if mode == AnimSplitMarkersStart {
		return asplStartRanges(src.Name, markers, names, dur)
	}
	return asplPairRanges(src.Name, markers, names)
}

func asplMarkerNames(markers []asplMarker) []string {
	var out []string
	for _, m := range markers {
		if !slices.Contains(out, m.name) {
			out = append(out, m.name)
		}
	}
	return out
}

func asplStartRanges(clip string, markers []asplMarker, names []string, dur float64) ([]AnimSplitRange, error) {
	if len(names) > 0 {
		for _, n := range names {
			if !slices.ContainsFunc(markers, func(m asplMarker) bool { return m.name == n }) {
				return nil, fmt.Errorf("clip %q has no marker %q (markers: %v)", clip, n, asplMarkerNames(markers))
			}
		}
		markers = slices.DeleteFunc(slices.Clone(markers), func(m asplMarker) bool { return !slices.Contains(names, m.name) })
	}
	var out []AnimSplitRange
	for i, m := range markers {
		if i > 0 && m.time-markers[i-1].time <= animcore.CevxTimeEps {
			return nil, fmt.Errorf("markers %q and %q are both at %gs, so the clip between them is empty", markers[i-1].name, m.name, animcore.R6(m.time))
		}
		if slices.ContainsFunc(markers[:i], func(p asplMarker) bool { return p.name == m.name }) {
			return nil, fmt.Errorf("marker %q appears more than once, so it cannot name one clip", m.name)
		}
		end := dur
		if i+1 < len(markers) {
			end = markers[i+1].time
		}
		if end-m.time <= animcore.CevxTimeEps {
			// Only the last marker can sit on the last key: it closes the take rather than starting a clip.
			continue
		}
		out = append(out, AnimSplitRange{Name: m.name, Start: animcore.R6(m.time), End: animcore.R6(end)})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("clip %q has markers only on its last key, so no clip starts at one", clip)
	}
	return out, nil
}

func asplPairRanges(clip string, markers []asplMarker, names []string) ([]AnimSplitRange, error) {
	type bound struct {
		start, end []float64
	}
	pairs := map[string]*bound{}
	var order []string
	for _, m := range markers {
		base, isStart := strings.CutSuffix(m.name, "_start")
		isEnd := false
		if !isStart {
			base, isEnd = strings.CutSuffix(m.name, "_end")
		}
		if (!isStart && !isEnd) || base == "" {
			continue
		}
		b := pairs[base]
		if b == nil {
			b = &bound{}
			pairs[base] = b
			order = append(order, base)
		}
		if isStart {
			b.start = append(b.start, m.time)
		} else {
			b.end = append(b.end, m.time)
		}
	}
	if len(names) > 0 {
		for _, n := range names {
			if pairs[n] == nil {
				return nil, fmt.Errorf("clip %q has no %s_start or %s_end marker (markers: %v)", clip, n, n, asplMarkerNames(markers))
			}
		}
		order = slices.DeleteFunc(order, func(n string) bool { return !slices.Contains(names, n) })
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("clip %q has no <name>_start/<name>_end marker pairs (markers: %v)", clip, asplMarkerNames(markers))
	}
	out := make([]AnimSplitRange, 0, len(order))
	for _, n := range order {
		b := pairs[n]
		switch {
		case len(b.start) == 0:
			return nil, fmt.Errorf("marker %s_end has no %s_start", n, n)
		case len(b.end) == 0:
			return nil, fmt.Errorf("marker %s_start has no %s_end", n, n)
		case len(b.start) > 1 || len(b.end) > 1:
			return nil, fmt.Errorf("clip %q is marked more than once; give each take its own name", n)
		case b.end[0]-b.start[0] <= animcore.CevxTimeEps:
			return nil, fmt.Errorf("marker %s_end (%gs) must come after %s_start (%gs)", n, animcore.R6(b.end[0]), n, animcore.R6(b.start[0]))
		}
		out = append(out, AnimSplitRange{Name: n, Start: animcore.R6(b.start[0]), End: animcore.R6(b.end[0])})
	}
	slices.SortStableFunc(out, func(a, b AnimSplitRange) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), strings.Compare(a.Name, b.Name))
	})
	return out, nil
}
