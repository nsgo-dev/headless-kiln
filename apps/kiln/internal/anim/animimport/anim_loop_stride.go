package animimport

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// aloopModeStride closes the whole skeleton's seam at once, sampled at a frame rate, so a rig's feet and speed carry on through it.
const aloopModeStride = "stride"

// aloopStrideFPS is the rate stride samples at when AnimLoopOptions.FPS is 0.
const aloopStrideFPS = 30

// aloopTravelTol is how far in metres a translation channel must end from its start to be the one that carries a travelling clip.
const aloopTravelTol = 1e-4

// aloopStrideEntry closes clip ai of doc with animclipedit.EditClip and repeats it cycles times, a travelling clip going on from where each cycle ends, and fills in r. The channels are those of the whole sampled pose, in place of the clip's own.
func aloopStrideEntry(doc *gltf.Document, ai int, duration float64, cycles int, opts AnimLoopOptions, r *AnimLoopReport) (animcore.AsliceAnimEntry, error) {
	none := animcore.AsliceAnimEntry{}
	fps := opts.FPS
	if fps == 0 {
		fps = aloopStrideFPS
	}
	if fps < 1 || fps > 240 || fps != math.Trunc(fps) {
		return none, diag.Usagef("animloop: -mode stride takes 1 to 240 whole frames per second, got %g", fps)
	}
	blend := opts.BlendSec
	if blend == 0 {
		blend = opts.BlendPct * duration
	}
	an, er, err := animclipedit.EditClip(doc, animclipedit.EditOptions{Op: animclipedit.EditLoop, Clip: animcore.ClipSelectorName(doc, strconv.Itoa(ai)), Anchor: opts.Anchor, Map: opts.Map, FPS: int(fps), Blend: blend})
	if err != nil {
		return none, err
	}
	closed := animcore.AsliceClip{Name: doc.Animations[ai].Name}
	still := animcore.AsliceClip{}
	for _, ch := range an.Channels {
		times := an.Times
		if ch.Times != nil {
			times = ch.Times
		}
		if len(times) == 0 {
			continue
		}
		interp := ch.Interpolation
		if interp == "" {
			interp = "LINEAR"
		}
		c := animcore.AsliceChannel{Node: ch.Node, Path: ch.Path, Interpolation: interp, Times: times, Values: ch.Values, Stride: len(ch.Values) / len(times)}
		travels := er.Travel > 0 && aloopTravels(c)
		if !travels {
			still.Channels = append(still.Channels, c)
		}
		if cycles > 1 {
			c.Times, c.Values = aloopRepeatChannel(c.Path, c.Stride, c.Times, c.Values, duration, cycles, travels)
		}
		closed.Channels = append(closed.Channels, c)
	}
	pos, rot := aloopMeasureSeam(&still, duration)
	r.DurationAfter = animcore.R6(animslice.AsliceClipDuration(&closed))
	r.ChannelsProcessed = len(closed.Channels)
	r.BlendPct = animcore.R6(blend / duration)
	if blend == 0 {
		r.BlendPct = 0.25
	}
	r.MaxPosSeamErrAfter, r.MaxRotSeamDegAfter, r.IsSeamlessAfter = animcore.R6(pos), animcore.R6(rot), aloopIsSeamless(pos, rot)
	r.Travel, r.Anchor = er.Travel, er.Anchor
	return animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &closed, Events: aloopCycleEvents(ai, duration, cycles)}, nil
}

// aloopTravels reports whether a translation channel ends away from where it starts.
func aloopTravels(ch animcore.AsliceChannel) bool {
	if ch.Path != string(gltf.PathTranslation) || ch.Stride != 3 || len(ch.Values) < 6 {
		return false
	}
	last := len(ch.Values) - 3
	var sq float64
	for i := range 3 {
		d := float64(ch.Values[last+i] - ch.Values[i])
		sq += d * d
	}
	return math.Sqrt(sq) > aloopTravelTol
}
