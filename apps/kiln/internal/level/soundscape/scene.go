package soundscape

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

const (
	// Group tags the object holding the emitters, and each emitter, so a later run replaces them.
	Group = "kiln-soundscape"
	// HolderID is the id of the object holding the emitters.
	HolderID = "soundscape"
	// CategoryGroupPrefix starts the group each emitter carries for its category, such as soundscape-water, so a game can find a category's emitters.
	CategoryGroupPrefix = "soundscape-"
)

// ApplyScene puts emitters into doc as the children of one object tagged Group, each an autoplaying, looping NSGo Game sound emitter whose properties carry its kind, category, rule and room, replacing every object an earlier run tagged. It returns the holding object's id, empty when there are no emitters.
func ApplyScene(doc *sceneformat.SceneDoc, emitters []Emitter) (string, error) {
	if doc == nil {
		return "", errors.New("soundscape: nil scene document")
	}
	var prune func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc
	prune = func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc {
		out := objs[:0]
		for _, o := range objs {
			if slices.Contains(o.Groups, Group) {
				continue
			}
			o.Children = prune(o.Children)
			out = append(out, o)
		}
		return out
	}
	for li := range doc.Layers {
		doc.Layers[li].Objects = prune(doc.Layers[li].Objects)
	}
	if len(emitters) == 0 {
		return "", nil
	}

	ids := map[string]bool{HolderID: true}
	for _, e := range emitters {
		ids[e.ID] = true
	}
	var taken string
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if ids[o.ID] {
				taken = o.ID
				return false
			}
			return true
		})
		if taken != "" {
			return "", fmt.Errorf("soundscape: the scene already has an object %q that is not tagged %s", taken, Group)
		}
	}

	holder := sceneformat.ObjectDoc{ID: HolderID, Groups: []string{Group}}
	for _, e := range emitters {
		props := map[string]any{"kind": e.Kind, "category": e.Category}
		if e.Rule != "" {
			props["rule"] = e.Rule
		}
		if e.Room != nil {
			props["room"] = *e.Room
			props["size"] = e.Size
		}
		holder.Children = append(holder.Children, sceneformat.ObjectDoc{
			ID:     e.ID,
			Groups: []string{Group, CategoryGroupPrefix + e.Category},
			X:      float32(e.Position[0]), Y: float32(e.Position[1]), PosZ: float32(e.Position[2]),
			Sound: &sceneformat.SoundEmitterDoc{
				Sound: e.Sound, Autoplay: true, Loop: true,
				Near: float32(e.Near), Far: float32(e.Far), Volume: float32(e.Volume), Bus: e.Bus,
			},
			Properties: props,
		})
	}
	for li := range doc.Layers {
		l := &doc.Layers[li]
		if l.EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		l.Objects = append(l.Objects, holder)
		return HolderID, nil
	}
	return "", errors.New("soundscape: the scene has no world-space layer")
}
