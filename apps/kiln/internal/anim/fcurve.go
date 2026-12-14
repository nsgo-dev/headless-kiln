package anim

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// EditCurve is the clip operation for F-Curve modifiers and keyframe cleanup.
const EditCurve = "curve"

// F-Curve Cycles modifier modes.
const (
	CycleRepeat       = "repeat"
	CycleRepeatOffset = "repeat-offset"
	CycleMirrored     = "mirrored"
)

// EnvelopePoint is one control point (Time in seconds, Weight multiplier) for the F-Curve Envelope modifier.
type EnvelopePoint struct {
	Time   float64 `json:"time"`
	Weight float64 `json:"weight"`
}

// FCurveOptions configures ApplyFCurve.
type FCurveOptions struct {
	// Clip names the animation clip in the document to modify.
	Clip string
	// Mask restricts modifiers to a preset (upper_body, lower_body, arms, head, spine, all) or comma-separated bone names. Empty applies to all bones and morph targets.
	Mask string
	// MaskChildren expands explicit bone names in Mask to their hierarchy descendants.
	MaskChildren bool
	// Map maps humanoid roles to rig bone names for mask presets; nil infers from VRM metadata or bone names.
	Map *anim3d.BoneMap
	// FPS is the sample rate in frames per second.
	FPS int
	// Step quantizes sampling to N-frame holds with STEP interpolation (> 1 enables).
	Step int
	// Noise adds deterministic fractal value noise of this amplitude (degrees for rotation, amplitude*0.01 metres for root/translating bones).
	Noise float64
	// NoiseFreq is the noise frequency in Hz (default 2 when Noise > 0).
	NoiseFreq float64
	// NoiseSeed seeds the deterministic noise generator.
	NoiseSeed int64
	// Smooth is the number of Gaussian smoothing passes (> 0 enables).
	Smooth int
	// SmoothWindow is the smoothing kernel width in frames (default 5, rounded up to odd >= 3).
	SmoothWindow int
	// Simplify is the Ramer-Douglas-Peucker decimation tolerance (degrees for rotation, units for translation/scale/morph; > 0 enables).
	Simplify float64
	// LimitRot optionally clamps intrinsic XYZ Euler angles [minX, maxX, minY, maxY, minZ, maxZ] in degrees on masked bones.
	LimitRot *[6]float64
	// FixFlips unwraps any 180/360-degree quaternion hemisphere flips across consecutive frames on all joints.
	FixFlips bool
	// Cycles applies Blender's Cycles F-Curve modifier: repeat, repeat-offset, or mirrored.
	Cycles string
	// CycleCount is the total number of cycles emitted when Cycles is set (default 2, range 1..100).
	CycleCount int
	// Envelope scales masked pose deltas from rest pose by a piecewise-linear time envelope.
	Envelope []EnvelopePoint
}

// FCurveReport describes what ApplyFCurve did.
type FCurveReport struct {
	Source       string          `json:"source"`
	Mask         string          `json:"mask,omitempty"`
	MaskedBones  []string        `json:"maskedBones,omitempty"`
	Duration     float64         `json:"duration"`
	Frames       int             `json:"frames"`
	Step         int             `json:"step,omitempty"`
	Noise        float64         `json:"noise,omitempty"`
	NoiseFreq    float64         `json:"noiseFreq,omitempty"`
	NoiseSeed    int64           `json:"noiseSeed,omitempty"`
	Smooth       int             `json:"smooth,omitempty"`
	SmoothWindow int             `json:"smoothWindow,omitempty"`
	Simplify     float64         `json:"simplify,omitempty"`
	LimitRot     *[6]float64     `json:"limitRot,omitempty"`
	FixFlips     bool            `json:"fixFlips,omitempty"`
	FlipsFixed   int             `json:"flipsFixed,omitempty"`
	Cycles       string          `json:"cycles,omitempty"`
	CycleCount   int             `json:"cycleCount,omitempty"`
	Envelope     []EnvelopePoint `json:"envelope,omitempty"`
	KeysBefore   int             `json:"keysBefore"`
	KeysAfter    int             `json:"keysAfter"`
	Events       []GaitEvent     `json:"events,omitempty"`
}

