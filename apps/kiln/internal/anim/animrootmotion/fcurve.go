package animrootmotion

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// ApplyFCurve applies Blender-style F-Curve modifiers (smooth, noise, rotation limits, stepped holds) and RDP keyframe decimation to a clip.
func ApplyFCurve(doc *gltf.Document, o animbvh.FCurveOptions) (scenecore4.GLBNodeAnimation, animbvh.FCurveReport, error) {
	rep := animbvh.FCurveReport{
		Source: o.Clip,
		Mask:   o.Mask,
	}
	var none scenecore4.GLBNodeAnimation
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
	if o.Cycles != "" && o.Cycles != animbvh.CycleRepeat && o.Cycles != animbvh.CycleRepeatOffset && o.Cycles != animbvh.CycleMirrored {
		return none, rep, fmt.Errorf("clip curve: unknown cycles mode %q (want %s, %s or %s)", o.Cycles, animbvh.CycleRepeat, animbvh.CycleRepeatOffset, animbvh.CycleMirrored)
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

	ai := animcore.FindClipIndex(doc, o.Clip)
	if ai < 0 {
		return none, rep, diag.Usagef("clip curve: the model has no clip %q (it has %v)", o.Clip, animcore.AvailableClipNames(doc))
	}
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip curve: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	masked, maskedNames, err := animcore.ResolveBoneMask(doc, rig, o.Map, o.Mask, o.MaskChildren)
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
		if o.Cycles == animbvh.CycleMirrored && ci%2 == 1 {
			return srcDur - localT, ci
		}
		return localT, ci
	}

	var cycleDisp []math3d.Vec3
	if o.Cycles == animbvh.CycleRepeatOffset {
		player.Seek(0)
		startPose := slices.Clone(player.LocalTransforms())
		player.Seek(time.Duration(math.Round(srcDur * float64(time.Second))))
		endPose := slices.Clone(player.LocalTransforms())
		cycleDisp = make([]math3d.Vec3, len(startPose))
		for j := range startPose {
			cycleDisp[j] = endPose[j].Pos.Sub(startPose[j].Pos)
		}
	}

	c := animcore.SampledClip{Times: animcore.FrameTimes(dur, o.FPS)}
	c.Frames = make([][]math3d.Transform, len(c.Times))
	for k, t := range c.Times {
		sampleT, ci := mapCycleTime(t)
		player.Seek(time.Duration(math.Round(sampleT * float64(time.Second))))
		row := slices.Clone(player.LocalTransforms())
		if o.Cycles == animbvh.CycleRepeatOffset && ci > 0 {
			scale := float32(ci)
			for j := range row {
				if masked[j] && cycleDisp[j].LenSq() > 1e-12 {
					row[j].Pos = row[j].Pos.Add(cycleDisp[j].Scale(scale))
				}
			}
		}
		c.Frames[k] = row
	}

	// Track which joints have authored translation motion before noise so we only perturb translating/root bones.
	hasTranslation := make([]bool, len(rp.RestLocal))
	for j := range hasTranslation {
		if rp.Parents[j] < 0 {
			hasTranslation[j] = true
			continue
		}
		for _, f := range c.Frames {
			if !f[j].Pos.ApproxEqual(rp.RestLocal[j].Pos, 1e-6) {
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
		animbvh.SmoothSampledClip(&c, masked, o.Smooth, win)
	}

	// 2. Noise
	if o.Noise > 0 {
		freq := o.NoiseFreq
		if freq <= 0 {
			freq = 2.0
		}
		rep.Noise = animcore.R6(o.Noise)
		rep.NoiseFreq = animcore.R6(freq)
		rep.NoiseSeed = o.NoiseSeed
		animbvh.ApplyNoiseToClip(&c, masked, hasTranslation, o.Noise, freq, o.NoiseSeed)
	}

	// 3. Envelope (scale pose delta from rest pose)
	if len(o.Envelope) > 0 {
		rep.Envelope = slices.Clone(o.Envelope)
		animbvh.ApplyEnvelopeToClip(&c, rp.RestLocal, masked, o.Envelope)
	}

	// 4. Rotation limits
	if o.LimitRot != nil {
		lim := *o.LimitRot
		rep.LimitRot = &lim
		animbvh.ApplyRotLimitsToClip(&c, masked, lim)
	}

	an := rp.Animation("", c)
	// Sample morph weight channels from source clip.
	animbvh.SampleMorphsForCurveMapped(&an, doc, ai, c.Times, func(t float64) float64 {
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
		animbvh.ApplySteppedToAnimation(&an, masked, o.Mask == "", o.Step)
	}

	// 5. Keyframe decimation (RDP)
	if o.Simplify > 0 {
		rep.Simplify = animcore.R6(o.Simplify)
		animbvh.ApplySimplifyToAnimation(&an, masked, o.Mask == "", o.Simplify)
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
			if o.Cycles == animbvh.CycleMirrored && r%2 == 1 {
				et = srcDur - et
			}
			t := float64(r)*srcDur + et
			an.Events = append(an.Events, scenecore2.GLBClipEvent{
				Time:    float32(animcore.R6(min(dur, max(0, t)))),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
	}
	slices.SortStableFunc(an.Events, func(a, b scenecore2.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	for _, e := range an.Events {
		rep.Events = append(rep.Events, animcore.GaitEvent{Time: float64(e.Time), Name: e.Name, Payload: e.Payload})
	}
	rep.Duration, rep.Frames = animcore.R6(dur), len(c.Times)
	return an, rep, nil
}
