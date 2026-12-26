package animimport

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Clip event editor and 2D locomotion blend-space CLI operation names.
const (
	ClipEvents  = "events"
	ClipBlend2D = "blend2d"
)

// ClipEventSpec is one parsed gameplay event specification (time in seconds, name, optional payload).
type ClipEventSpec struct {
	Time    float64
	Name    string
	Payload string
}

// ClipEventsOptions configures EditClipEvents.
type ClipEventsOptions struct {
	// Clip names the animation clip in the document to inspect or edit.
	Clip string
	// Add appends new gameplay events at their specified timestamps, clamped to [0, duration].
	Add []ClipEventSpec
	// Remove drops every existing event whose Name matches an entry in Remove.
	Remove []string
	// Clear removes all existing events before applying Add or AutoFootsteps.
	Clear bool
	// Shift adds Shift seconds to kept existing event timestamps, clamped to [0, duration].
	Shift float64
	// AutoFootsteps detects left/right foot plant onsets and inserts footstep_l / footstep_r events.
	AutoFootsteps bool
	// Map maps humanoid roles to rig bone names for AutoFootsteps; nil infers from VRM metadata or bone names.
	Map *anim3d.BoneMap
	// Feet names the joints AutoFootsteps tracks, any nodes of the file; empty uses the rig's left and right feet.
	Feet []string
	// KeepKeys leaves the clip's keys alone: the returned animation carries only the events, for SetClipEventsGLB to write into the clip's extras. Without it the clip is resampled at FPS into a new animation.
	KeepKeys bool
	// FPS is the sample rate in frames per second (default 30) used for footstep detection and output resampling.
	FPS int
	// ReadOnly inspects existing events without synthesizing an output GLBNodeAnimation.
	ReadOnly bool
}

// ClipEventsReport summarizes what EditClipEvents inspected or changed.
type ClipEventsReport struct {
	Clip              string               `json:"clip"`
	Duration          float64              `json:"duration"`
	BeforeCount       int                  `json:"beforeCount"`
	AfterCount        int                  `json:"afterCount"`
	Added             int                  `json:"added,omitempty"`
	Removed           int                  `json:"removed,omitempty"`
	Shifted           float64              `json:"shifted,omitempty"`
	AutoFootsteps     bool                 `json:"autoFootsteps,omitempty"`
	DetectedFootsteps int                  `json:"detectedFootsteps,omitempty"`
	LeftFootBone      string               `json:"leftFootBone,omitempty"`
	RightFootBone     string               `json:"rightFootBone,omitempty"`
	Events            []animcore.GaitEvent `json:"events"`
}

// Blend2DInput is one weighted input clip in a multi-clip phase blend.
type Blend2DInput struct {
	Clip   string  `json:"clip"`
	Weight float64 `json:"weight"`
}

// Blend2DOptions configures BlendClips2D.
type Blend2DOptions struct {
	// Inputs are 2 to 4 weighted clips blended on normalized phase u in [0, 1].
	// Weights must be nonnegative with positive sum; they are normalized to sum to 1.
	Inputs []Blend2DInput
	// FPS is the output sample rate in frames per second (default 30).
	FPS int
	// Duration optionally overrides the weighted average duration (0 uses weighted average).
	Duration float64
}

// Blend2DReport describes what BlendClips2D synthesized.
type Blend2DReport struct {
	Inputs   []Blend2DInput       `json:"inputs"`
	Duration float64              `json:"duration"`
	Frames   int                  `json:"frames"`
	Events   []animcore.GaitEvent `json:"events,omitempty"`
}

