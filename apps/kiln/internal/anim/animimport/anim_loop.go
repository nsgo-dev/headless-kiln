package animimport

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	aloopDefaultBlendPct   = 0.2
	aloopMinBlendPct       = 0.05
	aloopMaxBlendPct       = 0.5
	aloopPosSeamlessTol    = 1e-4
	aloopRotSeamlessDegTol = 1e-2
	aloopModeOffset        = "offset"
)

// AnimLoopOptions configures CloseAnimLoop, the Blender F-Curve cyclic loop
// seam-closer and cycle repeater for glTF animations.
type AnimLoopOptions struct {
	// Clip selects the target animation clip by exact name or 0-based index; when empty, the first clip is selected.
	Clip string
	// All targets every clip in the GLB; it excludes Clip and works with CloseAnimLoops only.
	All bool
	// Mode picks how the seam is closed: "offset" (default) spreads the start/end delta over the tail window with a cosine ease and keeps the motion's shape; "tail" blends the tail window's keys toward the start pose; "symmetric" moves both ends to their midpoint, blending half the window at each end; "snap" sets the last key to the first; "stride" samples a rig's whole pose at FPS and eases it into the first with the speeds matched across the seam, keeping a travelling clip's root motion and its feet planted.
	Mode string
	// KeepRootTranslation leaves the translation channels of root nodes (or of RootNode) open so root-motion travel is not pulled back.
	KeepRootTranslation bool
	// RootNode names the node KeepRootTranslation keeps; empty means every node without a parent.
	RootNode string
	// BlendPct is the fraction of clip duration at the tail over which the start/end pose
	// delta is smoothly distributed (0.05..0.5; 0 defaults to 0.2).
	BlendPct float64
	// Cycles is the number of seamless loop repetitions to emit (>= 1; 0 defaults to 1).
	Cycles int
	// FPS optionally resamples the clip uniformly at the given frame rate (> 0);
	// 0 preserves original keyframe timestamps while ensuring exact t=0 and t=duration keys.
	FPS float64
	// BlendSec is the length of the stride mode's blend in seconds, in place of BlendPct; with both 0 it is a quarter of the clip. Anchor holds a planted foot in place through it: auto, left or right, or hips for none. Map maps the humanoid roles to the rig's bones; nil infers them.
	BlendSec float64
	Anchor   string
	Map      *anim3d.BoneMap
	// Check audits seam errors only without modifying or repacking the GLB.
	Check bool
}

// AnimLoopReport summarizes loop seam error before and after closing, plus cycle metadata.
type AnimLoopReport struct {
	Clip                string  `json:"clip"`
	Mode                string  `json:"mode,omitempty"`
	DurationBefore      float64 `json:"durationBefore"`
	DurationAfter       float64 `json:"durationAfter"`
	Cycles              int     `json:"cycles"`
	BlendPct            float64 `json:"blendPct"`
	ChannelsProcessed   int     `json:"channelsProcessed"`
	MaxPosSeamErrBefore float64 `json:"maxPosSeamErrBefore"`
	MaxPosSeamErrAfter  float64 `json:"maxPosSeamErrAfter"`
	MaxRotSeamDegBefore float64 `json:"maxRotSeamDegBefore"`
	MaxRotSeamDegAfter  float64 `json:"maxRotSeamDegAfter"`
	IsSeamlessBefore    bool    `json:"isSeamlessBefore"`
	IsSeamlessAfter     bool    `json:"isSeamlessAfter"`
	// Travel is the root motion in metres a stride loop keeps over each cycle, which its seam errors leave out, and Anchor the foot it held, or hips.
	Travel float64 `json:"travel,omitempty"`
	Anchor string  `json:"anchor,omitempty"`
}

type aloopQuat struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

// CheckAnimLoop audits loop seam errors for the target animation clip without modifying the GLB.
func CheckAnimLoop(glb []byte, opts AnimLoopOptions) (AnimLoopReport, error) {
	opts.Check = true
	_, rep, err := CloseAnimLoop(glb, opts)
	return rep, err
}

