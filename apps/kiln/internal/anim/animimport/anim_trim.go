package animimport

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
	atrmDefaultPosEps   = 1e-4
	atrmDefaultRotEps   = 0.1 // degrees
	atrmDefaultScaleEps = 1e-4
	atrmTimeEps         = 1e-6
)

// AnimTrimOptions configures TrimAnimGLB.
type AnimTrimOptions struct {
	// Clip selects a single animation clip to trim by exact name or 0-based index; empty trims all clips in the GLB.
	Clip string
	// DropOthers removes every clip but the one Clip selects from the output.
	DropOthers bool
	// Rename gives the trimmed clip a new name; it needs Clip unless the GLB has a single clip.
	Rename string
	// Auto enables automatic static lead-in and tail dead-air trimming.
	// When AutoExplicit is false and neither HasStart nor HasEnd is set, Auto defaults to true.
	Auto         bool
	AutoExplicit bool
	// Start and End define an explicit crop range [Start, End] in seconds.
	// A negative End means the clip's full duration.
	Start    float64
	HasStart bool
	End      float64
	HasEnd   bool
	// Pad is safety padding in seconds kept on each side when Auto trims dead air (>= 0).
	Pad float64
	// PosEps is the translation deviation threshold in meters (0 defaults to 1e-4).
	PosEps float64
	// RotEps is the rotation deviation threshold in degrees (0 defaults to 0.1).
	RotEps float64
	// ScaleEps is the scale and morph-weight deviation threshold (0 defaults to 1e-4).
	ScaleEps float64
	// KeepOffset preserves original keyframe timestamps instead of rebasing to t = 0.0.
	KeepOffset bool
}

// DefaultAnimTrimOptions returns the default options for TrimAnimGLB.
func DefaultAnimTrimOptions() AnimTrimOptions {
	return AnimTrimOptions{
		Auto:     true,
		PosEps:   atrmDefaultPosEps,
		RotEps:   atrmDefaultRotEps,
		ScaleEps: atrmDefaultScaleEps,
	}
}

// AnimTrimClipReport describes the trim outcome for one processed animation clip.
type AnimTrimClipReport struct {
	Clip             string  `json:"clip"`
	OriginalDuration float64 `json:"originalDuration"`
	TrimStart        float64 `json:"trimStart"`
	TrimEnd          float64 `json:"trimEnd"`
	NewDuration      float64 `json:"newDuration"`
	HeadRemoved      float64 `json:"headRemoved"`
	TailRemoved      float64 `json:"tailRemoved"`
	KeyframesBefore  int     `json:"keyframesBefore"`
	KeyframesAfter   int     `json:"keyframesAfter"`
	Channels         int     `json:"channels"`
	Trimmed          bool    `json:"trimmed"`
}

// AnimTrimReport summarizes the result of TrimAnimGLB.
type AnimTrimReport struct {
	Input           string               `json:"input"`
	Output          string               `json:"output"`
	Auto            bool                 `json:"auto"`
	KeepOffset      bool                 `json:"keepOffset"`
	Pad             float64              `json:"pad"`
	TotalAnimations int                  `json:"totalAnimations"`
	TrimmedCount    int                  `json:"trimmedCount"`
	Clips           []AnimTrimClipReport `json:"clips"`
}

type atrmSamplePoint struct {
	t float64
	v []float32
}

type atrmQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// TrimAnimGLB trims static lead-in/tail dead air and/or crops one or all animation clips in inPath
// to an exact time range, inserting interpolated boundary keyframes and rebasing timestamps to t = 0.0
// unless KeepOffset is set. All meshes, materials, skins, nodes, untouched clips, and channel
// interpolation modes are preserved, and the deterministic GLB is written atomically to outPath.
func TrimAnimGLB(inPath, outPath string, opts AnimTrimOptions) (AnimTrimReport, error) {
	var rep AnimTrimReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animtrim: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animtrim: output path is required")
	}

	if math.IsNaN(opts.Pad) || math.IsInf(opts.Pad, 0) || opts.Pad < 0 {
		return rep, fmt.Errorf("animtrim: pad must be finite and >= 0, got %v", opts.Pad)
	}
	posEps := opts.PosEps
	if posEps == 0 {
		posEps = atrmDefaultPosEps
	}
	if math.IsNaN(posEps) || math.IsInf(posEps, 0) || posEps < 0 {
		return rep, fmt.Errorf("animtrim: pos-eps must be finite and >= 0, got %v", opts.PosEps)
	}
	rotEps := opts.RotEps
	if rotEps == 0 {
		rotEps = atrmDefaultRotEps
	}
	if math.IsNaN(rotEps) || math.IsInf(rotEps, 0) || rotEps < 0 {
		return rep, fmt.Errorf("animtrim: rot-eps must be finite and >= 0, got %v", opts.RotEps)
	}
	scaleEps := opts.ScaleEps
	if scaleEps == 0 {
		scaleEps = atrmDefaultScaleEps
	}
	if math.IsNaN(scaleEps) || math.IsInf(scaleEps, 0) || scaleEps < 0 {
		return rep, fmt.Errorf("animtrim: scale-eps must be finite and >= 0, got %v", opts.ScaleEps)
	}
	if opts.HasStart && (math.IsNaN(opts.Start) || math.IsInf(opts.Start, 0) || opts.Start < 0) {
		return rep, fmt.Errorf("animtrim: start must be finite and >= 0, got %v", opts.Start)
	}
	if opts.HasEnd && (math.IsNaN(opts.End) || math.IsInf(opts.End, 0)) {
		return rep, fmt.Errorf("animtrim: end must be finite, got %v", opts.End)
	}
	if opts.HasStart && opts.HasEnd && opts.End >= 0 && opts.End < opts.Start {
		return rep, fmt.Errorf("animtrim: end (%g) must be >= start (%g)", opts.End, opts.Start)
	}

	useAuto := opts.Auto
	if !opts.AutoExplicit && !opts.HasStart && !opts.HasEnd {
		useAuto = true
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animtrim: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animtrim: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animtrim: input GLB contains no animations")
	}

	targetIdx := -1
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		targetIdx = animcore.FindClipIndex(doc, clipName)
		if targetIdx < 0 {
			return rep, diag.Usagef("animtrim: clip %q not found (available: %v)", clipName, animcore.AvailableClipNames(doc))
		}
	}

	if opts.DropOthers && targetIdx < 0 {
		return rep, errors.New("animtrim: drop-others needs a clip")
	}
	rename := strings.TrimSpace(opts.Rename)
	if rename != "" && targetIdx < 0 && len(doc.Animations) > 1 {
		return rep, errors.New("animtrim: name needs a clip when the model has more than one")
	}

	rotEpsRad := rotEps * math.Pi / 180.0
	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimTrimClipReport, 0, len(doc.Animations))
	trimmedCount := 0

	for ai, a := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			if !opts.DropOthers {
				entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			}
			continue
		}

		origDur := animcore.AtrmAnimDuration(a)
		keysBefore := atrmCountKeyframes(a)
		winStart := 0.0
		winEnd := origDur

		if opts.HasStart {
			if origDur > 0 && opts.Start > origDur+1e-5 {
				return rep, fmt.Errorf("animtrim: start (%g) exceeds clip %q duration (%.6g)", opts.Start, atrmClipDisplayName(a, ai), origDur)
			}
			winStart = math.Min(opts.Start, origDur)
		}
		if opts.HasEnd && opts.End >= 0 {
			if origDur > 0 && opts.End > origDur+1e-5 {
				return rep, fmt.Errorf("animtrim: end (%g) exceeds clip %q duration (%.6g)", opts.End, atrmClipDisplayName(a, ai), origDur)
			}
			winEnd = math.Min(opts.End, origDur)
		}
		if winEnd < winStart {
			return rep, fmt.Errorf("animtrim: end (%g) must be >= start (%g) for clip %q", winEnd, winStart, atrmClipDisplayName(a, ai))
		}

		trimStart, trimEnd := winStart, winEnd
		if useAuto && winEnd > winStart+atrmTimeEps {
			autoStart, autoEnd, hasMotion := atrmDetectActiveRange(a, winStart, winEnd, posEps, rotEpsRad, scaleEps)
			if hasMotion {
				trimStart = math.Max(winStart, autoStart-opts.Pad)
				trimEnd = math.Min(winEnd, autoEnd+opts.Pad)
				if trimEnd < trimStart {
					trimStart, trimEnd = winStart, winEnd
				}
			}
		}

		headRemoved := math.Max(0, trimStart)
		tailRemoved := math.Max(0, origDur-trimEnd)
		noOp := headRemoved <= atrmTimeEps && tailRemoved <= atrmTimeEps

		var keysAfter int
		var chCount int
		// A rename has to rewrite the clip even when the window keeps all of it.
		if noOp && rename == "" {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			keysAfter = keysBefore
			chCount = len(a.Channels)
		} else {
			cropped := atrmCropAnimation(a, trimStart, trimEnd, opts.KeepOffset)
			if rename != "" {
				cropped.Name = rename
			}
			keysAfter = atrmCountClipKeyframes(&cropped)
			chCount = len(cropped.Channels)
			c := cropped
			offset := trimStart
			if opts.KeepOffset {
				offset = 0
			}
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c,
				Events:   []animcore.AsliceEventSource{{Anim: ai, Map: animcore.CevxWindow(trimStart, trimEnd, offset)}},
				Pointers: []animcore.PointerSpan{{Anim: ai, From: trimStart, To: trimEnd, Scale: 1, At: trimStart - offset}}})
		}

		didTrim := !noOp || keysBefore != keysAfter
		if didTrim {
			trimmedCount++
		}

		name := atrmClipDisplayName(a, ai)
		if rename != "" {
			name = rename
		}
		clipReports = append(clipReports, AnimTrimClipReport{
			Clip:             name,
			OriginalDuration: animcore.R6(origDur),
			TrimStart:        animcore.R6(trimStart),
			TrimEnd:          animcore.R6(trimEnd),
			NewDuration:      animcore.R6(math.Max(0, trimEnd-trimStart)),
			HeadRemoved:      animcore.R6(headRemoved),
			TailRemoved:      animcore.R6(tailRemoved),
			KeyframesBefore:  keysBefore,
			KeyframesAfter:   keysAfter,
			Channels:         chCount,
			Trimmed:          didTrim,
		})
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animtrim: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animtrim: verify output glb: %w", err)
	}
	if err := atrmWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animtrim: write %q: %w", outPath, err)
	}

	rep = AnimTrimReport{
		Input:           inPath,
		Output:          outPath,
		Auto:            useAuto,
		KeepOffset:      opts.KeepOffset,
		Pad:             animcore.R6(opts.Pad),
		TotalAnimations: len(outDoc.Animations),
		TrimmedCount:    trimmedCount,
		Clips:           clipReports,
	}
	return rep, nil
}