// ParseEventSpecs parses comma-separated time:name[:payload] specifications (e.g. "0.25:hit_start,12f:hit_end:heavy"), where a time with an f suffix is a frame at fps.
func ParseEventSpecs(s string, fps int) ([]ClipEventSpec, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, errors.New("events: empty -add specification")
	}
	parts := strings.Split(trimmed, ",")
	out := make([]ClipEventSpec, 0, len(parts))
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			return nil, fmt.Errorf("events: empty entry in %q", s)
		}
		fields := strings.SplitN(tok, ":", 3)
		if len(fields) < 2 {
			return nil, fmt.Errorf("events: invalid event %q (want time:name or time:name:payload)", tok)
		}
		at, scale := strings.TrimSpace(fields[0]), 1.0
		if f, ok := strings.CutSuffix(at, "f"); ok {
			if fps < 1 {
				return nil, fmt.Errorf("events: frame time in %q needs a positive fps", tok)
			}
			at, scale = f, 1/float64(fps)
		}
		t, err := strconv.ParseFloat(at, 64)
		if err != nil || math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
			return nil, fmt.Errorf("events: invalid timestamp in %q (want finite nonnegative seconds or frames with an f suffix)", tok)
		}
		t *= scale
		name := strings.TrimSpace(fields[1])
		if name == "" {
			return nil, fmt.Errorf("events: missing event name in %q", tok)
		}
		var payload string
		if len(fields) == 3 {
			payload = strings.TrimSpace(fields[2])
		}
		out = append(out, ClipEventSpec{Time: t, Name: name, Payload: payload})
	}
	return out, nil
}

// ParseBlend2DInputs parses comma-separated clip:weight pairs (2 to 4 inputs, e.g. "walk_fwd:0.5,walk_left:0.5").
func ParseBlend2DInputs(s string) ([]Blend2DInput, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil, errors.New("blend2d: empty -clips specification (want clip1:w1,clip2:w2[,...])")
	}
	parts := strings.Split(trimmed, ",")
	out := make([]Blend2DInput, 0, len(parts))
	var wSum float64
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			return nil, fmt.Errorf("blend2d: empty entry in %q", s)
		}
		colon := strings.LastIndex(tok, ":")
		if colon <= 0 || colon == len(tok)-1 {
			return nil, fmt.Errorf("blend2d: invalid entry %q (want clip:weight)", tok)
		}
		clipName := strings.TrimSpace(tok[:colon])
		if clipName == "" {
			return nil, fmt.Errorf("blend2d: missing clip name in %q", tok)
		}
		w, err := strconv.ParseFloat(strings.TrimSpace(tok[colon+1:]), 64)
		if err != nil || math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
			return nil, fmt.Errorf("blend2d: invalid weight in %q (want finite nonnegative number)", tok)
		}
		wSum += w
		out = append(out, Blend2DInput{Clip: clipName, Weight: w})
	}
	if len(out) < 2 || len(out) > 4 {
		return nil, fmt.Errorf("blend2d: requires 2 to 4 input clips, got %d", len(out))
	}
	if wSum <= 0 {
		return nil, errors.New("blend2d: total weight must be positive")
	}
	return out, nil
}

