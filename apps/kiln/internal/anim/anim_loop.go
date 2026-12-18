package anim

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
)

const (
	aloopDefaultBlendPct   = 0.2
	aloopMinBlendPct       = 0.05
	aloopMaxBlendPct       = 0.5
	aloopPosSeamlessTol    = 1e-4
	aloopRotSeamlessDegTol = 1e-2
)

// AnimLoopOptions configures CloseAnimLoop, the Blender F-Curve cyclic loop
// seam-closer and cycle repeater for glTF animations.
type AnimLoopOptions struct {
	// Clip names the target animation clip in the GLB; when empty, the first clip is selected.
	Clip string
	// BlendPct is the fraction of clip duration at the tail over which the start/end pose
	// delta is smoothly distributed (0.05..0.5; 0 defaults to 0.2).
	BlendPct float64
	// Cycles is the number of seamless loop repetitions to emit (>= 1; 0 defaults to 1).
	Cycles int
	// FPS optionally resamples the clip uniformly at the given frame rate (> 0);
	// 0 preserves original keyframe timestamps while ensuring exact t=0 and t=duration keys.
	FPS float64
	// Check audits seam errors only without modifying or repacking the GLB.
	Check bool
}

// AnimLoopReport summarizes loop seam error before and after closing, plus cycle metadata.
type AnimLoopReport struct {
	Clip                string  `json:"clip"`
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
}

type aloopQuat struct {
	x, y, z, w float64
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
	var rep AnimLoopReport

	blendPct := opts.BlendPct
	if blendPct == 0 {
		blendPct = aloopDefaultBlendPct
	}
	if math.IsNaN(blendPct) || math.IsInf(blendPct, 0) || blendPct < aloopMinBlendPct || blendPct > aloopMaxBlendPct {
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

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animloop: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animloop: input GLB contains no animations")
	}

	targetIdx := 0
	if clipFilter := strings.TrimSpace(opts.Clip); clipFilter != "" {
		targetIdx = findAnimationIndex(doc, clipFilter)
		if targetIdx < 0 {
			return nil, rep, fmt.Errorf("animloop: clip %q not found (available: %v)", opts.Clip, availableClipNames(doc))
		}
	}

	srcAnim := doc.Animations[targetIdx]
	extracted := asliceExtractClip(srcAnim)
	durBefore := asliceClipDuration(&extracted)
	maxPosBefore, maxRotBefore := aloopMeasureSeam(&extracted, durBefore)
	seamlessBefore := aloopIsSeamless(maxPosBefore, maxRotBefore)

	rep = AnimLoopReport{
		Clip:                srcAnim.Name,
		DurationBefore:      r6(durBefore),
		DurationAfter:       r6(durBefore),
		Cycles:              cycles,
		BlendPct:            r6(blendPct),
		ChannelsProcessed:   len(extracted.Channels),
		MaxPosSeamErrBefore: r6(maxPosBefore),
		MaxPosSeamErrAfter:  r6(maxPosBefore),
		MaxRotSeamDegBefore: r6(maxRotBefore),
		MaxRotSeamDegAfter:  r6(maxRotBefore),
		IsSeamlessBefore:    seamlessBefore,
		IsSeamlessAfter:     seamlessBefore,
	}

	if opts.Check {
		return nil, rep, nil
	}

	closed := aloopCloseClip(srcAnim, extracted, durBefore, blendPct, opts.FPS, cycles)
	durAfter := asliceClipDuration(&closed)
	maxPosAfter, maxRotAfter := aloopMeasureSeam(&closed, durAfter)

	entries := make([]asliceAnimEntry, 0, len(doc.Animations))
	for ai := range doc.Animations {
		if ai != targetIdx {
			entries = append(entries, asliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}
		c := closed
		entry := asliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, Events: aloopCycleEvents(ai, durBefore, cycles)}
		for k := 0; cycles > 1 && k < cycles; k++ {
			entry.Pointers = append(entry.Pointers, pointerSpan{Anim: ai, From: 0, To: durBefore, Scale: 1, At: float64(k) * durBefore})
		}
		entries = append(entries, entry)
	}

	outGLB, err := asliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animloop: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animloop: verify output glb: %w", err)
	}

	rep.DurationAfter = r6(durAfter)
	rep.ChannelsProcessed = len(closed.Channels)
	rep.MaxPosSeamErrAfter = r6(maxPosAfter)
	rep.MaxRotSeamDegAfter = r6(maxRotAfter)
	rep.IsSeamlessAfter = aloopIsSeamless(maxPosAfter, maxRotAfter)
	return outGLB, rep, nil
}

func aloopIsSeamless(maxPosErr, maxRotDeg float64) bool {
	return maxPosErr <= aloopPosSeamlessTol && maxRotDeg <= aloopRotSeamlessDegTol
}