// atrmDetectActiveRange scans every channel within [winStart, winEnd] for the earliest time
// where motion begins (the last static keyframe before the first deviation from the start pose)
// and the latest time where motion ends (the first static keyframe after the last deviation
// from the end pose).
func atrmDetectActiveRange(
	a gltf.Animation,
	winStart, winEnd float64,
	posEps, rotEpsRad, scaleEps float64,
) (float64, float64, bool) {
	activeStart := winEnd
	activeEnd := winStart
	hasMotion := false

	for _, ch := range a.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		pts := atrmWindowSamples(ch, winStart, winEnd)
		if len(pts) < 2 {
			continue
		}

		// Head scan: find first sample that deviates from pts[0].
		firstDev := -1
		for i := 1; i < len(pts); i++ {
			if atrmDeviates(ch.Path, pts[0].v, pts[i].v, posEps, rotEpsRad, scaleEps) {
				firstDev = i
				break
			}
		}
		if firstDev < 0 {
			continue
		}

		// Tail scan: find last sample that deviates from pts[len(pts)-1].
		lastDev := -1
		lastIdx := len(pts) - 1
		for j := lastIdx - 1; j >= 0; j-- {
			if atrmDeviates(ch.Path, pts[lastIdx].v, pts[j].v, posEps, rotEpsRad, scaleEps) {
				lastDev = j
				break
			}
		}
		if lastDev < 0 {
			continue
		}

		chStart := pts[firstDev-1].t
		chEnd := pts[lastDev+1].t
		if !hasMotion || chStart < activeStart {
			activeStart = chStart
		}
		if !hasMotion || chEnd > activeEnd {
			activeEnd = chEnd
		}
		hasMotion = true
	}

	if !hasMotion || activeEnd < activeStart {
		return winStart, winEnd, false
	}
	return activeStart, activeEnd, true
}

