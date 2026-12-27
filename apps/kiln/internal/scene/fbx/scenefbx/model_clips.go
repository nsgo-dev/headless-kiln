package scenefbx

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ModelClip is one glTF animation a scene's model carries, resampled for scenemodel.ExportGLB, with the clip events its extras carry in Animation.Events so every command that writes the clip back keeps them.
type ModelClip struct {
	Object    string // the model object's ID
	Animation scenemodel.GLBAnimation
}

// ClipDrop is one part of an animation a glTF export cannot carry.
type ClipDrop struct {
	Object string // the object it animates, empty for the whole clip
	Clip   string // the clip's name
	What   string // what is left out
}

// stepLead is how long before a STEP key the resampled clip still holds the previous value, in seconds.
const StepLead = 1e-4

// ModelClips resamples the glTF animations of every visible model object in b into clips scenemodel.ExportGLB writes on the scene's nodes, in object ID order. LINEAR translation, rotation and scale channels keep their keys exactly; a clip with STEP or CUBICSPLINE channels is also sampled every 1/fps seconds, and STEP keys gain a sample just before them, since the export writes LINEAR channels only. Morph target weights become weights channels, which ExportGLB writes on the node carrying the morphed mesh. Channels on glTF nodes the scene did not build are returned as drops.
func ModelClips(b *scenemodel.Built, fps int) ([]ModelClip, []ClipDrop) {
	if b == nil || fps <= 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(b.Models))
	for id, m := range b.Models {
		if m != nil && m.Doc != nil && len(m.Doc.Animations) > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	var clips []ModelClip
	var drops []ClipDrop
	for _, id := range ids {
		if n := b.Objects[id]; n != nil && !scenecore4.NodeChainVisible(n) {
			continue
		}
		m := b.Models[id]
		for ai := range m.Doc.Animations {
			a := &m.Doc.Animations[ai]
			name := a.Name
			if name == "" {
				name = fmt.Sprintf("animation%d", ai)
			}
			anim, ds := sampleModelClip(m, a, name, id, fps)
			drops = append(drops, ds...)
			if len(anim.Channels) > 0 {
				anim.Events = ModelClipEvents(a.Extras)
				clips = append(clips, ModelClip{Object: id, Animation: anim})
			}
		}
	}
	return clips, drops
}

// ModelAnimations is the clips of b's models, as ModelClips samples them, for a command that edits a model and writes it back with its nodes and skins. A command whose edit leaves nothing for the clips to move reports ModelRig(b).Dropped instead.
func ModelAnimations(b *scenemodel.Built) []scenemodel.GLBAnimation {
	clips, _ := ModelClips(b, 30)
	var anims []scenemodel.GLBAnimation
	for _, c := range clips {
		anims = append(anims, c.Animation)
	}
	return anims
}

// sampleModelClip samples the translation, rotation, scale and morph weights channels of a on the scene nodes of model m at one shared time base.
func sampleModelClip(m *scenemodel.Model, a *gltf.Animation, name, object string, fps int) (scenemodel.GLBAnimation, []ClipDrop) {
	type key struct {
		node int
		path gltf.TargetPath
	}
	var drops []ClipDrop
	var chans []*gltf.AnimationChannel
	seen := map[key]bool{}
	missing := false
	for ci := range a.Channels {
		ch := &a.Channels[ci]
		switch ch.Path {
		case gltf.PathTranslation, gltf.PathRotation, gltf.PathScale, gltf.PathWeights:
		default:
			continue
		}
		if ch.TargetNode < 0 || ch.TargetNode >= len(m.Nodes) || m.Nodes[ch.TargetNode] == nil {
			missing = true
			continue
		}
		k := key{ch.TargetNode, ch.Path}
		if seen[k] || len(ch.Times) == 0 {
			continue
		}
		seen[k] = true
		chans = append(chans, ch)
	}
	if missing {
		drops = append(drops, ClipDrop{Object: object, Clip: name, What: "channels on glTF nodes the scene does not build"})
	}
	if len(chans) == 0 {
		return scenemodel.GLBAnimation{Name: name}, drops
	}

	set := map[float32]bool{}
	var end float32
	resample := false
	for _, ch := range chans {
		for i, t := range ch.Times {
			if math.IsNaN(float64(t)) || math.IsInf(float64(t), 0) || t < 0 {
				continue
			}
			set[t] = true
			end = max(end, t)
			if ch.Interpolation == gltf.InterpolationStep && i > 0 && t-StepLead > ch.Times[i-1] {
				set[t-StepLead] = true
			}
		}
		if ch.Interpolation != gltf.InterpolationLinear && ch.Interpolation != "" {
			resample = true
		}
	}
	if resample {
		for k := 0; float32(k)/float32(fps) < end; k++ {
			set[float32(k)/float32(fps)] = true
		}
	}
	times := make([]float32, 0, len(set))
	for t := range set {
		times = append(times, t)
	}
	slices.Sort(times)

	anim := scenemodel.GLBAnimation{Name: name, Times: times}
	for _, ch := range chans {
		gc := scenemodel.GLBChannel{Node: m.Nodes[ch.TargetNode]}
		switch ch.Path {
		case gltf.PathTranslation:
			gc.Path = scenemodel.GLBPathTranslation
			gc.Translations = make([]math3d.Vec3, len(times))
		case gltf.PathRotation:
			gc.Path = scenemodel.GLBPathRotation
			gc.Rotations = make([]math3d.Quat, len(times))
		case gltf.PathScale:
			gc.Path = scenemodel.GLBPathScale
			gc.Scales = make([]math3d.Vec3, len(times))
		case gltf.PathWeights:
			gc.Path = scenemodel.GLBPathWeights
			gc.Weights = make([][]float32, len(times))
		}
		for i, t := range times {
			s := ch.Sample(t)
			switch ch.Path {
			case gltf.PathTranslation:
				gc.Translations[i] = s.Translation
			case gltf.PathRotation:
				q := s.Rotation.Norm()
				// Keep consecutive keys in one hemisphere so LINEAR interpolation takes the short way.
				if i > 0 && gc.Rotations[i-1].Dot(q) < 0 {
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				}
				gc.Rotations[i] = q
			case gltf.PathScale:
				gc.Scales[i] = s.Scale
			case gltf.PathWeights:
				gc.Weights[i] = slices.Clone(s.Weights)
			}
		}
		anim.Channels = append(anim.Channels, gc)
	}
	return anim, drops
}

// modelClipEvents reads the clip events NSGo Game keeps in an animation's extras, under "events" or "nsgo_events", so an export can carry them on; extras it cannot read, and events without a name or a finite, non-negative time, are left out.
func ModelClipEvents(extras json.RawMessage) []anim3d.ClipEvent {
	var x struct {
		Events     []anim3d.ClipEvent `json:"events"`
		NSGoEvents []anim3d.ClipEvent `json:"nsgo_events"`
	}
	if json.Unmarshal(extras, &x) != nil {
		return nil
	}
	events := slices.DeleteFunc(append(x.Events, x.NSGoEvents...), func(e anim3d.ClipEvent) bool {
		t := float64(e.Time)
		return e.Name == "" || t < 0 || math.IsNaN(t) || math.IsInf(t, 0)
	})
	slices.SortStableFunc(events, func(a, b anim3d.ClipEvent) int { return cmp.Compare(a.Time, b.Time) })
	if len(events) == 0 {
		return nil
	}
	return events
}