func aloopMeasureSeam(clip *asliceClip, duration float64) (maxPosErr, maxRotDeg float64) {
	if duration <= 0 {
		return 0, 0
	}
	for _, ch := range clip.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		vStart := evalFlatChannel(ch.Path, ch.Interpolation, ch.Times, ch.Values, ch.Stride, 0)
		vEnd := evalFlatChannel(ch.Path, ch.Interpolation, ch.Times, ch.Values, ch.Stride, float32(duration))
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
func aloopCycleEvents(ai int, duration float64, cycles int) []asliceEventSource {
	if cycles <= 1 || duration <= 0 {
		return nil
	}
	out := make([]asliceEventSource, cycles)
	for c := range cycles {
		out[c] = asliceEventSource{Anim: ai, Map: cevxWindow(0, duration, -float64(c)*duration)}
	}
	return out
}

func aloopCloseClip(src gltf.Animation, extracted asliceClip, duration, blendPct, fps float64, cycles int) asliceClip {
	if duration <= 0 {
		return extracted
	}

	tStart := duration * (1.0 - blendPct)
	window := duration - tStart

	outChannels := make([]asliceChannel, 0, len(extracted.Channels))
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

		times, vals := aloopPrepareChannelSamples(ch, origCh, duration, tStart, fps)
		aloopBlendChannelTail(ch.Path, ch.Stride, times, vals, tStart, window)
		if cycles > 1 {
			times, vals = aloopRepeatChannel(ch.Path, ch.Stride, times, vals, duration, cycles)
		}
		if ch.Path == "rotation" {
			aloopUnwrapQuats(vals)
		}
		outChannels = append(outChannels, asliceChannel{
			Node:          ch.Node,
			Path:          ch.Path,
			Interpolation: ch.Interpolation,
			Times:         times,
			Values:        vals,
			Stride:        ch.Stride,
		})
	}

	return asliceClip{
		Name:     extracted.Name,
		Channels: outChannels,
	}
}

func aloopPrepareChannelSamples(ch asliceChannel, origCh *gltf.AnimationChannel, duration, tStart, fps float64) ([]float32, []float32) {
	stride := ch.Stride
	sampleAt := func(t float32) []float32 {
		if origCh != nil && origCh.Interpolation == gltf.InterpolationCubicSpline {
			return sampleOrigChannelFlat(*origCh, t)
		}
		return evalFlatChannel(ch.Path, ch.Interpolation, ch.Times, ch.Values, stride, t)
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
		if qErr.w < 0 {
			qErr = aloopQuat{-qErr.x, -qErr.y, -qErr.z, -qErr.w}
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

func aloopRepeatChannel(path string, stride int, times, vals []float32, duration float64, cycles int) ([]float32, []float32) {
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
			outVals = append(outVals, vals[k*stride:(k+1)*stride]...)
		}
	}
	if path == "rotation" {
		aloopUnwrapQuats(outVals)
	}
	return outTimes, outVals
}

func aloopReadQuat(vals []float32, offset int) aloopQuat {
	return aloopQuatNorm(aloopQuat{
		x: float64(vals[offset]),
		y: float64(vals[offset+1]),
		z: float64(vals[offset+2]),
		w: float64(vals[offset+3]),
	})
}

func aloopWriteQuat(vals []float32, offset int, q aloopQuat) {
	vals[offset] = aloopCleanZero(float32(q.x))
	vals[offset+1] = aloopCleanZero(float32(q.y))
	vals[offset+2] = aloopCleanZero(float32(q.z))
	vals[offset+3] = aloopCleanZero(float32(q.w))
}

func aloopQuatNorm(q aloopQuat) aloopQuat {
	n := math.Sqrt(q.x*q.x + q.y*q.y + q.z*q.z + q.w*q.w)
	if n < 1e-12 {
		return aloopQuat{0, 0, 0, 1}
	}
	inv := 1.0 / n
	return aloopQuat{q.x * inv, q.y * inv, q.z * inv, q.w * inv}
}

func aloopQuatConj(q aloopQuat) aloopQuat {
	return aloopQuat{-q.x, -q.y, -q.z, q.w}
}

func aloopQuatMul(a, b aloopQuat) aloopQuat {
	return aloopQuat{
		x: a.w*b.x + a.x*b.w + a.y*b.z - a.z*b.y,
		y: a.w*b.y - a.x*b.z + a.y*b.w + a.z*b.x,
		z: a.w*b.z + a.x*b.y - a.y*b.x + a.z*b.w,
		w: a.w*b.w - a.x*b.x - a.y*b.y - a.z*b.z,
	}
}

func aloopQuatSlerp(a, b aloopQuat, t float64) aloopQuat {
	dot := a.x*b.x + a.y*b.y + a.z*b.z + a.w*b.w
	if dot < 0 {
		b = aloopQuat{-b.x, -b.y, -b.z, -b.w}
		dot = -dot
	}
	if dot > 0.999999 {
		return aloopQuatNorm(aloopQuat{
			x: a.x + t*(b.x-a.x),
			y: a.y + t*(b.y-a.y),
			z: a.z + t*(b.z-a.z),
			w: a.w + t*(b.w-a.w),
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
		x: wa*a.x + wb*b.x,
		y: wa*a.y + wb*b.y,
		z: wa*a.z + wb*b.z,
		w: wa*a.w + wb*b.w,
	})
}

func aloopQuatAngleDeg(a, b aloopQuat) float64 {
	dot := math.Abs(a.x*b.x + a.y*b.y + a.z*b.z + a.w*b.w)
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