func atrmWindowSamples(ch gltf.AnimationChannel, winStart, winEnd float64) []atrmSamplePoint {
	pts := make([]atrmSamplePoint, 0, len(ch.Times)+2)
	pts = append(pts, atrmSamplePoint{
		t: winStart,
		v: animcore.SampleOrigChannelFlat(ch, float32(winStart)),
	})
	for k, kt := range ch.Times {
		tf := float64(kt)
		if tf <= winStart+atrmTimeEps || tf >= winEnd-atrmTimeEps {
			continue
		}
		var val []float32
		if ch.Interpolation == gltf.InterpolationCubicSpline {
			val = animcore.SampleOrigChannelFlat(ch, kt)
		} else {
			val = ch.Values[k*ch.Stride : (k+1)*ch.Stride]
		}
		pts = append(pts, atrmSamplePoint{t: tf, v: val})
	}
	if winEnd > winStart+atrmTimeEps {
		pts = append(pts, atrmSamplePoint{
			t: winEnd,
			v: animcore.SampleOrigChannelFlat(ch, float32(winEnd)),
		})
	}
	return pts
}

func atrmDeviates(path gltf.TargetPath, a, b []float32, posEps, rotEpsRad, scaleEps float64) bool {
	switch path {
	case gltf.PathTranslation:
		if len(a) < 3 || len(b) < 3 {
			return false
		}
		dx := float64(a[0]) - float64(b[0])
		dy := float64(a[1]) - float64(b[1])
		dz := float64(a[2]) - float64(b[2])
		return math.Sqrt(dx*dx+dy*dy+dz*dz) > posEps

	case gltf.PathRotation:
		if len(a) < 4 || len(b) < 4 {
			return false
		}
		qa := atrmReadQuat(a)
		qb := atrmReadQuat(b)
		dot := math.Abs(qa.X*qb.X + qa.Y*qb.Y + qa.Z*qb.Z + qa.W*qb.W)
		if dot > 1 {
			dot = 1
		}
		angle := 2.0 * math.Acos(dot)
		return angle > rotEpsRad

	case gltf.PathScale:
		if len(a) < 3 || len(b) < 3 {
			return false
		}
		dx := float64(a[0]) - float64(b[0])
		dy := float64(a[1]) - float64(b[1])
		dz := float64(a[2]) - float64(b[2])
		return math.Sqrt(dx*dx+dy*dy+dz*dz) > scaleEps

	default:
		// Morph weights or other scalar arrays.
		n := min(len(a), len(b))
		for i := 0; i < n; i++ {
			if math.Abs(float64(a[i])-float64(b[i])) > scaleEps {
				return true
			}
		}
		return false
	}
}

