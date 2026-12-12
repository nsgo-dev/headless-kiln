package anim

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TimelinePlayer applies glTF node transforms but omits weights (https://github.com/nsgo-dev/nsgo-game/issues/3943). Bind only embedded channels whose drawable exists in the selected scene.
type morphBinding struct {
	drawable *scenemodel.Drawable
	rest     []float32
	samples  []morphSample
}

type morphSample struct {
	clip     *cutscene.Clip
	channel  *gltf.AnimationChannel
	duration float32
	next     time.Duration
}

func (c *Clip) bindMorphs() {
	if c.sc == nil || c.sc.Built == nil {
		return
	}
	built := c.sc.Built
	byDrawable := map[*scenemodel.Drawable]*morphBinding{}
	for _, tr := range c.Cutscene.Tracks {
		model := built.Models[tr.Target]
		if model == nil {
			continue
		}
		var clips []*cutscene.Clip
		for i := range tr.Clips {
			if tr.Clips[i].GLTFClip != "" {
				clips = append(clips, &tr.Clips[i])
			}
		}
		slices.SortStableFunc(clips, func(a, b *cutscene.Clip) int { return cmp.Compare(a.Start, b.Start) })
		for i, cl := range clips {
			if cl.GLTFSource != "" {
				continue
			}
			next := time.Duration(math.MaxInt64)
			if i+1 < len(clips) {
				next = time.Duration(clips[i+1].Start)
			}
			for _, a := range model.Doc.Animations {
				if a.Name != cl.GLTFClip {
					continue
				}
				for j := range a.Channels {
					ch := &a.Channels[j]
					if ch.Path != gltf.PathWeights {
						continue
					}
					for _, d := range built.Drawables {
						if d.Object != tr.Target || d.Node != model.Nodes[ch.TargetNode] {
							continue
						}
						m := byDrawable[d]
						if m == nil {
							m = &morphBinding{drawable: d, rest: d.MorphWeights()}
							byDrawable[d] = m
							c.morphs = append(c.morphs, m)
						}
						m.samples = append(m.samples, morphSample{cl, ch, a.Duration, next})
					}
				}
				break
			}
		}
	}
}

func (c *Clip) resetMorphs() {
	for _, m := range c.morphs {
		_ = m.drawable.SetMorphWeights(m.rest)
	}
}

// Blend against the current resource pose, so unoccupied time still plays authored morph tracks.
func (m *morphBinding) pose(at, length time.Duration) {
	var sum []float32
	var total float32
	for _, s := range m.samples {
		cl := s.clip
		local := at - time.Duration(cl.Start)
		dur := time.Duration(cl.Duration)
		if !covers(*cl, at, length) {
			if local < dur || at >= s.next || cl.Hold == nil || !*cl.Hold || cl.EaseOut != 0 {
				continue
			}
			local = dur
		}
		weight := 1.0
		if fade := time.Duration(cl.EaseIn); local < fade {
			weight = min(weight, cl.Easing.At(float64(local)/float64(fade)))
		}
		if fade := time.Duration(cl.EaseOut); dur-local < fade {
			weight = min(weight, cl.Easing.At(float64(dur-local)/float64(fade)))
		}
		if weight <= 0 {
			continue
		}
		t := local.Seconds()
		if cl.Speed != nil {
			t *= float64(*cl.Speed)
		}
		t += time.Duration(cl.ClipOffset).Seconds()
		if cl.Loop && s.duration > 0 {
			t = math.Mod(t, float64(s.duration))
			if t < 0 {
				t += float64(s.duration)
			}
		}
		values := s.channel.Sample(float32(t)).Weights
		if len(values) != len(m.rest) {
			continue
		}
		if sum == nil {
			sum = make([]float32, len(values))
		}
		for i, v := range values {
			sum[i] += v * float32(weight)
		}
		total += float32(weight)
	}
	if total == 0 {
		return
	}
	for i, v := range m.drawable.MorphWeights() {
		sum[i] = (sum[i] + max(0, 1-total)*v) / max(1, total)
	}
	_ = m.drawable.SetMorphWeights(sum)
}