// CloseAnimLoop audits and optionally closes loop seams in a target glTF animation clip by
// smoothly distributing the start/end pose delta across the clip's tail blend window using
// a cosine ease, optionally repeating the seamless cycle N times while preserving all meshes,
// materials, skins, node hierarchies, and untouched animation clips.
func CloseAnimLoop(glb []byte, opts AnimLoopOptions) ([]byte, AnimLoopReport, error) {
	if opts.All {
		return nil, AnimLoopReport{}, errors.New("animloop: CloseAnimLoop closes one clip; use CloseAnimLoops for all")
	}
	out, reps, err := CloseAnimLoops(glb, opts)
	if err != nil {
		return nil, AnimLoopReport{}, err
	}
	return out, reps[0], nil
}

// CloseAnimLoops is CloseAnimLoop for every clip opts selects, which is all of them when opts.All is set; it returns one report per closed clip in clip order.
func CloseAnimLoops(glb []byte, opts AnimLoopOptions) ([]byte, []AnimLoopReport, error) {
	var rep []AnimLoopReport

	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	switch mode {
	case "":
		mode = aloopModeOffset
	case aloopModeOffset, "tail", "symmetric", "snap", aloopModeStride:
	default:
		return nil, rep, fmt.Errorf("animloop: unknown mode %q (want offset, tail, symmetric, snap or stride)", opts.Mode)
	}
	if opts.All && strings.TrimSpace(opts.Clip) != "" {
		return nil, rep, errors.New("animloop: all and clip are mutually exclusive")
	}

	blendPct := opts.BlendPct
	if blendPct == 0 && mode != aloopModeStride {
		blendPct = aloopDefaultBlendPct
	}
	if math.IsNaN(blendPct) || math.IsInf(blendPct, 0) || (blendPct != 0 && blendPct < aloopMinBlendPct) || blendPct > aloopMaxBlendPct {
		return nil, rep, fmt.Errorf("animloop: blend-pct must be between %g and %g, got %v", aloopMinBlendPct, aloopMaxBlendPct, opts.BlendPct)
	}

	cycles := opts.Cycles
	if cycles == 0 {
		cycles = 1
	}
	if cycles < 1 {
		return nil, rep, fmt.Errorf("animloop: cycles must be >= 1, got %d", opts.Cycles)
	}

	if math.IsNaN(opts.FPS) || math.IsInf(opts.FPS, 0) || opts.FPS < 0 {
		return nil, rep, fmt.Errorf("animloop: fps must be finite and >= 0, got %v", opts.FPS)
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animloop: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animloop: input GLB contains no animations")
	}

	targets := []int{0}
	if opts.All {
		targets = targets[:0]
		for ai := range doc.Animations {
			targets = append(targets, ai)
		}
	} else if clipFilter := strings.TrimSpace(opts.Clip); clipFilter != "" {
		targetIdx := animcore.FindClipIndex(doc, clipFilter)
		if targetIdx < 0 {
			return nil, rep, diag.Usagef("animloop: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
		targets[0] = targetIdx
	}
	rootNode := strings.TrimSpace(opts.RootNode)
	keep := func(ch animcore.AsliceChannel) bool {
		if !opts.KeepRootTranslation || ch.Path != string(gltf.PathTranslation) || ch.Node < 0 || ch.Node >= len(doc.Nodes) {
			return false
		}
		if rootNode != "" {
			return strings.EqualFold(strings.TrimSpace(doc.Nodes[ch.Node].Name), rootNode)
		}
		return doc.Nodes[ch.Node].Parent < 0
	}
	reportMode := ""
	if mode != aloopModeOffset {
		reportMode = mode
	}

	closedByAnim := make(map[int]animcore.AsliceAnimEntry, len(targets))
	for _, targetIdx := range targets {
		srcAnim := doc.Animations[targetIdx]
		extracted := animslice.AsliceExtractClip(srcAnim)
		durBefore := animslice.AsliceClipDuration(&extracted)
		maxPosBefore, maxRotBefore := aloopMeasureSeam(&extracted, durBefore)
		seamlessBefore := aloopIsSeamless(maxPosBefore, maxRotBefore)

		r := AnimLoopReport{
			Clip:                srcAnim.Name,
			Mode:                reportMode,
			DurationBefore:      animcore.R6(durBefore),
			DurationAfter:       animcore.R6(durBefore),
			Cycles:              cycles,
			BlendPct:            animcore.R6(blendPct),
			ChannelsProcessed:   len(extracted.Channels),
			MaxPosSeamErrBefore: animcore.R6(maxPosBefore),
			MaxPosSeamErrAfter:  animcore.R6(maxPosBefore),
			MaxRotSeamDegBefore: animcore.R6(maxRotBefore),
			MaxRotSeamDegAfter:  animcore.R6(maxRotBefore),
			IsSeamlessBefore:    seamlessBefore,
			IsSeamlessAfter:     seamlessBefore,
		}
		if opts.Check {
			rep = append(rep, r)
			continue
		}

		if mode == aloopModeStride {
			entry, err := aloopStrideEntry(doc, targetIdx, durBefore, cycles, opts, &r)
			if err != nil {
				return nil, rep, err
			}
			for k := 0; cycles > 1 && k < cycles; k++ {
				entry.Pointers = append(entry.Pointers, animcore.PointerSpan{Anim: targetIdx, From: 0, To: durBefore, Scale: 1, At: float64(k) * durBefore})
			}
			closedByAnim[targetIdx] = entry
			rep = append(rep, r)
			continue
		}

		closed := aloopCloseClip(srcAnim, extracted, durBefore, blendPct, opts.FPS, cycles, mode, keep)
		durAfter := animslice.AsliceClipDuration(&closed)
		maxPosAfter, maxRotAfter := aloopMeasureSeam(&closed, durAfter)

		entry := animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: targetIdx, New: &closed, Events: aloopCycleEvents(targetIdx, durBefore, cycles)}
		for k := 0; cycles > 1 && k < cycles; k++ {
			entry.Pointers = append(entry.Pointers, animcore.PointerSpan{Anim: targetIdx, From: 0, To: durBefore, Scale: 1, At: float64(k) * durBefore})
		}
		closedByAnim[targetIdx] = entry

		r.DurationAfter = animcore.R6(durAfter)
		r.ChannelsProcessed = len(closed.Channels)
		r.MaxPosSeamErrAfter = animcore.R6(maxPosAfter)
		r.MaxRotSeamDegAfter = animcore.R6(maxRotAfter)
		r.IsSeamlessAfter = aloopIsSeamless(maxPosAfter, maxRotAfter)
		rep = append(rep, r)
	}
	if opts.Check {
		return nil, rep, nil
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	for ai := range doc.Animations {
		if entry, ok := closedByAnim[ai]; ok {
			entries = append(entries, entry)
			continue
		}
		entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
	}

	outGLB, err := animslice.AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animloop: repack glb: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animloop: verify output glb: %w", err)
	}
	return outGLB, rep, nil
}

func aloopIsSeamless(maxPosErr, maxRotDeg float64) bool {
	return maxPosErr <= aloopPosSeamlessTol && maxRotDeg <= aloopRotSeamlessDegTol
}

func aloopMeasureSeam(clip *animcore.AsliceClip, duration float64) (maxPosErr, maxRotDeg float64) {
	if duration <= 0 {
		return 0, 0
	}
	for _, ch := range clip.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		vStart := animcore.EvalFlatChannel(ch.Path, ch.Interpolation, ch.Times, ch.Values, ch.Stride, 0)
		vEnd := animcore.EvalFlatChannel(ch.Path, ch.Interpolation, ch.Times, ch.Values, ch.Stride, float32(duration))
		if ch.Path == "rotation" {
			deg := aloopQuatAngleDeg(aloopReadQuat(vStart, 0), aloopReadQuat(vEnd, 0))
			if deg > maxRotDeg {
				maxRotDeg = deg
			}
			continue
		}
		var sumSq float64
		for i := 0; i < ch.Stride && i < len(vStart) && i < len(vEnd); i++ {
			d := float64(vEnd[i]) - float64(vStart[i])
			sumSq += d * d
		}
		dist := math.Sqrt(sumSq)
		if dist > maxPosErr {
			maxPosErr = dist
		}
	}
	return maxPosErr, maxRotDeg
}

