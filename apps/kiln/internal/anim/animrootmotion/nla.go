package animrootmotion

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// LayerClips composites Overlay onto Base with a Blender NLA blend mode (NLAModes), bone masking, offset, repeats or a loop over the base's length and either ease-in/ease-out envelopes or an animated influence curve.
func LayerClips(doc *gltf.Document, o animcore.NLAOptions) (scenecore4.GLBNodeAnimation, animcore.NLAReport, error) {
	mode := o.Mode
	if mode == "" {
		mode = animcore.NLAModeReplace
	}
	addRef := o.AddRef
	if addRef == "" {
		addRef = animcore.NLAAddRefFirst
		if mode == animcore.NLAModeCombine {
			addRef = animcore.NLAAddRefRest
		}
	}
	repeat := o.Repeat
	if repeat == 0 {
		repeat = 1
	}
	rep := animcore.NLAReport{
		Base:    o.Base,
		Overlay: o.Overlay,
		Mode:    mode,
		Mask:    o.Mask,
		Offset:  animcore.R6(o.Offset),
		Weight:  animcore.R6(o.Weight),
		EaseIn:  animcore.R6(o.EaseIn),
		EaseOut: animcore.R6(o.EaseOut),
		Repeat:  repeat,
		Loop:    o.Loop,
		Hold:    o.Hold,
	}
	if animcore.NlaUsesRef(mode) {
		rep.AddRef = addRef
	}
	if len(o.Influence) > 0 {
		rep.Influence = o.Influence
		rep.Weight = animcore.R6(animcore.NlaPeakInfluence(o.Influence))
	}
	var none scenecore4.GLBNodeAnimation
	if o.FPS <= 0 {
		return none, rep, errors.New("clip layer: fps must be positive")
	}
	if !slices.Contains(animcore.NLAModes, mode) {
		return none, rep, fmt.Errorf("clip layer: unknown mode %q (want %s)", mode, strings.Join(animcore.NLAModes, ", "))
	}
	if addRef != animcore.NLAAddRefFirst && addRef != animcore.NLAAddRefRest && addRef != animcore.NLAAddRefDelta {
		return none, rep, fmt.Errorf("clip layer: unknown add-ref %q (want first, rest or delta)", addRef)
	}
	if addRef == animcore.NLAAddRefDelta && mode != animcore.NLAModeAdd {
		return none, rep, fmt.Errorf("clip layer: a delta overlay is added, so it takes mode add, not %s", mode)
	}
	maxWeight := 1.0
	if mode == animcore.NLAModeAdd {
		maxWeight = animcore.NLAMaxWeight
	}
	if o.Weight < 0 || o.Weight > maxWeight || math.IsNaN(o.Weight) || math.IsInf(o.Weight, 0) {
		return none, rep, fmt.Errorf("clip layer: weight must be in [0, %g] for mode %s, got %g", maxWeight, mode, o.Weight)
	}
	if o.Offset < 0 || math.IsNaN(o.Offset) || math.IsInf(o.Offset, 0) {
		return none, rep, fmt.Errorf("clip layer: offset must be finite and nonnegative, got %g", o.Offset)
	}
	if o.EaseIn < 0 || math.IsNaN(o.EaseIn) || math.IsInf(o.EaseIn, 0) {
		return none, rep, fmt.Errorf("clip layer: ease-in must be finite and nonnegative, got %g", o.EaseIn)
	}
	if o.EaseOut < 0 || math.IsNaN(o.EaseOut) || math.IsInf(o.EaseOut, 0) {
		return none, rep, fmt.Errorf("clip layer: ease-out must be finite and nonnegative, got %g", o.EaseOut)
	}
	if repeat < 1 {
		return none, rep, fmt.Errorf("clip layer: repeat must be at least 1, got %d", repeat)
	}
	if len(o.Influence) > 0 && (o.EaseIn > 0 || o.EaseOut > 0) {
		return none, rep, errors.New("clip layer: an influence curve replaces ease-in and ease-out")
	}
	if o.Hold && (o.Loop || o.EaseOut > 0) {
		return none, rep, errors.New("clip layer: hold keeps the overlay's last pose, so it takes neither a loop nor an ease-out")
	}
	weight := o.Weight
	if len(o.Influence) > 0 {
		weight = animcore.NlaPeakInfluence(o.Influence)
	}

	baseIdx := animcore.FindClipIndex(doc, o.Base)
	if baseIdx < 0 {
		return none, rep, fmt.Errorf("clip layer: the model has no base clip %q (it has %v)", o.Base, animcore.AvailableClipNames(doc))
	}
	overIdx := animcore.FindClipIndex(doc, o.Overlay)
	if overIdx < 0 {
		return none, rep, fmt.Errorf("clip layer: the model has no overlay clip %q (it has %v)", o.Overlay, animcore.AvailableClipNames(doc))
	}

	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	masked, maskedNames, err := animcore.ResolveBoneMask(doc, rig, o.Map, o.Mask, o.MaskChildren)
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: %w", err)
	}
	if o.Mask != "" {
		rep.MaskedBones = maskedNames
	}

	basePlayer, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = basePlayer.Play(baseIdx)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: base %q: %w", o.Base, err)
	}
	basePlayer.SetLoop(false)

	overPlayer, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = overPlayer.Play(overIdx)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: overlay %q: %w", o.Overlay, err)
	}
	overPlayer.SetLoop(false)

	baseClip, err := anim3d.ClipFromGLTF(doc, baseIdx)
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: base %q: %w", o.Base, err)
	}
	overClip, err := anim3d.ClipFromGLTF(doc, overIdx)
	if err != nil {
		return none, rep, fmt.Errorf("clip layer: overlay %q: %w", o.Overlay, err)
	}

	baseDur := basePlayer.Duration().Seconds()
	overDur := overPlayer.Duration().Seconds()
	if o.Loop {
		if o.Offset >= baseDur {
			return none, rep, fmt.Errorf("clip layer: a looped overlay ends with the base clip, so offset %g must be before its end at %g s", o.Offset, baseDur)
		}
		repeat = 1
		if overDur > 0 {
			repeat = max(1, int(math.Ceil((baseDur-o.Offset)/overDur-1e-6)))
		}
		rep.Repeat = repeat
	}
	span := overDur * float64(repeat)
	if o.Loop {
		span = baseDur - o.Offset
	}
	dur := max(baseDur, o.Offset+span)
	if dur <= 0 {
		return none, rep, fmt.Errorf("clip layer: clips %q and %q have no length", o.Base, o.Overlay)
	}

	sampleBase := func(t float64) []math3d.Transform {
		basePlayer.Seek(time.Duration(math.Round(min(baseDur, max(0, t)) * float64(time.Second))))
		return slices.Clone(basePlayer.LocalTransforms())
	}
	sampleOver := func(t float64) []math3d.Transform {
		overPlayer.Seek(time.Duration(math.Round(min(overDur, max(0, t)) * float64(time.Second))))
		return slices.Clone(overPlayer.LocalTransforms())
	}

	var addRefPose []math3d.Transform
	// keyed says which of a delta overlay's joints it moves, turns and scales, as the player gives the others their rest pose.
	var keyed []map[gltf.TargetPath]bool
	if addRef == animcore.NLAAddRefDelta {
		keyed = make([]map[gltf.TargetPath]bool, len(doc.Nodes))
		for _, ch := range doc.Animations[overIdx].Channels {
			if n := ch.TargetNode; n >= 0 && n < len(keyed) {
				if keyed[n] == nil {
					keyed[n] = map[gltf.TargetPath]bool{}
				}
				keyed[n][ch.Path] = true
			}
		}
	} else if animcore.NlaUsesRef(mode) {
		if addRef == animcore.NLAAddRefRest {
			addRefPose = rp.RestLocal
		} else {
			addRefPose = sampleOver(0)
		}
	}

	// overlayAt returns the overlay's local sample time and effective influence weight at output time t.
	overlayAt := func(t float64) (float64, float32) {
		if weight <= 0 {
			return 0, 0
		}
		u := t - o.Offset
		if u < -1e-9 || (u > span+1e-9 && !o.Hold) {
			return 0, 0
		}
		u = min(span, max(0, u))
		env := 1.0
		w := o.Weight
		if len(o.Influence) > 0 {
			w = sampleNLAInfluence(o.Influence, t)
		}
		if o.EaseIn > 0 && u < o.EaseIn {
			env *= animcore.Smoothstep(0, o.EaseIn, u)
		}
		if o.EaseOut > 0 && span-u < o.EaseOut {
			env *= animcore.Smoothstep(0, o.EaseOut, span-u)
		}
		var overT float64
		if overDur > 0 {
			overT = math.Mod(u, overDur)
			// The last frame ends a whole cycle rather than starting one more.
			if u >= span-1e-9 && (!o.Loop || overT < 1e-9 || overDur-overT < 1e-9) {
				overT = overDur
			}
		}
		return overT, float32(w * env)
	}

	c := animcore.SampledClip{Times: animcore.FrameTimes(dur, o.FPS)}
	c.Frames = make([][]math3d.Transform, len(c.Times))
	for k, t := range c.Times {
		basePose := sampleBase(t)
		overT, w := overlayAt(t)
		if w <= 0 {
			c.Frames[k] = basePose
			continue
		}
		overPose := sampleOver(overT)
		out := slices.Clone(basePose)
		for j := range out {
			if !masked[j] {
				continue
			}
			b := basePose[j]
			ov := overPose[j]
			if keyed != nil {
				out[j] = addDelta(b, ov, keyed[j], w)
			} else if mode == animcore.NLAModeAdd {
				ref := addRefPose[j]
				out[j].Pos = b.Pos.Add(ov.Pos.Sub(ref.Pos).Scale(w))
				out[j].Scale = b.Scale.Add(ov.Scale.Sub(ref.Scale).Scale(w))
				delta := ov.Rot.Norm().Mul(ref.Rot.Norm().Inverse()).Norm()
				if delta.W < 0 {
					delta = math3d.Quat{X: -delta.X, Y: -delta.Y, Z: -delta.Z, W: -delta.W}
				}
				out[j].Rot = math3d.QuatIdentity().Slerp(delta, w).Norm().Mul(b.Rot.Norm()).Norm()
			} else if mode != animcore.NLAModeReplace {
				var ref math3d.Transform
				if addRefPose != nil {
					ref = addRefPose[j]
				}
				out[j] = animcore.BlendNLAExtra(mode, b, ov, ref, w)
			} else {
				out[j].Pos = b.Pos.Lerp(ov.Pos, w)
				out[j].Scale = b.Scale.Lerp(ov.Scale, w)
				bq := b.Rot.Norm()
				oq := ov.Rot.Norm()
				if bq.Dot(oq) < 0 {
					oq = math3d.Quat{X: -oq.X, Y: -oq.Y, Z: -oq.Z, W: -oq.W}
				}
				out[j].Rot = bq.Slerp(oq, w).Norm()
			}
		}
		c.Frames[k] = out
	}

	an := rp.Animation("", c)
	animcore.LayerMorphs(&an, doc, baseIdx, overIdx, mode, addRef, animcore.MaskGlobs(o.Mask), c.Times, baseDur, overlayAt)

	for _, ev := range baseClip.Events {
		t := float64(ev.Time)
		if t >= -1e-6 && t <= dur+1e-6 {
			an.Events = append(an.Events, scenecore2.GLBClipEvent{
				Time:    float32(animcore.R6(min(dur, max(0, t)))),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
	}
	if weight > 0 && !o.BaseEventsOnly {
		for r := range repeat {
			shift := o.Offset + float64(r)*overDur
			for _, ev := range overClip.Events {
				t := shift + float64(ev.Time)
				if t >= -1e-6 && t <= dur+1e-6 {
					an.Events = append(an.Events, scenecore2.GLBClipEvent{
						Time:    float32(animcore.R6(min(dur, max(0, t)))),
						Name:    ev.Name,
						Payload: ev.Payload,
						Data:    ev.Data,
					})
				}
			}
		}
	}
	slices.SortStableFunc(an.Events, func(a, b scenecore2.GLBClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	for _, e := range an.Events {
		rep.Events = append(rep.Events, animcore.GaitEvent{Time: float64(e.Time), Name: e.Name, Payload: e.Payload})
	}
	rep.Duration, rep.Frames = animcore.R6(dur), len(c.Times)
	return an, rep, nil
}

// addDelta adds the paths a delta clip keys for a joint, d, to its pose b at weight w: a move, a turn before b's own and a scale factor.
func addDelta(b, d math3d.Transform, keyed map[gltf.TargetPath]bool, w float32) math3d.Transform {
	if keyed[gltf.PathTranslation] {
		b.Pos = b.Pos.Add(d.Pos.Scale(w))
	}
	if keyed[gltf.PathScale] {
		one := math3d.Vec3{X: 1, Y: 1, Z: 1}
		b.Scale = b.Scale.Mul(one.Add(d.Scale.Sub(one).Scale(w)))
	}
	if keyed[gltf.PathRotation] {
		q := d.Rot.Norm()
		if q.W < 0 {
			q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
		}
		b.Rot = math3d.QuatIdentity().Slerp(q, w).Norm().Mul(b.Rot.Norm()).Norm()
	}
	return b
}