// EditClipEvents inspects or edits gameplay events on a named glTF animation clip, optionally detecting left/right footstep plant onsets automatically.
func EditClipEvents(doc *gltf.Document, o ClipEventsOptions) (scenecore4.GLBNodeAnimation, ClipEventsReport, error) {
	fps := o.FPS
	if fps == 0 {
		fps = 30
	}
	rep := ClipEventsReport{
		Clip:          o.Clip,
		AutoFootsteps: o.AutoFootsteps,
		Events:        []animcore.GaitEvent{},
	}
	var none scenecore4.GLBNodeAnimation
	if fps < 1 || fps > 240 {
		return none, rep, fmt.Errorf("clip events: fps must be between 1 and 240, got %d", fps)
	}
	if math.IsNaN(o.Shift) || math.IsInf(o.Shift, 0) {
		return none, rep, fmt.Errorf("clip events: shift must be finite, got %g", o.Shift)
	}
	ai := animcore.FindClipIndex(doc, o.Clip)
	if ai < 0 {
		return none, rep, diag.Usagef("clip events: the model has no clip %q (it has %v)", o.Clip, animcore.AvailableClipNames(doc))
	}
	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return none, rep, fmt.Errorf("clip events: %q: %w", o.Clip, err)
	}
	player.SetLoop(false)
	dur := player.Duration().Seconds()
	rep.Duration = animcore.R6(dur)

	srcClip, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return none, rep, fmt.Errorf("clip events: %q: %w", o.Clip, err)
	}
	rep.BeforeCount = len(srcClip.Events)

	if o.ReadOnly {
		events := make([]scenecore2.GLBClipEvent, 0, len(srcClip.Events))
		for _, ev := range srcClip.Events {
			events = append(events, scenecore2.GLBClipEvent{
				Time:    float32(animcore.R6(float64(ev.Time))),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
		animcore.SortGLBClipEvents(events)
		rep.AfterCount = len(events)
		rep.Events = toGaitEvents(events)
		return none, rep, nil
	}

	if dur <= 0 {
		return none, rep, fmt.Errorf("clip events: %q has no length", o.Clip)
	}

	removeSet := make(map[string]bool, len(o.Remove))
	for _, r := range o.Remove {
		if name := strings.TrimSpace(r); name != "" {
			removeSet[name] = true
		}
	}

	var events []scenecore2.GLBClipEvent
	var removed, added int
	if o.Clear {
		removed = len(srcClip.Events)
	} else {
		for _, ev := range srcClip.Events {
			if removeSet[ev.Name] {
				removed++
				continue
			}
			t := float64(ev.Time) + o.Shift
			t = min(dur, max(0, t))
			events = append(events, scenecore2.GLBClipEvent{
				Time:    float32(animcore.R6(t)),
				Name:    ev.Name,
				Payload: ev.Payload,
				Data:    ev.Data,
			})
		}
	}

	if o.AutoFootsteps {
		detected, leftBone, rightBone, err := clipEventFootsteps(doc, ai, fps, o.Map, o.Feet)
		if err != nil {
			return none, rep, fmt.Errorf("clip events: auto-footsteps: %w", err)
		}
		rep.LeftFootBone = leftBone
		rep.RightFootBone = rightBone
		rep.DetectedFootsteps = len(detected)
		for _, ev := range detected {
			if !animcore.HasNearbyClipEvent(events, ev.Name, float64(ev.Time), 0.05) {
				events = append(events, ev)
				added++
			}
		}
	}

	for _, spec := range o.Add {
		if math.IsNaN(spec.Time) || math.IsInf(spec.Time, 0) || spec.Time < 0 {
			return none, rep, fmt.Errorf("clip events: invalid add time %g for %q", spec.Time, spec.Name)
		}
		if strings.TrimSpace(spec.Name) == "" {
			return none, rep, errors.New("clip events: added event name must not be empty")
		}
		t := min(dur, max(0, spec.Time))
		events = append(events, scenecore2.GLBClipEvent{
			Time:    float32(animcore.R6(t)),
			Name:    strings.TrimSpace(spec.Name),
			Payload: spec.Payload,
		})
		added++
	}

	animcore.SortGLBClipEvents(events)

	rep.AfterCount = len(events)
	rep.Added = added
	rep.Removed = removed
	rep.Shifted = animcore.R6(o.Shift)
	rep.Events = toGaitEvents(events)
	if o.KeepKeys {
		return scenecore4.GLBNodeAnimation{Name: o.Clip, Events: events}, rep, nil
	}

	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip events: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	c := animcore.SampledClip{Times: animcore.FrameTimes(dur, fps)}
	c.Frames = make([][]math3d.Transform, len(c.Times))
	for k, t := range c.Times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		c.Frames[k] = slices.Clone(player.LocalTransforms())
	}
	an := rp.Animation(o.Clip, c)
	copyClipMorphs(&an, doc, ai, c.Times, dur)
	an.Events = events
	return an, rep, nil
}

// clipEventFootsteps detects footstep events with the contact detector on the named feet, or with DetectFootsteps on the rig's feet when none are named.
func clipEventFootsteps(doc *gltf.Document, ai, fps int, bm *anim3d.BoneMap, feet []string) ([]scenecore2.GLBClipEvent, string, string, error) {
	if len(feet) == 0 {
		return DetectFootsteps(doc, ai, fps, bm)
	}
	contacts, err := animrootmotion.DetectFootContacts(doc, ai, feet, float64(max(fps, 30)), 0, 0)
	if err != nil {
		return nil, "", "", err
	}
	var events []scenecore2.GLBClipEvent
	var left, right string
	for _, c := range contacts {
		switch c.Marker {
		case "footstep_l":
			left = c.Foot
		case "footstep_r":
			right = c.Foot
		}
		if c.Onset {
			events = append(events, scenecore2.GLBClipEvent{Time: float32(c.Start), Name: c.Marker})
		}
	}
	animcore.SortGLBClipEvents(events)
	return events, left, right, nil
}

// DetectFootsteps samples animation ai and detects left/right foot plant onset moments from world foot height and speed minima.
func DetectFootsteps(doc *gltf.Document, ai, fps int, bm *anim3d.BoneMap) ([]scenecore2.GLBClipEvent, string, string, error) {
	if ai < 0 || ai >= len(doc.Animations) {
		return nil, "", "", fmt.Errorf("animation index %d out of range", ai)
	}
	mj, err := animrootmotion.ResolveMotionRigJoints(doc, bm)
	if err != nil {
		return nil, "", "", err
	}
	player, err := anim3d.NewPlayer(doc)
	if err == nil {
		err = player.Play(ai)
	}
	if err != nil {
		return nil, "", "", err
	}
	player.SetLoop(false)
	dur := player.Duration().Seconds()
	if dur <= 0 {
		return nil, "", "", errors.New("clip has no length")
	}

	sampleFPS := max(fps, 30)
	times := animcore.FrameTimes(dur, sampleFPS)
	n := len(times)
	leftPos := make([]math3d.Vec3, n)
	rightPos := make([]math3d.Vec3, n)
	for k, t := range times {
		player.Seek(time.Duration(math.Round(min(dur, max(0, t)) * float64(time.Second))))
		g := mj.Rp.Globals(player.LocalTransforms())
		leftPos[k] = g[mj.LeftFoot].Pos
		rightPos[k] = g[mj.RightFoot].Pos
	}

	leftVel := animclipedit.FiniteDiffVec3(leftPos, times)
	rightVel := animclipedit.FiniteDiffVec3(rightPos, times)

	legScale := float64(mj.Rp.RestG[mj.Hips].Pos.Y) - min(mj.RestLeftY, mj.RestRightY)
	if legScale < 0.2 {
		legScale = max(0.2, float64(mj.Rp.RestG[mj.Hips].Pos.Y))
	}

	leftTimes := detectSingleFootPlants(leftPos, leftVel, times, legScale)
	rightTimes := detectSingleFootPlants(rightPos, rightVel, times, legScale)

	events := make([]scenecore2.GLBClipEvent, 0, len(leftTimes)+len(rightTimes))
	for _, t := range leftTimes {
		events = append(events, scenecore2.GLBClipEvent{Time: float32(animcore.R6(t)), Name: "footstep_l"})
	}
	for _, t := range rightTimes {
		events = append(events, scenecore2.GLBClipEvent{Time: float32(animcore.R6(t)), Name: "footstep_r"})
	}
	animcore.SortGLBClipEvents(events)
	return events, mj.Rig.BoneName(mj.LeftFoot), mj.Rig.BoneName(mj.RightFoot), nil
}

// detectSingleFootPlants finds foot-plant onset timestamps for one foot from its world positions and velocities.
func detectSingleFootPlants(pos, vel []math3d.Vec3, times []float64, legScale float64) []float64 {
	n := len(pos)
	if n < 3 {
		return nil
	}
	minY, maxY := float64(pos[0].Y), float64(pos[0].Y)
	for _, p := range pos[1:] {
		y := float64(p.Y)
		minY = min(minY, y)
		maxY = max(maxY, y)
	}
	rangeY := maxY - minY
	// Feet that never lift meaningfully (e.g. idle clips) produce no footsteps.
	if rangeY < 0.015*legScale {
		return nil
	}

	groundThr := minY + min(0.05*legScale, 0.22*rangeY)
	riseVelThr := 0.25 * legScale

	planted := make([]bool, n)
	for k := range n {
		y := float64(pos[k].Y)
		vy := float64(vel[k].Y)
		planted[k] = y <= groundThr && vy <= riseVelThr
	}

	// Collect contiguous planted spans.
	type span struct{ start, end int }
	var spans []span
	for k := 0; k < n; {
		if !planted[k] {
			k++
			continue
		}
		s := k
		for k < n && planted[k] {
			k++
		}
		spans = append(spans, span{start: s, end: k - 1})
	}
	if len(spans) == 0 {
		return nil
	}

	// If the clip wraps around in stance (both frame 0 and last frame are planted),
	// the initial span starting at 0 is a continuation of the tail span.
	const minStepGap = 0.18
	var out []float64
	for idx, sp := range spans {
		if sp.start == 0 {
			// Skip already-planted start unless the foot was descending into frame 0 and not wrapped from end.
			if idx == 0 && len(spans) > 1 && spans[len(spans)-1].end == n-1 {
				continue
			}
			if float64(vel[0].Y) >= -0.05*legScale {
				continue
			}
		}
		// Pick the onset frame within the first few frames of the span where height and downward speed settle.
		best := sp.start
		bestScore := math.Inf(1)
		limit := min(sp.end, sp.start+3)
		for k := sp.start; k <= limit; k++ {
			hNorm := (float64(pos[k].Y) - minY) / max(rangeY, 1e-6)
			vNorm := math.Abs(float64(vel[k].Y)) / max(legScale, 1e-6)
			score := hNorm + 0.25*vNorm
			if score < bestScore {
				bestScore = score
				best = k
			}
		}
		t := times[best]
		if len(out) > 0 && t-out[len(out)-1] < minStepGap {
			continue
		}
		out = append(out, t)
	}
	return out
}

// BlendClips2D synthesizes a new glTF animation clip by multi-clip weighted blending of 2-4 input clips on normalized phase u in [0, 1].
func BlendClips2D(doc *gltf.Document, o Blend2DOptions) (scenecore4.GLBNodeAnimation, Blend2DReport, error) {
	fps := o.FPS
	if fps == 0 {
		fps = 30
	}
	var rep Blend2DReport
	var none scenecore4.GLBNodeAnimation
	if fps < 1 || fps > 240 {
		return none, rep, fmt.Errorf("clip blend2d: fps must be between 1 and 240, got %d", fps)
	}
	if len(o.Inputs) < 2 || len(o.Inputs) > 4 {
		return none, rep, fmt.Errorf("clip blend2d: requires 2 to 4 input clips, got %d", len(o.Inputs))
	}
	if o.Duration < 0 || math.IsNaN(o.Duration) || math.IsInf(o.Duration, 0) {
		return none, rep, fmt.Errorf("clip blend2d: duration must be finite and nonnegative, got %g", o.Duration)
	}

	var wSum float64
	for _, in := range o.Inputs {
		if strings.TrimSpace(in.Clip) == "" {
			return none, rep, errors.New("clip blend2d: input clip name must not be empty")
		}
		if math.IsNaN(in.Weight) || math.IsInf(in.Weight, 0) || in.Weight < 0 {
			return none, rep, fmt.Errorf("clip blend2d: weight for %q must be finite and nonnegative, got %g", in.Clip, in.Weight)
		}
		wSum += in.Weight
	}
	if wSum <= 0 {
		return none, rep, errors.New("clip blend2d: total weight must be positive")
	}

	m := len(o.Inputs)
	weights := make([]float64, m)
	indices := make([]int, m)
	players := make([]*anim3d.Player, m)
	clips := make([]*anim3d.Clip, m)
	durs := make([]float64, m)
	rep.Inputs = make([]Blend2DInput, m)

	for i, in := range o.Inputs {
		weights[i] = in.Weight / wSum
		in.Clip = animcore.ClipSelectorName(doc, in.Clip)
		rep.Inputs[i] = Blend2DInput{Clip: in.Clip, Weight: animcore.R6(weights[i])}

		ai := animcore.FindClipIndex(doc, in.Clip)
		if ai < 0 {
			return none, rep, diag.Usagef("clip blend2d: the model has no clip %q (it has %v)", in.Clip, animcore.AvailableClipNames(doc))
		}
		indices[i] = ai

		p, err := anim3d.NewPlayer(doc)
		if err == nil {
			err = p.Play(ai)
		}
		if err != nil {
			return none, rep, fmt.Errorf("clip blend2d: %q: %w", in.Clip, err)
		}
		p.SetLoop(false)
		d := p.Duration().Seconds()
		if d <= 0 {
			return none, rep, fmt.Errorf("clip blend2d: clip %q has no length", in.Clip)
		}
		cl, err := anim3d.ClipFromGLTF(doc, ai)
		if err != nil {
			return none, rep, fmt.Errorf("clip blend2d: %q: %w", in.Clip, err)
		}
		players[i] = p
		clips[i] = cl
		durs[i] = d
	}

	dur := o.Duration
	if dur == 0 {
		for i := range m {
			dur += weights[i] * durs[i]
		}
	}
	if dur <= 0 {
		return none, rep, errors.New("clip blend2d: blended duration must be positive")
	}

	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return none, rep, fmt.Errorf("clip blend2d: %w", err)
	}
	rp := animclipedit.NewRigPose(rig)
	nJoints := rig.JointCount()

	c := animcore.SampledClip{Times: animcore.FrameTimes(dur, fps)}
	c.Frames = make([][]math3d.Transform, len(c.Times))
	poses := make([][]math3d.Transform, m)
	qBuf := make([]math3d.Quat, m)

	for k, t := range c.Times {
		u := min(1.0, max(0.0, t/dur))
		for i := range m {
			ti := u * durs[i]
			players[i].Seek(time.Duration(math.Round(min(durs[i], max(0, ti)) * float64(time.Second))))
			poses[i] = slices.Clone(players[i].LocalTransforms())
		}

		out := make([]math3d.Transform, nJoints)
		for j := range nJoints {
			var px, py, pz float64
			var sx, sy, sz float64
			for i := range m {
				wi := weights[i]
				tr := poses[i][j]
				px += wi * float64(tr.Pos.X)
				py += wi * float64(tr.Pos.Y)
				pz += wi * float64(tr.Pos.Z)
				sx += wi * float64(tr.Scale.X)
				sy += wi * float64(tr.Scale.Y)
				sz += wi * float64(tr.Scale.Z)
				qBuf[i] = tr.Rot.Norm()
			}
			q := weightedAvgQuatMarkley(qBuf, weights)
			if k > 0 && c.Frames[k-1][j].Rot.Dot(q) < 0 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
			}
			out[j] = math3d.Transform{
				Pos:   math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)},
				Rot:   q,
				Scale: math3d.Vec3{X: float32(sx), Y: float32(sy), Z: float32(sz)},
			}
		}
		c.Frames[k] = out
	}

	an := rp.Animation("", c)
	blend2DMorphs(&an, doc, indices, weights, durs, c.Times, dur)
	an.Events = mergeScaledBlendEvents(clips, weights, durs, dur)

	rep.Duration = animcore.R6(dur)
	rep.Frames = len(c.Times)
	rep.Events = toGaitEvents(an.Events)
	return an, rep, nil
}