// aloopCycleEvents repeats the clip's events in every cycle when the loop is unrolled into several; a marker on the seam fires once between two cycles. A single cycle keeps the events as they are, since closing the seam moves no keys in time.
func aloopCycleEvents(ai int, duration float64, cycles int) []animcore.AsliceEventSource {
	if cycles <= 1 || duration <= 0 {
		return nil
	}
	out := make([]animcore.AsliceEventSource, cycles)
	for c := range cycles {
		out[c] = animcore.AsliceEventSource{Anim: ai, Map: animcore.CevxWindow(0, duration, -float64(c)*duration)}
	}
	return out
}

// aloopCloseClip closes every channel of the clip by mode, except those keep picks, and repeats the result cycles times.
func aloopCloseClip(src gltf.Animation, extracted animcore.AsliceClip, duration, blendPct, fps float64, cycles int, mode string, keep func(animcore.AsliceChannel) bool) animcore.AsliceClip {
	if duration <= 0 {
		return extracted
	}

	tStart := duration * (1.0 - blendPct)
	window := duration - tStart

	outChannels := make([]animcore.AsliceChannel, 0, len(extracted.Channels))
	srcIdx := 0
	for _, ch := range extracted.Channels {
		// Match corresponding source gltf channel for cubic-spline-accurate resampling if needed.
		var origCh *gltf.AnimationChannel
		for srcIdx < len(src.Channels) {
			cand := &src.Channels[srcIdx]
			srcIdx++
			if len(cand.Times) == 0 || cand.Stride <= 0 {
				continue
			}
			origCh = cand
			break
		}

		// Only offset mode needs the extra keys aloopPrepareChannelSamples adds at and inside the tail window; a window start at the clip end adds none.
		sampleStart := duration
		if mode == aloopModeOffset {
			sampleStart = tStart
		}
		times, vals := aloopPrepareChannelSamples(ch, origCh, duration, sampleStart, fps)
		switch {
		case keep(ch):
		case mode == aloopModeOffset:
			aloopBlendChannelTail(ch.Path, ch.Stride, times, vals, tStart, window)
		default:
			fixed, _ := animslice.FixLoopChannel(animcore.AsliceChannel{Node: ch.Node, Path: ch.Path, Interpolation: ch.Interpolation, Times: times, Values: vals, Stride: ch.Stride}, mode, blendPct)
			vals = fixed.Values
		}
		if cycles > 1 {
			times, vals = aloopRepeatChannel(ch.Path, ch.Stride, times, vals, duration, cycles, keep(ch))
		}
		if ch.Path == "rotation" {
			aloopUnwrapQuats(vals)
		}
		outChannels = append(outChannels, animcore.AsliceChannel{
			Node:          ch.Node,
			Path:          ch.Path,
			Interpolation: ch.Interpolation,
			Times:         times,
			Values:        vals,
			Stride:        ch.Stride,
		})
	}

	return animcore.AsliceClip{
		Name:     extracted.Name,
		Channels: outChannels,
	}
}

