package sceneclothproxy

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ClipPoser poses a built scene at chosen times of one embedded glTF clip, the way BakeVAT samples it, for bakes that read posed vertices through Drawable.PosedMesh.
type ClipPoser struct {
	// Name is the clip's name, or animation<N> for an unnamed clip.
	Name string
	// Duration is the clip's length in seconds.
	Duration float64

	model           *scenemodel.Model
	anim            *gltf.Animation
	drawablesByNode map[*scene3d.Node][]*scenemodel.Drawable
	nodeRests       []vatNodeRest
	morphRests      []vatMorphRest
}

// NewClipPoser finds the named embedded clip, or the only one when clip is empty (failing when there are several), and snapshots the rest pose. With an empty clip and a scene without clips it returns nil and no error, so callers can treat the input as static.
func NewClipPoser(b *scenemodel.Built, clip string) (*ClipPoser, error) {
	if clip == "" && !builtHasClips(b) {
		return nil, nil
	}
	model, anim, name, err := findVATClip(b, clip)
	if err != nil {
		return nil, err
	}
	p := &ClipPoser{
		Name:            name,
		Duration:        vatClipDuration(anim),
		model:           model,
		anim:            anim,
		drawablesByNode: make(map[*scene3d.Node][]*scenemodel.Drawable, len(b.Drawables)),
	}
	for _, n := range model.Nodes {
		if n != nil {
			p.nodeRests = append(p.nodeRests, vatNodeRest{node: n, local: n.Local})
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil {
			p.drawablesByNode[d.Node] = append(p.drawablesByNode[d.Node], d)
		}
		if w := d.MorphWeights(); len(w) > 0 {
			p.morphRests = append(p.morphRests, vatMorphRest{drawable: d, weights: slices.Clone(w)})
		}
	}
	return p, nil
}

// Pose resets the rest pose and applies the clip at t seconds, clamped to the clip.
func (p *ClipPoser) Pose(t float64) {
	p.Restore()
	t = min(max(t, 0), p.Duration)
	applyVATClipAt(p.model, p.anim, p.drawablesByNode, float32(t))
}

// Model returns the model whose embedded clip the poser plays.
func (p *ClipPoser) Model() *scenemodel.Model { return p.model }

// Animation returns the embedded glTF clip the poser plays.
func (p *ClipPoser) Animation() *gltf.Animation { return p.anim }

// Restore puts back the node transforms and morph weights captured by NewClipPoser.
func (p *ClipPoser) Restore() {
	for _, nr := range p.nodeRests {
		nr.node.SetLocal(nr.local)
	}
	for _, mr := range p.morphRests {
		_ = mr.drawable.SetMorphWeights(mr.weights)
	}
}

func builtHasClips(b *scenemodel.Built) bool {
	for _, m := range b.Models {
		if m != nil && m.Doc != nil && len(m.Doc.Animations) > 0 {
			return true
		}
	}
	return false
}

// KeyTimes returns the clip's distinct finite key times within [0, Duration], ascending, so samplers can land on the poses the clip actually keys.
func (p *ClipPoser) KeyTimes() []float64 {
	var out []float64
	for ci := range p.anim.Channels {
		for _, t := range p.anim.Channels[ci].Times {
			v := float64(t)
			if !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= p.Duration {
				out = append(out, v)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ClipNames returns the names NewClipPoser accepts, each once, in the order it searches them: models by object ID, then file order, an unnamed clip as animation<N>.
func ClipNames(b *scenemodel.Built) []string {
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var out []string
	for _, id := range ids {
		m := b.Models[id]
		if m == nil || m.Doc == nil {
			continue
		}
		for ai := range m.Doc.Animations {
			name := m.Doc.Animations[ai].Name
			if name == "" {
				name = fmt.Sprintf("animation%d", ai)
			}
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}