// weightedAvgQuatMarkley computes the optimal weighted average of unit quaternions using Markley's (2007)
// symmetric 4x4 outer-product eigendecomposition via deterministic Jacobi rotations.
func weightedAvgQuatMarkley(qs []math3d.Quat, weights []float64) math3d.Quat {
	// Accumulate M = sum_i w_i * q_i * q_i^T.
	var a [4][4]float64
	for i, q := range qs {
		w := weights[i]
		if w <= 0 {
			continue
		}
		v := [4]float64{float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)}
		norm := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2] + v[3]*v[3])
		if norm < 1e-12 {
			v = [4]float64{0, 0, 0, 1}
		} else {
			v[0] /= norm
			v[1] /= norm
			v[2] /= norm
			v[3] /= norm
		}
		for r := range 4 {
			for c := range 4 {
				a[r][c] += w * v[r] * v[c]
			}
		}
	}

	// Symmetric 4x4 Jacobi eigensolver: v holds eigenvectors as columns.
	var v [4][4]float64
	for i := range 4 {
		v[i][i] = 1.0
	}
	for range 32 {
		// Find largest off-diagonal element.
		p, q := 0, 1
		maxOff := math.Abs(a[0][1])
		for r := range 4 {
			for c := r + 1; c < 4; c++ {
				if val := math.Abs(a[r][c]); val > maxOff {
					maxOff = val
					p, q = r, c
				}
			}
		}
		if maxOff < 1e-12 {
			break
		}
		app, aqq, apq := a[p][p], a[q][q], a[p][q]
		tau := (aqq - app) / (2.0 * apq)
		var t float64
		if tau >= 0 {
			t = 1.0 / (tau + math.Sqrt(1.0+tau*tau))
		} else {
			t = -1.0 / (-tau + math.Sqrt(1.0+tau*tau))
		}
		c := 1.0 / math.Sqrt(1.0+t*t)
		s := t * c

		a[p][p] = app - t*apq
		a[q][q] = aqq + t*apq
		a[p][q] = 0
		a[q][p] = 0
		for r := range 4 {
			if r == p || r == q {
				continue
			}
			arp, arq := a[r][p], a[r][q]
			a[r][p] = c*arp - s*arq
			a[p][r] = a[r][p]
			a[r][q] = s*arp + c*arq
			a[q][r] = a[r][q]
		}
		for r := range 4 {
			vrp, vrq := v[r][p], v[r][q]
			v[r][p] = c*vrp - s*vrq
			v[r][q] = s*vrp + c*vrq
		}
	}

	best := 0
	for i := 1; i < 4; i++ {
		if a[i][i] > a[best][best] {
			best = i
		}
	}
	res := math3d.Quat{
		X: float32(v[0][best]),
		Y: float32(v[1][best]),
		Z: float32(v[2][best]),
		W: float32(v[3][best]),
	}.Norm()
	// Align sign with the highest-weight input quaternion for deterministic hemisphere.
	refIdx := 0
	for i := 1; i < len(weights); i++ {
		if weights[i] > weights[refIdx] {
			refIdx = i
		}
	}
	if res.Dot(qs[refIdx]) < 0 {
		res = math3d.Quat{X: -res.X, Y: -res.Y, Z: -res.Z, W: -res.W}
	}
	return res
}