func aloopPrepareChannelSamples(ch animcore.AsliceChannel, origCh *gltf.AnimationChannel, duration, tStart, fps float64) ([]float32, []float32) {
	stride := ch.Stride
	sampleAt := func(t float32) []float32 {
		if origCh != nil && origCh.Interpolation == gltf.InterpolationCubicSpline {
			return animcore.SampleOrigChannelFlat(*origCh, t)
		}
		return animcore.EvalFlatChannel(ch.Path, ch.Interpolation, ch.Times, ch.Values, stride, t)
	}

	var times []float32
	if fps > 0 {
		steps := max(1, int(math.Round(duration*fps)))
		times = make([]float32, steps+1)
		for k := 0; k <= steps; k++ {
			if k == steps {
				times[k] = float32(duration)
			} else {
				times[k] = float32(float64(k) * duration / float64(steps))
			}
		}
	} else {
		const eps = 1e-5
		times = make([]float32, 0, len(ch.Times)+6)
		times = append(times, 0)
		hasBlendStart := false
		tailInteriorCount := 0
		for _, kt := range ch.Times {
			tf := float64(kt)
			if tf <= eps || tf >= duration-eps {
				continue
			}
			if math.Abs(tf-tStart) <= eps {
				hasBlendStart = true
			}
			if tf > tStart+eps && tf < duration-eps {
				tailInteriorCount++
			}
			times = append(times, kt)
		}
		if !hasBlendStart && tStart > eps && tStart < duration-eps {
			times = append(times, float32(tStart))
		}
		if tailInteriorCount == 0 && duration-tStart > 4*eps {
			// Insert smooth intermediate cosine-ease samples when no original keys fall inside the tail window.
			for _, frac := range []float64{0.25, 0.5, 0.75} {
				times = append(times, float32(tStart+frac*(duration-tStart)))
			}
		}
		times = append(times, float32(duration))
		slices.Sort(times)
		times = aloopDedupTimes(times, eps)
	}

	vals := make([]float32, 0, len(times)*stride)
	for _, t := range times {
		vals = append(vals, sampleAt(t)...)
	}
	if ch.Path == "rotation" {
		aloopUnwrapQuats(vals)
	}
	return times, vals
}

