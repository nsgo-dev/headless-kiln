package animimport

import (
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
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
		cl, local, w := animcore.SelectGLTFClip(tr.clips, at, length)
		if cl == nil || w <= 0 || cl.GLTFSource != "" {
			continue
		}
		st := animcore.GltfSampleTime(*cl, local)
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
