package loader

import (
	"fmt"
	"sort"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

// Animation wraps either a loaded Kiln cutscene (-anim) or an embedded glTF
// animation clip for deterministic seeking in the preview viewport.
type Animation struct {
	name     string
	duration time.Duration

	cutscene *kiln.Cutscene

	scene    *kiln.Scene
	model    *scenemodel.Model
	gltfAnim gltf.Animation
	restPose []restNodeTRS
	morphs   map[int][]restMorph
}

type restMorph struct {
	drawable *scenemodel.Drawable
	weights  []float32
}

type restNodeTRS struct {
	node  *scene3d.Node
	local math3d.Transform
}

func newCutsceneAnimation(name string, cs *kiln.Cutscene) *Animation {
	if cs == nil {
		return nil
	}
	return &Animation{
		name:     name,
		duration: cs.Length(),
		cutscene: cs,
	}
}

// findEmbeddedGLTFAnimations inspects sc.Built().Models in deterministic object
// ID order and returns all embedded glTF animations with at least one channel.
func findEmbeddedGLTFAnimations(sc *kiln.Scene) []*Animation {
	if sc == nil || sc.Built() == nil || len(sc.Built().Models) == 0 {
		return nil
	}
	b := sc.Built()
	ids := make([]string, 0, len(b.Models))
	for id := range b.Models {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var clips []*Animation
	for _, id := range ids {
		m := b.Models[id]
		if m == nil || m.Doc == nil || len(m.Doc.Animations) == 0 {
			continue
		}
		for idx, anim := range m.Doc.Animations {
			if len(anim.Channels) == 0 {
				continue
			}
			dur := time.Duration(float64(anim.Duration) * float64(time.Second))
			if dur < 0 {
				dur = 0
			}
			rest := captureRestPose(m, anim)
			name := anim.Name
			if name == "" {
				if len(m.Doc.Animations) == 1 {
					name = id
				} else {
					name = fmt.Sprintf("%s#%d", id, idx)
				}
			}
			clips = append(clips, &Animation{
				name:     name,
				duration: dur,
				scene:    sc,
				model:    m,
				gltfAnim: anim,
				restPose: rest,
				morphs:   captureMorphs(b, m, anim),
			})
		}
	}
	return clips
}

// findEmbeddedGLTFAnimation returns the first embedded glTF animation, or nil if none exist.
func findEmbeddedGLTFAnimation(sc *kiln.Scene) *Animation {
	clips := findEmbeddedGLTFAnimations(sc)
	if len(clips) == 0 {
		return nil
	}
	return clips[0]
}

func captureMorphs(b *scenemodel.Built, m *scenemodel.Model, anim gltf.Animation) map[int][]restMorph {
	var bindings map[int][]restMorph
	for _, ch := range anim.Channels {
		i := ch.TargetNode
		if ch.Path != gltf.PathWeights || i < 0 || i >= len(m.Nodes) || m.Nodes[i] == nil || len(bindings[i]) > 0 {
			continue
		}
		for _, d := range b.Drawables {
			if d.Node != m.Nodes[i] {
				continue
			}
			if bindings == nil {
				bindings = make(map[int][]restMorph)
			}
			bindings[i] = append(bindings[i], restMorph{d, d.MorphWeights()})
		}
	}
	return bindings
}

func captureRestPose(m *scenemodel.Model, anim gltf.Animation) []restNodeTRS {
	seen := make(map[int]struct{}, len(anim.Channels))
	var rest []restNodeTRS
	for _, ch := range anim.Channels {
		if ch.TargetNode < 0 || ch.TargetNode >= len(m.Nodes) {
			continue
		}
		if _, ok := seen[ch.TargetNode]; ok {
			continue
		}
		n := m.Nodes[ch.TargetNode]
		if n == nil {
			continue
		}
		seen[ch.TargetNode] = struct{}{}
		rest = append(rest, restNodeTRS{
			node:  n,
			local: n.Local,
		})
	}
	return rest
}

// Name returns the animation clip or cutscene name.
func (a *Animation) Name() string {
	if a == nil {
		return ""
	}
	return a.name
}

// Duration returns the total playback duration of the animation.
func (a *Animation) Duration() time.Duration {
	if a == nil {
		return 0
	}
	return a.duration
}

// Seek deterministically poses the bound scene at time t (clamped to [0, Duration()]).
func (a *Animation) Seek(t time.Duration) {
	if a == nil {
		return
	}
	if t < 0 {
		t = 0
	}
	if a.duration > 0 && t > a.duration {
		t = a.duration
	}
	if a.cutscene != nil {
		a.cutscene.Seek(t)
		return
	}
	if a.model == nil {
		return
	}
	a.applyRestPose()
	samples := a.gltfAnim.Sample(float32(t.Seconds()))
	for _, s := range samples {
		if s.Node < 0 || s.Node >= len(a.model.Nodes) {
			continue
		}
		n := a.model.Nodes[s.Node]
		if n == nil {
			continue
		}
		switch s.Path {
		case gltf.PathTranslation:
			n.SetPosition(s.Translation)
		case gltf.PathRotation:
			n.SetRotation(s.Rotation)
		case gltf.PathScale:
			n.SetScale(s.Scale)
		case gltf.PathWeights:
			for _, binding := range a.morphs[s.Node] {
				_ = binding.drawable.SetMorphWeights(s.Weights)
			}
		}
	}
	a.syncScene()
}

// Reset restores the bound scene to its initial rest pose.
func (a *Animation) Reset() {
	if a == nil {
		return
	}
	if a.cutscene != nil {
		a.cutscene.Reset()
		return
	}
	a.applyRestPose()
	for _, group := range a.morphs {
		for _, binding := range group {
			_ = binding.drawable.SetMorphWeights(binding.weights)
		}
	}
	a.syncScene()
}

func (a *Animation) applyRestPose() {
	for _, r := range a.restPose {
		r.node.SetLocal(r.local)
	}
}

func (a *Animation) syncScene() {
	if a.scene == nil {
		return
	}
	if w := a.scene.World(); w != nil {
		w.UpdateTransforms()
	}
	if b := a.scene.Built(); b != nil {
		b.UpdateSkinBounds()
	}
}