func aloopDedupTimes(sorted []float32, eps float64) []float32 {
	if len(sorted) <= 1 {
		return sorted
	}
	out := make([]float32, 0, len(sorted))
	out = append(out, sorted[0])
	for i := 1; i < len(sorted); i++ {
		if float64(sorted[i])-float64(out[len(out)-1]) > eps {
			out = append(out, sorted[i])
		} else if i == len(sorted)-1 {
			// Always preserve exact end timestamp.
			out[len(out)-1] = sorted[i]
		}
	}
	return out
}

func aloopBlendChannelTail(path string, stride int, times, vals []float32, tStart, window float64) {
	n := len(times)
	if n < 2 || window <= 0 {
		return
	}
	last := n - 1

	if path == "rotation" {
		qStart := aloopReadQuat(vals, 0)
		qEnd := aloopReadQuat(vals, last*4)
		qErr := aloopQuatMul(qStart, aloopQuatConj(qEnd))
		if qErr.W < 0 {
			qErr = aloopQuat{-qErr.X, -qErr.Y, -qErr.Z, -qErr.W}
		}
		qErr = aloopQuatNorm(qErr)
		id := aloopQuat{0, 0, 0, 1}

		for k := range n {
			tf := float64(times[k])
			if tf <= tStart && k != last {
				continue
			}
			if k == last {
				aloopWriteQuat(vals, k*4, qStart)
				continue
			}
			u := (tf - tStart) / window
			if u <= 0 {
				continue
			}
			if u > 1 {
				u = 1
			}
			w := 0.5 * (1.0 - math.Cos(math.Pi*u))
			qDelta := aloopQuatSlerp(id, qErr, w)
			qCur := aloopReadQuat(vals, k*4)
			qOut := aloopQuatNorm(aloopQuatMul(qDelta, qCur))
			aloopWriteQuat(vals, k*4, qOut)
		}
		aloopUnwrapQuats(vals)
		return
	}

	delta := make([]float64, stride)
	for c := range stride {
		delta[c] = float64(vals[c]) - float64(vals[last*stride+c])
	}
	for k := range n {
		tf := float64(times[k])
		if tf <= tStart && k != last {
			continue
		}
		if k == last {
			for c := range stride {
				vals[k*stride+c] = aloopCleanZero(vals[c])
			}
			continue
		}
		u := (tf - tStart) / window
		if u <= 0 {
			continue
		}
		if u > 1 {
			u = 1
		}
		w := 0.5 * (1.0 - math.Cos(math.Pi*u))
		for c := range stride {
			vals[k*stride+c] = aloopCleanZero(float32(float64(vals[k*stride+c]) + w*delta[c]))
		}
	}
}