// ParseEnvelope parses "t0:w0,t1:w1,..." into piecewise-linear EnvelopePoint control points.
func ParseEnvelope(s string) ([]EnvelopePoint, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, errors.New("envelope must be a comma-separated list of time:weight pairs, e.g. 0:0,0.2:1,0.8:1,1:0")
	}
	parts := strings.Split(trimmed, ",")
	pts := make([]EnvelopePoint, 0, len(parts))
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		tStr, wStr, ok := strings.Cut(tok, ":")
		if !ok {
			return nil, fmt.Errorf("envelope: expected time:weight pair, got %q", tok)
		}
		tv, err := strconv.ParseFloat(strings.TrimSpace(tStr), 64)
		if err != nil || math.IsNaN(tv) || math.IsInf(tv, 0) || tv < 0 {
			return nil, fmt.Errorf("envelope: invalid time %q (must be finite and >= 0)", strings.TrimSpace(tStr))
		}
		wv, err := strconv.ParseFloat(strings.TrimSpace(wStr), 64)
		if err != nil || math.IsNaN(wv) || math.IsInf(wv, 0) {
			return nil, fmt.Errorf("envelope: invalid weight %q (must be finite)", strings.TrimSpace(wStr))
		}
		if len(pts) > 0 && tv < pts[len(pts)-1].Time {
			return nil, fmt.Errorf("envelope: times must be non-decreasing (%g after %g)", tv, pts[len(pts)-1].Time)
		}
		pts = append(pts, EnvelopePoint{Time: tv, Weight: wv})
	}
	return pts, nil
}

// ParseRotLimits parses "minX,maxX,minY,maxY,minZ,maxZ" in degrees.
func ParseRotLimits(s string) ([6]float64, error) {
	var lim [6]float64
	parts := strings.Split(s, ",")
	if len(parts) != 6 {
		return lim, fmt.Errorf("limit-rot must be minX,maxX,minY,maxY,minZ,maxZ in degrees, got %q", s)
	}
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return lim, fmt.Errorf("limit-rot: invalid angle %q", strings.TrimSpace(p))
		}
		lim[i] = v
	}
	if lim[0] > lim[1] || lim[2] > lim[3] || lim[4] > lim[5] {
		return lim, fmt.Errorf("limit-rot: min must be <= max on each axis, got %v", lim)
	}
	return lim, nil
}