func blend2DMorphs(out *scenecore4.GLBNodeAnimation, doc *gltf.Document, indices []int, weights, durs, times []float64, dur float64) {
	var nodes []int
	for _, ai := range indices {
		for _, ch := range doc.Animations[ai].Channels {
			if ch.Path == gltf.PathWeights && !slices.Contains(nodes, ch.TargetNode) {
				nodes = append(nodes, ch.TargetNode)
			}
		}
	}
	for _, node := range nodes {
		rest := gltf.ResolveWeights(doc, node)
		width := len(rest)
		if width == 0 {
			continue
		}
		ch := scenecore2.GLBNodeChannel{Node: node, Path: "weights", Values: make([]float32, 0, width*len(times))}
		acc := make([]float64, width)
		var sample []float32
		for _, t := range times {
			u := min(1.0, max(0.0, t/dur))
			clear(acc)
			for i, ai := range indices {
				wi := weights[i]
				if wi <= 0 {
					continue
				}
				var ok bool
				sample, ok = gltf.SampleMorphWeights(doc.Animations[ai], node, float32(u*durs[i]), sample)
				if !ok {
					sample = append(sample[:0], rest...)
				}
				for m := range width {
					acc[m] += wi * float64(sample[m])
				}
			}
			for m := range width {
				ch.Values = append(ch.Values, float32(acc[m]))
			}
		}
		out.Channels = append(out.Channels, ch)
	}
}