// atrmCropAnimation crops src to [start, end], inserting exact interpolated boundary keyframes
// and rebasing timestamps to t = 0.0 unless keepOffset is true.
func atrmCropAnimation(src gltf.Animation, start, end float64, keepOffset bool) animcore.AsliceClip {
	offset := start
	if keepOffset {
		offset = 0
	}

	channels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		stride := ch.Stride
		if ch.Interpolation == gltf.InterpolationCubicSpline && end > start+atrmTimeEps {
			channels = append(channels, atrmCropCubic(ch, start, end, offset))
			continue
		}
		interp := "LINEAR"
		if ch.Interpolation == gltf.InterpolationStep {
			interp = "STEP"
		}

		times := make([]float32, 0, len(ch.Times)+2)
		vals := make([]float32, 0, (len(ch.Times)+2)*stride)

		// Exact start boundary keyframe.
		vStart := atrmCleanSlice(animcore.SampleOrigChannelFlat(ch, float32(start)))
		times = append(times, atrmCleanZero(float32(start-offset)))
		vals = append(vals, vStart...)

		// Strictly interior keyframes.
		for k, kt := range ch.Times {
			tf := float64(kt)
			if tf <= start+atrmTimeEps || tf >= end-atrmTimeEps {
				continue
			}
			times = append(times, atrmCleanZero(float32(tf-offset)))
			if ch.Interpolation == gltf.InterpolationCubicSpline {
				vals = append(vals, atrmCleanSlice(animcore.SampleOrigChannelFlat(ch, kt))...)
			} else {
				vals = append(vals, atrmCleanSlice(ch.Values[k*stride:(k+1)*stride])...)
			}
		}

		// Exact end boundary keyframe when the cropped span is non-zero.
		if end > start+atrmTimeEps {
			vEnd := atrmCleanSlice(animcore.SampleOrigChannelFlat(ch, float32(end)))
			times = append(times, atrmCleanZero(float32(end-offset)))
			vals = append(vals, vEnd...)
		}

		if ch.Path == gltf.PathRotation {
			atrmUnwrapQuats(vals)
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

// atrmBakeFPS is how often atrmCropCubic samples a rotation it cannot cut into keys.
const atrmBakeFPS = 60

// atrmCropCubic crops a CUBICSPLINE channel with its tangents, so the curve between the keys stays as it was. A rotation cut between keys has no such key (animslice.CropCurve) and becomes LINEAR keys at atrmBakeFPS.
func atrmCropCubic(ch gltf.AnimationChannel, start, end, offset float64) animcore.AsliceChannel {
	out := animcore.AsliceChannel{Node: ch.TargetNode, Path: string(ch.Path), Interpolation: "CUBICSPLINE", Stride: ch.Stride}
	times, values, ok := animslice.CropCurve(ch, float32(start), float32(end))
	if !ok {
		out.Interpolation = "LINEAR"
		for _, t := range animcore.FrameTimes(end-start, atrmBakeFPS) {
			times = append(times, float32(start+t))
			values = append(values, animcore.SampleOrigChannelFlat(ch, float32(start+t))...)
		}
		if ch.Path == gltf.PathRotation {
			atrmUnwrapQuats(values)
		}
	}
	for i, t := range times {
		times[i] = atrmCleanZero(float32(float64(t) - offset))
	}
	out.Times, out.Values = times, atrmCleanSlice(values)
	return out
}

func atrmCountKeyframes(a gltf.Animation) int {
	total := 0
	for _, ch := range a.Channels {
		total += len(ch.Times)
	}
	return total
}

func atrmCountClipKeyframes(c *animcore.AsliceClip) int {
	total := 0
	for _, ch := range c.Channels {
		total += len(ch.Times)
	}
	return total
}

func atrmClipDisplayName(a gltf.Animation, idx int) string {
	if a.Name != "" {
		return a.Name
	}
	return fmt.Sprintf("#%d", idx)
}

func atrmReadQuat(v []float32) atrmQuat {
	q := atrmQuat{
		X: float64(v[0]),
		Y: float64(v[1]),
		Z: float64(v[2]),
		W: float64(v[3]),
	}
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return atrmQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return atrmQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func atrmUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = atrmCleanZero(-vals[i])
			vals[i+1] = atrmCleanZero(-vals[i+1])
			vals[i+2] = atrmCleanZero(-vals[i+2])
			vals[i+3] = atrmCleanZero(-vals[i+3])
		}
	}
}

func atrmCleanSlice(src []float32) []float32 {
	out := slices.Clone(src)
	for i, v := range out {
		out[i] = atrmCleanZero(v)
	}
	return out
}

func atrmCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func atrmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animtrim-*.tmp")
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
