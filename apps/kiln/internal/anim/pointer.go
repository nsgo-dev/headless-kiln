package anim

import (
	"math"
	"time"

	"github.com/nsgo-dev/game/pkg/cutscene"
)

// bindPointers keeps the animation tracks, as the timeline player plays them, whose glTF clips have KHR_animation_pointer channels the scene plays.
func (c *Clip) bindPointers(tracks []cutscene.Track) {
	pp := c.sc.PointerPlayer()
	if pp == nil {
		return
	}
	for _, tr := range tracks {
		if tr.Kind != cutscene.TrackAnimation {
			continue
		}
		pt := pointerTrack{target: tr.Target}
		has := false
		for _, cl := range tr.Clips {
			if cl.GLTFClip == "" {
				continue
			}
			pt.clips = append(pt.clips, cl)
			has = has || (cl.GLTFSource == "" && pp.Has(tr.Target, cl.GLTFClip))
		}
		if has {
			c.pointerTracks = append(c.pointerTracks, pt)
		}
	}
	if len(c.pointerTracks) > 0 {
		c.pointer = pp
	}
}

// posePointers poses the pointer channels at t, choosing each track's clip, its local time and its weight as NSGo Game's timeline player does for the node channels of a glTF clip (cutscene timeline_gltf.go), except that a looping clip repeats over its full glTF length, pointer channels included.
func (c *Clip) posePointers(t time.Duration) {
	if c.pointer == nil {
		return
	}
	length := c.Length()
	at := min(max(t, 0), length)
	c.pointer.Begin()
	for _, tr := range c.pointerTracks {
		cl, local, w := selectGLTFClip(tr.clips, at, length)
		if cl == nil || w <= 0 || cl.GLTFSource != "" {
			continue
		}
		st := gltfSampleTime(*cl, local)
		if d := c.pointer.Length(tr.target, cl.GLTFClip); cl.Loop && d > 0 {
			st %= d
			if st < 0 {
				st += d
			}
		}
		c.pointer.Add(tr.target, cl.GLTFClip, st, w)
	}
	c.pointer.Flush()
}

// selectGLTFClip is the clip of a glTF animation track active at at, its local time and its blend weight: the clip covering at, else the last one to end when it holds with no ease-out.
func selectGLTFClip(clips []cutscene.Clip, at, length time.Duration) (*cutscene.Clip, time.Duration, float64) {
	var lastEnded *cutscene.Clip
	for i := range clips {
		cl := &clips[i]
		start, dur := time.Duration(cl.Start), time.Duration(cl.Duration)
		end := start + dur
		if at < start {
			break
		}
		if at < end || (at == length && end == length) {
			local := at - start
			return cl, local, clipWeight(local, dur, time.Duration(cl.EaseIn), time.Duration(cl.EaseOut), cl.Easing)
		}
		lastEnded = cl
	}
	if lastEnded != nil && lastEnded.Hold != nil && *lastEnded.Hold && lastEnded.EaseOut == 0 {
		return lastEnded, time.Duration(lastEnded.Duration), 1
	}
	return nil, 0, 0
}

func clipWeight(local, dur, easeIn, easeOut time.Duration, easing cutscene.Easing) float64 {
	if dur <= 0 {
		return 1
	}
	w := 1.0
	if easeIn > 0 && local < easeIn {
		w = min(w, easing.At(float64(local)/float64(easeIn)))
	}
	if easeOut > 0 && dur-local < easeOut {
		w = min(w, easing.At(float64(dur-local)/float64(easeOut)))
	}
	return min(max(w, 0), 1)
}

// gltfSampleTime is the clip's time at local: its offset plus local scaled by its speed.
func gltfSampleTime(cl cutscene.Clip, local time.Duration) time.Duration {
	delta := local
	if cl.Speed != nil && *cl.Speed != 1 {
		scaled := float64(local) * float64(*cl.Speed)
		delta = time.Duration(math.Round(min(max(scaled, math.MinInt64), math.MaxInt64)))
	}
	return time.Duration(cl.ClipOffset) + delta
}