// aloopRepeatChannel plays the channel's keys cycles times over. With travel each cycle goes on from where the one before it ended, as root motion does; without it each starts over.
func aloopRepeatChannel(path string, stride int, times, vals []float32, duration float64, cycles int, travel bool) ([]float32, []float32) {
	m := len(times)
	if cycles <= 1 || m <= 1 {
		return times, vals
	}
	totalKeys := m + (cycles-1)*(m-1)
	outTimes := make([]float32, 0, totalKeys)
	outVals := make([]float32, 0, totalKeys*stride)

	outTimes = append(outTimes, times...)
	outVals = append(outVals, vals...)

	for c := 1; c < cycles; c++ {
		offset := float64(c) * duration
		for k := 1; k < m; k++ {
			if k == m-1 {
				outTimes = append(outTimes, float32(float64(c+1)*duration))
			} else {
				outTimes = append(outTimes, float32(offset+float64(times[k])))
			}
			for i, v := range vals[k*stride : (k+1)*stride] {
				if travel {
					v += float32(c) * (vals[(m-1)*stride+i] - vals[i])
				}
				outVals = append(outVals, v)
			}
		}
	}
	if path == "rotation" {
		aloopUnwrapQuats(outVals)
	}
	return outTimes, outVals
}

func aloopReadQuat(vals []float32, offset int) aloopQuat {
	return aloopQuatNorm(aloopQuat{
		X: float64(vals[offset]),
		Y: float64(vals[offset+1]),
		Z: float64(vals[offset+2]),
		W: float64(vals[offset+3]),
	})
}

func aloopWriteQuat(vals []float32, offset int, q aloopQuat) {
	vals[offset] = aloopCleanZero(float32(q.X))
	vals[offset+1] = aloopCleanZero(float32(q.Y))
	vals[offset+2] = aloopCleanZero(float32(q.Z))
	vals[offset+3] = aloopCleanZero(float32(q.W))
}

func aloopQuatNorm(q aloopQuat) aloopQuat {
	n := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z + q.W*q.W)
	if n < 1e-12 {
		return aloopQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return aloopQuat{q.X * inv, q.Y * inv, q.Z * inv, q.W * inv}
}

func aloopQuatConj(q aloopQuat) aloopQuat {
	return aloopQuat{-q.X, -q.Y, -q.Z, q.W}
}

func aloopQuatMul(a, b aloopQuat) aloopQuat {
	return aloopQuat{
		X: a.W*b.X + a.X*b.W + a.Y*b.Z - a.Z*b.Y,
		Y: a.W*b.Y - a.X*b.Z + a.Y*b.W + a.Z*b.X,
		Z: a.W*b.Z + a.X*b.Y - a.Y*b.X + a.Z*b.W,
		W: a.W*b.W - a.X*b.X - a.Y*b.Y - a.Z*b.Z,
	}
}

func aloopQuatSlerp(a, b aloopQuat, t float64) aloopQuat {
	dot := a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W
	if dot < 0 {
		b = aloopQuat{-b.X, -b.Y, -b.Z, -b.W}
		dot = -dot
	}
	if dot > 0.999999 {
		return aloopQuatNorm(aloopQuat{
			X: a.X + t*(b.X-a.X),
			Y: a.Y + t*(b.Y-a.Y),
			Z: a.Z + t*(b.Z-a.Z),
			W: a.W + t*(b.W-a.W),
		})
	}
	if dot > 1 {
		dot = 1
	}
	theta := math.Acos(dot)
	sinTheta := math.Sin(theta)
	wa := math.Sin((1.0-t)*theta) / sinTheta
	wb := math.Sin(t*theta) / sinTheta
	return aloopQuatNorm(aloopQuat{
		X: wa*a.X + wb*b.X,
		Y: wa*a.Y + wb*b.Y,
		Z: wa*a.Z + wb*b.Z,
		W: wa*a.W + wb*b.W,
	})
}

func aloopQuatAngleDeg(a, b aloopQuat) float64 {
	dot := math.Abs(a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W)
	if dot > 1 {
		dot = 1
	}
	return 2.0 * math.Acos(dot) * (180.0 / math.Pi)
}

func aloopUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = aloopCleanZero(-vals[i])
			vals[i+1] = aloopCleanZero(-vals[i+1])
			vals[i+2] = aloopCleanZero(-vals[i+2])
			vals[i+3] = aloopCleanZero(-vals[i+3])
		}
	}
}

func aloopCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}