func copyClipMorphs(out *scenecore4.GLBNodeAnimation, doc *gltf.Document, ai int, times []float64, dur float64) {
	anim := &doc.Animations[ai]
	var nodes []int
	for _, ch := range anim.Channels {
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
		ch := scenecore2.GLBNodeChannel{Node: node, Path: "weights", Values: make([]float32, 0, width*len(times))}
		var sample []float32
		for _, t := range times {
			var ok bool
			sample, ok = gltf.SampleMorphWeights(*anim, node, float32(min(dur, max(0, t))), sample)
			if !ok {
				sample = append(sample[:0], rest...)
			}
			ch.Values = append(ch.Values, sample...)
		}
		out.Channels = append(out.Channels, ch)
	}
}

func mergeScaledBlendEvents(clips []*anim3d.Clip, weights, durs []float64, dur float64) []scenecore2.GLBClipEvent {
	type weightedEvent struct {
		time    float64
		weight  float64
		name    string
		payload string
		data    map[string]any
	}
	var raw []weightedEvent
	for i, cl := range clips {
		if weights[i] <= 0 || durs[i] <= 0 {
			continue
		}
		for _, ev := range cl.Events {
			u := min(1.0, max(0.0, float64(ev.Time)/durs[i]))
			raw = append(raw, weightedEvent{
				time:    u * dur,
				weight:  weights[i],
				name:    ev.Name,
				payload: ev.Payload,
				data:    ev.Data,
			})
		}
	}
	if len(raw) == 0 {
		return nil
	}
	slices.SortStableFunc(raw, func(a, b weightedEvent) int {
		if c := cmp.Compare(a.name, b.name); c != 0 {
			return c
		}
		return cmp.Compare(a.time, b.time)
	})

	// Merge same-name events that fall within 8% of blended duration (at most 0.08s) via weighted average.
	mergeWin := min(0.08, 0.08*dur)
	var out []scenecore2.GLBClipEvent
	for i := 0; i < len(raw); {
		j := i + 1
		tSum := raw[i].time * raw[i].weight
		wSum := raw[i].weight
		bestW := raw[i].weight
		payload := raw[i].payload
		data := raw[i].data
		for j < len(raw) && raw[j].name == raw[i].name && raw[j].time-raw[i].time <= mergeWin {
			tSum += raw[j].time * raw[j].weight
			wSum += raw[j].weight
			if raw[j].weight > bestW {
				bestW = raw[j].weight
				payload = raw[j].payload
				data = raw[j].data
			}
			j++
		}
		avgT := min(dur, max(0, tSum/wSum))
		out = append(out, scenecore2.GLBClipEvent{
			Time:    float32(animcore.R6(avgT)),
			Name:    raw[i].name,
			Payload: payload,
			Data:    data,
		})
		i = j
	}
	animcore.SortGLBClipEvents(out)
	return out
}

func toGaitEvents(events []scenecore2.GLBClipEvent) []animcore.GaitEvent {
	out := make([]animcore.GaitEvent, 0, len(events))
	for _, e := range events {
		out = append(out, animcore.GaitEvent{Time: animcore.R6(float64(e.Time)), Name: e.Name, Payload: e.Payload})
	}
	return out
}