// ApplyFCurve applies Blender-style F-Curve modifiers (smooth, noise, rotation limits, stepped holds) and RDP keyframe decimation to a clip.
func ApplyFCurve(doc *gltf.Document, o FCurveOptions) (scene.GLBNodeAnimation, FCurveReport, error) {
	rep := FCurveReport{
		Source: o.Clip,
		Mask:   o.Mask,
	}
	var none scene.GLBNodeAnimation
	if o.FPS <= 0 {
		return none, rep, errors.New("clip curve: fps must be positive")
	}
	if o.Step < 0 {
		return none, rep, fmt.Errorf("clip curve: step must be nonnegative, got %d", o.Step)
	}
	if o.Noise < 0 || math.IsNaN(o.Noise) || math.IsInf(o.Noise, 0) {
		return none, rep, fmt.Errorf("clip curve: noise must be finite and nonnegative, got %g", o.Noise)
	}
	if o.NoiseFreq < 0 || math.IsNaN(o.NoiseFreq) || math.IsInf(o.NoiseFreq, 0) {
		return none, rep, fmt.Errorf("clip curve: noise-freq must be finite and nonnegative, got %g", o.NoiseFreq)
	}
	if o.Smooth < 0 {
		return none, rep, fmt.Errorf("clip curve: smooth must be nonnegative, got %d", o.Smooth)
	}
	if o.SmoothWindow < 0 {
		return none, rep, fmt.Errorf("clip curve: smooth-window must be nonnegative, got %d", o.SmoothWindow)
	}
	if o.Simplify < 0 || math.IsNaN(o.Simplify) || math.IsInf(o.Simplify, 0) {
		return none, rep, fmt.Errorf("clip curve: simplify must be finite and nonnegative, got %g", o.Simplify)
	}
	if o.LimitRot != nil {
		lim := *o.LimitRot
		for _, v := range lim {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return none, rep, errors.New("clip curve: limit-rot values must be finite")
			}
		}
		if lim[0] > lim[1] || lim[2] > lim[3] || lim[4] > lim[5] {
			return none, rep, fmt.Errorf("clip curve: limit-rot min must be <= max on each axis, got %v", lim)
		}
	}
	if o.Cycles != "" && o.Cycles != CycleRepeat && o.Cycles != CycleRepeatOffset && o.Cycles != CycleMirrored {
		return none, rep, fmt.Errorf("clip curve: unknown cycles mode %q (want %s, %s or %s)", o.Cycles, CycleRepeat, CycleRepeatOffset, CycleMirrored)
	}
	cycleCount := 1
	if o.Cycles != "" {
		cycleCount = o.CycleCount
		if cycleCount == 0 {
			cycleCount = 2
		}
		if cycleCount < 1 || cycleCount > 100 {
			return none, rep, fmt.Errorf("clip curve: cycle-count must be 1..100, got %d", cycleCount)
		}
	} else if o.CycleCount < 0 {
		return none, rep, fmt.Errorf("clip curve: cycle-count must be nonnegative, got %d", o.CycleCount)
	}
	for i, pt := range o.Envelope {
		if math.IsNaN(pt.Time) || math.IsInf(pt.Time, 0) || pt.Time < 0 {
			return none, rep, fmt.Errorf("clip curve: envelope point %d time must be finite and >= 0, got %g", i, pt.Time)
		}
		if math.IsNaN(pt.Weight) || math.IsInf(pt.Weight, 0) {
			return none, rep, fmt.Errorf("clip curve: envelope point %d weight must be finite, got %g", i, pt.Weight)
		}
		if i > 0 && pt.Time < o.Envelope[i-1].Time {
			return none, rep, fmt.Errorf("clip curve: envelope times must be non-decreasing (%g after %g)", pt.Time, o.Envelope[i-1].Time)
		}
	}
	if o.Step <= 1 && o.Noise == 0 && o.Smooth == 0 && o.Simplify == 0 && o.LimitRot == nil && !o.FixFlips && o.Cycles == "" && len(o.Envelope) == 0 {
		return none, rep, errors.New("clip curve: specify at least one modifier (-step > 1, -noise, -smooth, -simplify, -limit-rot, -fix-flips, -cycles or -envelope)")
	}

	ai := findAnimationIndex(doc, o.Clip)
	if ai < 0 {
		return none, rep, fmt.Errorf("clip curve: the model has no clip %q (it has %v)", o.Clip, availableClipNames(doc))
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip curve: %w", err)
	}
	rp := newRigPose(rig)
	masked, maskedNames, err := ResolveBoneMask(doc, rig, o.Map, o.Mask, o.MaskChildren)
	if err != nil {
		return none, rep, fmt.Errorf("clip curve: %w", err)
	}
	if o.Mask != "" {
		rep.MaskedBones = maskedNames
	}

	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip curve: %w", err)
	}
	player.SetLoop(false)
	srcClip, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return none, rep, fmt.Errorf("clip curve: %w", err)
	}

	srcDur := player.Duration().Seconds()
	if srcDur <= 0 {
		return none, rep, fmt.Errorf("clip curve: %q has no length", o.Clip)
	}
	dur := srcDur * float64(cycleCount)
	if o.Cycles != "" {
		rep.Cycles = o.Cycles
		rep.CycleCount = cycleCount
	}

	mapCycleTime := func(t float64) (float64, int) {
		if o.Cycles == "" {
			return min(srcDur, max(0, t)), 0
		}
		ci := int(math.Floor(t / srcDur))
		if ci < 0 {
			ci = 0
		}
		if ci >= cycleCount {
			ci = cycleCount - 1
		}
		localT := min(srcDur, max(0, t-float64(ci)*srcDur))
		if o.Cycles == CycleMirrored && ci%2 == 1 {
			return srcDur - localT, ci
		}
		return localT, ci
	}

	var cycleDisp []math3d.Vec3
	if o.Cycles == CycleRepeatOffset {
		player.Seek(0)
		startPose := slices.Clone(player.LocalTransforms())
		player.Seek(time.Duration(math.Round(srcDur * float64(time.Second))))
		endPose := slices.Clone(player.LocalTransforms())
		cycleDisp = make([]math3d.Vec3, len(startPose))
		for j := range startPose {
			cycleDisp[j] = endPose[j].Pos.Sub(startPose[j].Pos)
		}
	}

	c := sampledClip{times: frameTimes(dur, o.FPS)}
	c.frames = make([][]math3d.Transform, len(c.times))
	for k, t := range c.times {
		sampleT, ci := mapCycleTime(t)
		player.Seek(time.Duration(math.Round(sampleT * float64(time.Second))))
		row := slices.Clone(player.LocalTransforms())
		if o.Cycles == CycleRepeatOffset && ci > 0 {
			scale := float32(ci)
			for j := range row {
				if masked[j] && cycleDisp[j].LenSq() > 1e-12 {
					row[j].Pos = row[j].Pos.Add(cycleDisp[j].Scale(scale))
				}
			}
		}
		c.frames[k] = row
	}

	// Track which joints have authored translation motion before noise so we only perturb translating/root bones.
	hasTranslation := make([]bool, len(rp.restLocal))
	for j := range hasTranslation {
		if rp.parents[j] < 0 {
			hasTranslation[j] = true
			continue
		}
		for _, f := range c.frames {
			if !f[j].Pos.ApproxEqual(rp.restLocal[j].Pos, 1e-6) {
				hasTranslation[j] = true
				break
			}
		}
	}

	// 1. Smooth
	if o.Smooth > 0 {
		win := o.SmoothWindow
		if win <= 0 {
			win = 5
		}
		if win < 3 {
			win = 3
		}
		if win%2 == 0 {
			win++
		}
		rep.Smooth = o.Smooth
		rep.SmoothWindow = win
		smoothSampledClip(&c, masked, o.Smooth, win)
	}

	// 2. Noise
	if o.Noise > 0 {
		freq := o.NoiseFreq
		if freq <= 0 {
			freq = 2.0
		}
		rep.Noise = r6(o.Noise)
		rep.NoiseFreq = r6(freq)
		rep.NoiseSeed = o.NoiseSeed
		applyNoiseToClip(&c, masked, hasTranslation, o.Noise, freq, o.NoiseSeed)
	}

	// 3. Envelope (scale pose delta from rest pose)
	if len(o.Envelope) > 0 {
		rep.Envelope = slices.Clone(o.Envelope)
		applyEnvelopeToClip(&c, rp.restLocal, masked, o.Envelope)
	}

	// 4. Rotation limits
	if o.LimitRot != nil {
		lim := *o.LimitRot
		rep.LimitRot = &lim
		applyRotLimitsToClip(&c, masked, lim)
	}

	an := rp.animation("", c)
	// Sample morph weight channels from source clip.
	sampleMorphsForCurveMapped(&an, doc, ai, c.times, func(t float64) float64 {
		st, _ := mapCycleTime(t)
		return st
	}, o.Mask == "", o.Smooth, rep.SmoothWindow, o.Envelope)

	for _, ch := range an.Channels {
		if ch.Times != nil {
			rep.KeysBefore += len(ch.Times)
		} else {
			rep.KeysBefore += len(an.Times)
		}
	}

	// 4. Stepped holds
	if o.Step > 1 {
		rep.Step = o.Step
		applySteppedToAnimation(&an, masked, o.Mask == "", o.Step)
	}

	// 5. Keyframe decimation (RDP)
	if o.Simplify > 0 {
		rep.Simplify = r6(o.Simplify)
		applySimplifyToAnimation(&an, masked, o.Mask == "", o.Simplify)
	}

	// 6. Quaternion hemisphere discontinuity filter
	if o.FixFlips {
		rep.FixFlips = true
		rep.FlipsFixed = countSourceQuatFlips(doc, ai) + FixQuatFlips(&an)
	}

	for _, ch := range an.Channels {
		if ch.Times != nil {
			rep.KeysAfter += len(ch.Times)
		} else {
			rep.KeysAfter += len(an.Times)
		}
	}

	// Preserve (and repeat/mirror when Cycles is active) clip events.
	for r := range cycleCount {
		for _, ev := range srcClip.Events {
			et := float64(ev.Time)
			if et < -1e-6 || et > srcDur+1e-6 {
				continue
			}
			et = min(srcDur, max(0, et))
			if o.Cycles == CycleMirrored && r%2 == 1 {
				et = srcDur - et
			}
			t := float64(r)*srcDur + et
			an.Events = append(an.Events, scene.GLBClipEvent{
				Time:    float32(r6(min(dur, max(0, t)))),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
	}
	slices.SortStableFunc(an.Events, func(a, b scene.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	for _, e := range an.Events {
		rep.Events = append(rep.Events, GaitEvent{Time: float64(e.Time), Name: e.Name, Payload: e.Payload})
	}
	rep.Duration, rep.Frames = r6(dur), len(c.times)
	return an, rep, nil
}

// gaussianWeights returns a normalized symmetric Gaussian kernel of length 2*radius+1.
func gaussianWeights(radius int) []float64 {
	sigma := max(1.0, float64(radius)/2.0)
	w := make([]float64, 2*radius+1)
	var sum float64
	for d := -radius; d <= radius; d++ {
		v := math.Exp(-0.5 * float64(d*d) / (sigma * sigma))
		w[d+radius] = v
		sum += v
	}
	for i := range w {
		w[i] /= sum
	}
	return w
}

// smoothSampledClip applies Gaussian smoothing to masked joints over iterations passes, preserving the first and last frames.
func smoothSampledClip(c *sampledClip, masked []bool, iterations, window int) {
	n := len(c.frames)
	if n < 3 {
		return
	}
	radius := window / 2
	kernel := gaussianWeights(radius)
	joints := len(c.frames[0])

	for range iterations {
		next := make([][]math3d.Transform, n)
		next[0] = slices.Clone(c.frames[0])
		next[n-1] = slices.Clone(c.frames[n-1])
		for k := 1; k < n-1; k++ {
			row := slices.Clone(c.frames[k])
			for j := range joints {
				if !masked[j] {
					continue
				}
				var px, py, pz float64
				var sx, sy, sz float64
				var qx, qy, qz, qw float64
				ref := c.frames[k][j].Rot.Norm()
				var wsum float64
				for d := -radius; d <= radius; d++ {
					idx := min(n-1, max(0, k+d))
					w := kernel[d+radius]
					wsum += w
					tr := c.frames[idx][j]
					px += w * float64(tr.Pos.X)
					py += w * float64(tr.Pos.Y)
					pz += w * float64(tr.Pos.Z)
					sx += w * float64(tr.Scale.X)
					sy += w * float64(tr.Scale.Y)
					sz += w * float64(tr.Scale.Z)
					q := tr.Rot.Norm()
					if ref.Dot(q) < 0 {
						q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
					}
					qx += w * float64(q.X)
					qy += w * float64(q.Y)
					qz += w * float64(q.Z)
					qw += w * float64(q.W)
				}
				inv := 1.0 / wsum
				row[j].Pos = math3d.Vec3{X: float32(px * inv), Y: float32(py * inv), Z: float32(pz * inv)}
				row[j].Scale = math3d.Vec3{X: float32(sx * inv), Y: float32(sy * inv), Z: float32(sz * inv)}
				avg := math3d.Quat{X: float32(qx), Y: float32(qy), Z: float32(qz), W: float32(qw)}.Norm()
				// Geodesic refinement step on SO(3) via weighted tangent-space log/exp around avg.
				var tx, ty, tz float64
				for d := -radius; d <= radius; d++ {
					idx := min(n-1, max(0, k+d))
					w := kernel[d+radius] * inv
					q := c.frames[idx][j].Rot.Norm()
					rel := avg.Inverse().Mul(q).Norm()
					if rel.W < 0 {
						rel = math3d.Quat{X: -rel.X, Y: -rel.Y, Z: -rel.Z, W: -rel.W}
					}
					vlen := math.Sqrt(float64(rel.X)*float64(rel.X) + float64(rel.Y)*float64(rel.Y) + float64(rel.Z)*float64(rel.Z))
					if vlen > 1e-7 {
						angle := 2.0 * math.Atan2(vlen, float64(rel.W))
						scale := w * angle / vlen
						tx += scale * float64(rel.X)
						ty += scale * float64(rel.Y)
						tz += scale * float64(rel.Z)
					}
				}
				tlen := math.Sqrt(tx*tx + ty*ty + tz*tz)
				if tlen > 1e-7 {
					axis := math3d.Vec3{X: float32(tx / tlen), Y: float32(ty / tlen), Z: float32(tz / tlen)}
					avg = avg.Mul(math3d.QuatFromAxisAngle(axis, float32(tlen))).Norm()
				}
				row[j].Rot = avg
			}
			next[k] = row
		}
		c.frames = next
	}
}

// applyNoiseToClip adds deterministic 3-octave fractal value noise to masked joints.
func applyNoiseToClip(c *sampledClip, masked, hasTranslation []bool, amplitude, freq float64, seed int64) {
	deg2rad := math.Pi / 180.0
	posAmp := amplitude * 0.01
	for k, t := range c.times {
		x := t * freq
		f := c.frames[k]
		for j := range f {
			if !masked[j] {
				continue
			}
			rx := fbm1D(x, uint64(seed), uint64(j*6+0)) * amplitude * deg2rad
			ry := fbm1D(x, uint64(seed), uint64(j*6+1)) * amplitude * deg2rad
			rz := fbm1D(x, uint64(seed), uint64(j*6+2)) * amplitude * deg2rad
			delta := math3d.QuatFromEulerXYZ(float32(rx), float32(ry), float32(rz))
			f[j].Rot = f[j].Rot.Norm().Mul(delta).Norm()

			if hasTranslation[j] {
				tx := fbm1D(x, uint64(seed), uint64(j*6+3)) * posAmp
				ty := fbm1D(x, uint64(seed), uint64(j*6+4)) * posAmp
				tz := fbm1D(x, uint64(seed), uint64(j*6+5)) * posAmp
				f[j].Pos = f[j].Pos.Add(math3d.Vec3{X: float32(tx), Y: float32(ty), Z: float32(tz)})
			}
		}
	}
}

// fbm1D returns deterministic 3-octave 1D fractal value noise in [-1, 1].
func fbm1D(x float64, seed, stream uint64) float64 {
	var sum, norm float64
	amp, f := 1.0, 1.0
	for oct := range uint64(3) {
		sum += amp * valueNoise1D(x*f, seed^((stream+1)*0x9e3779b97f4a7c15)^(oct*0xbf58476d1ce4e5b9))
		norm += amp
		amp *= 0.5
		f *= 2.0
	}
	return sum / norm
}

func valueNoise1D(x float64, key uint64) float64 {
	i := math.Floor(x)
	f := x - i
	// Quintic fade 6t^5 - 15t^4 + 10t^3 for C2 continuity.
	u := f * f * f * (f*(f*6-15) + 10)
	n0 := hash1D(int64(i), key)
	n1 := hash1D(int64(i)+1, key)
	return n0 + (n1-n0)*u
}

// hash1D maps (n, key) deterministically to [-1, 1] via splitmix64.
func hash1D(n int64, key uint64) float64 {
	z := uint64(n) + key + 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z = z ^ (z >> 31)
	// Map top 53 bits to [-1, 1].
	return (float64(z>>11)/(1<<53))*2.0 - 1.0
}

// applyRotLimitsToClip clamps each masked joint's intrinsic XYZ Euler angles to lim (degrees).
func applyRotLimitsToClip(c *sampledClip, masked []bool, lim [6]float64) {
	const rad2deg = 180.0 / math.Pi
	const deg2rad = math.Pi / 180.0
	for k := range c.frames {
		f := c.frames[k]
		for j := range f {
			if !masked[j] {
				continue
			}
			rx, ry, rz := f[j].Rot.Norm().ToEulerXYZ()
			dx := min(lim[1], max(lim[0], float64(rx)*rad2deg))
			dy := min(lim[3], max(lim[2], float64(ry)*rad2deg))
			dz := min(lim[5], max(lim[4], float64(rz)*rad2deg))
			f[j].Rot = math3d.QuatFromEulerXYZ(float32(dx*deg2rad), float32(dy*deg2rad), float32(dz*deg2rad)).Norm()
		}
	}
}

// evalEnvelope evaluates a piecewise-linear envelope at time t, clamping outside the endpoints.
func evalEnvelope(pts []EnvelopePoint, t float64) float64 {
	if len(pts) == 0 {
		return 1
	}
	if t <= pts[0].Time {
		return pts[0].Weight
	}
	last := pts[len(pts)-1]
	if t >= last.Time {
		return last.Weight
	}
	for i := 0; i+1 < len(pts); i++ {
		if t <= pts[i+1].Time {
			dt := pts[i+1].Time - pts[i].Time
			if dt <= 0 {
				return pts[i+1].Weight
			}
			u := (t - pts[i].Time) / dt
			return pts[i].Weight + (pts[i+1].Weight-pts[i].Weight)*u
		}
	}
	return last.Weight
}

// applyEnvelopeToClip scales each masked joint's pose delta from rest pose by the time envelope.
func applyEnvelopeToClip(c *sampledClip, rest []math3d.Transform, masked []bool, env []EnvelopePoint) {
	for k, t := range c.times {
		w := evalEnvelope(env, t)
		if math.Abs(w-1) < 1e-9 {
			continue
		}
		wf := float32(w)
		f := c.frames[k]
		for j := range f {
			if !masked[j] {
				continue
			}
			r := rest[j]
			f[j].Pos = r.Pos.Add(f[j].Pos.Sub(r.Pos).Scale(wf))
			f[j].Scale = r.Scale.Add(f[j].Scale.Sub(r.Scale).Scale(wf))
			f[j].Rot = slerpUnclamped(r.Rot, f[j].Rot, w)
		}
	}
}

func sampleMorphsForCurve(out *scene.GLBNodeAnimation, doc *gltf.Document, ai int, times []float64, includeMorphs bool, smoothIters, smoothWindow int) {
	sampleMorphsForCurveMapped(out, doc, ai, times, func(t float64) float64 { return t }, includeMorphs, smoothIters, smoothWindow, nil)
}

func sampleMorphsForCurveMapped(out *scene.GLBNodeAnimation, doc *gltf.Document, ai int, times []float64, mapTime func(float64) float64, includeMorphs bool, smoothIters, smoothWindow int, env []EnvelopePoint) {
	src := &doc.Animations[ai]
	var nodes []int
	for _, ch := range src.Channels {
		if ch.Path == gltf.PathWeights && !slices.Contains(nodes, ch.TargetNode) {
			nodes = append(nodes, ch.TargetNode)
		}
	}
	for _, node := range nodes {
		rest := gltf.ResolveWeights(doc, node)
		width := len(rest)
		if width == 0 {
			continue
		}
		ch := scene.GLBNodeChannel{Node: node, Path: "weights", Values: make([]float32, 0, width*len(times))}
		var buf []float32
		for _, t := range times {
			var ok bool
			buf, ok = gltf.SampleMorphWeights(*src, node, float32(mapTime(t)), buf)
			if !ok {
				buf = append(buf[:0], rest...)
			}
			ch.Values = append(ch.Values, buf...)
		}
		if includeMorphs && smoothIters > 0 && len(times) >= 3 {
			smoothMorphChannel(&ch, len(times), width, smoothIters, smoothWindow)
		}
		if includeMorphs && len(env) > 0 {
			for k, t := range times {
				wf := float32(evalEnvelope(env, t))
				for m := range width {
					idx := k*width + m
					ch.Values[idx] = rest[m] + (ch.Values[idx]-rest[m])*wf
				}
			}
		}
		out.Channels = append(out.Channels, ch)
	}
}

func smoothMorphChannel(ch *scene.GLBNodeChannel, n, width, iterations, window int) {
	radius := window / 2
	kernel := gaussianWeights(radius)
	for range iterations {
		next := slices.Clone(ch.Values)
		for k := 1; k < n-1; k++ {
			for m := range width {
				var sum, wsum float64
				for d := -radius; d <= radius; d++ {
					idx := min(n-1, max(0, k+d))
					w := kernel[d+radius]
					wsum += w
					sum += w * float64(ch.Values[idx*width+m])
				}
				next[k*width+m] = float32(sum / wsum)
			}
		}
		ch.Values = next
	}
}

// applySteppedToAnimation quantizes masked channels to step-frame holds with STEP interpolation while preserving clip duration.
func applySteppedToAnimation(an *scene.GLBNodeAnimation, masked []bool, includeMorphs bool, step int) {
	for i := range an.Channels {
		ch := &an.Channels[i]
		if !channelMatchesMask(ch, masked, includeMorphs) {
			continue
		}
		times := an.Times
		if ch.Times != nil {
			times = ch.Times
		}
		n := len(times)
		if n < 2 {
			ch.Interpolation = "STEP"
			continue
		}
		stride := len(ch.Values) / n
		var newTimes []float32
		var newValues []float32
		lastIdx := 0
		for k := 0; k < n; k += step {
			newTimes = append(newTimes, times[k])
			newValues = append(newValues, ch.Values[k*stride:(k+1)*stride]...)
			lastIdx = k
		}
		if lastIdx < n-1 {
			// Hold the last stepped pose through the clip's end time so duration is unchanged.
			newTimes = append(newTimes, times[n-1])
			newValues = append(newValues, ch.Values[lastIdx*stride:(lastIdx+1)*stride]...)
		}
		ch.Times = newTimes
		ch.Values = newValues
		ch.Interpolation = "STEP"
	}
}

// applySimplifyToAnimation reduces keyframes on masked channels using Ramer-Douglas-Peucker within tolerance.
func applySimplifyToAnimation(an *scene.GLBNodeAnimation, masked []bool, includeMorphs bool, tol float64) {
	for i := range an.Channels {
		ch := &an.Channels[i]
		if !channelMatchesMask(ch, masked, includeMorphs) {
			continue
		}
		times := an.Times
		if ch.Times != nil {
			times = ch.Times
		}
		n := len(times)
		if n <= 2 {
			continue
		}
		stride := len(ch.Values) / n
		var keep []int
		if ch.Interpolation == "STEP" {
			keep = simplifyStepIndices(ch.Path, ch.Values, n, stride, tol)
		} else {
			keep = rdpIndices(ch.Path, times, ch.Values, stride, 0, n-1, tol)
		}
		newTimes := make([]float32, len(keep))
		newValues := make([]float32, 0, len(keep)*stride)
		var prev math3d.Quat
		for outIdx, k := range keep {
			newTimes[outIdx] = times[k]
			if ch.Path == "rotation" {
				q := readQuat(ch.Values, k).Norm()
				if outIdx > 0 && prev.Dot(q) < 0 {
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				}
				prev = q
				newValues = append(newValues, q.X, q.Y, q.Z, q.W)
			} else {
				newValues = append(newValues, ch.Values[k*stride:(k+1)*stride]...)
			}
		}
		ch.Times = newTimes
		ch.Values = newValues
	}
}

func channelMatchesMask(ch *scene.GLBNodeChannel, masked []bool, includeMorphs bool) bool {
	if ch.Path == "weights" {
		return includeMorphs
	}
	return ch.Node >= 0 && ch.Node < len(masked) && masked[ch.Node]
}

// simplifyStepIndices drops redundant consecutive STEP keys within tolerance while keeping the endpoints.
func simplifyStepIndices(path string, values []float32, n, stride int, tol float64) []int {
	keep := []int{0}
	last := 0
	for k := 1; k < n-1; k++ {
		if keyError(path, values, stride, last, last, k, 0) > tol {
			keep = append(keep, k)
			last = k
		}
	}
	return append(keep, n-1)
}

// rdpIndices returns sorted kept keyframe indices in [a, b] via Ramer-Douglas-Peucker.
func rdpIndices(path string, times []float32, values []float32, stride, a, b int, tol float64) []int {
	if b <= a+1 {
		return []int{a, b}
	}
	dt := float64(times[b] - times[a])
	bestIdx := -1
	maxErr := -1.0
	for i := a + 1; i < b; i++ {
		var u float32
		if dt > 0 {
			u = float32((float64(times[i]) - float64(times[a])) / dt)
		}
		e := keyError(path, values, stride, a, b, i, u)
		if e > maxErr {
			maxErr = e
			bestIdx = i
		}
	}
	if maxErr > tol && bestIdx > a && bestIdx < b {
		left := rdpIndices(path, times, values, stride, a, bestIdx, tol)
		right := rdpIndices(path, times, values, stride, bestIdx, b, tol)
		return append(left[:len(left)-1], right...)
	}
	return []int{a, b}
}

// keyError measures the error at key i relative to linear/SLERP interpolation between keys a and b at fraction u.
// Returns degrees for rotation channels and units for translation, scale and morph weight channels.
func keyError(path string, values []float32, stride, a, b, i int, u float32) float64 {
	switch path {
	case "rotation":
		qa := readQuat(values, a).Norm()
		qb := readQuat(values, b).Norm()
		if qa.Dot(qb) < 0 {
			qb = math3d.Quat{X: -qb.X, Y: -qb.Y, Z: -qb.Z, W: -qb.W}
		}
		interp := qa.Slerp(qb, u).Norm()
		qi := readQuat(values, i).Norm()
		dot := min(1.0, math.Abs(float64(qi.Dot(interp))))
		return 2.0 * math.Acos(dot) * 180.0 / math.Pi
	case "translation", "scale":
		va := readVec3(values, a)
		vb := readVec3(values, b)
		vi := readVec3(values, i)
		return float64(vi.Sub(va.Lerp(vb, u)).Len())
	default:
		// Morph weights: max absolute difference across targets.
		var maxDiff float64
		oa, ob, oi := a*stride, b*stride, i*stride
		for m := range stride {
			interp := values[oa+m] + (values[ob+m]-values[oa+m])*u
			d := math.Abs(float64(values[oi+m] - interp))
			if d > maxDiff {
				maxDiff = d
			}
		}
		return maxDiff
	}
}

func readQuat(values []float32, k int) math3d.Quat {
	o := k * 4
	return math3d.Quat{X: values[o], Y: values[o+1], Z: values[o+2], W: values[o+3]}
}

func readVec3(values []float32, k int) math3d.Vec3 {
	o := k * 3
	return math3d.Vec3{X: values[o], Y: values[o+1], Z: values[o+2]}
}
