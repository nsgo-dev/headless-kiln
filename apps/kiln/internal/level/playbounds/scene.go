package playbounds

import (
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Group tags the scene object ApplyScene writes, and Object is its id when it adds one.
const (
	Group  = "kiln-playbounds"
	Object = "playbounds"
)

// ApplyScene declares vols in doc as one invisible object with a static body3d and a collider3d compound of boxes, tagged Group, as kiln navcollide declares its collision mesh. An object a previous run tagged is replaced where it stands, keeping its id, and others it tagged are dropped; otherwise the object joins the first world-space layer as Object. With no volumes, the tagged objects are only removed. It returns the object's id, empty when there is none.
func ApplyScene(doc *sceneformat.SceneDoc, vols []Volume) (string, error) {
	if doc == nil {
		return "", errors.New("playbounds: nil scene document")
	}
	shapes := make([]any, len(vols))
	for i, v := range vols {
		shapes[i] = map[string]any{
			"shape": "box", "width": v.Size[0], "height": v.Size[1], "depth": v.Size[2],
			"offsetX": v.Center[0], "offsetY": v.Center[1], "offsetZ": v.Center[2], "rotY": v.Yaw,
		}
	}
	hidden := false
	obj := sceneformat.ObjectDoc{
		Groups:     []string{Group},
		Visible:    &hidden,
		CastShadow: sceneformat.CastShadowOff,
		Components: map[string]any{
			sceneformat.Body3DComponentName:     map[string]any{"kind": "static"},
			sceneformat.Collider3DComponentName: map[string]any{"shapes": shapes},
		},
	}
	tagged := func(o *sceneformat.ObjectDoc) bool { return slices.Contains(o.Groups, Group) }
	placed := ""
	var prune func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc
	prune = func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc {
		out := objs[:0]
		for _, o := range objs {
			if tagged(&o) {
				if placed != "" || len(vols) == 0 {
					continue
				}
				placed = o.ID
				obj.ID = o.ID
				o = obj
			} else {
				o.Children = prune(o.Children)
			}
			out = append(out, o)
		}
		return out
	}
	for li := range doc.Layers {
		doc.Layers[li].Objects = prune(doc.Layers[li].Objects)
	}
	if placed != "" || len(vols) == 0 {
		return placed, nil
	}
	var taken func(objs []sceneformat.ObjectDoc) bool
	taken = func(objs []sceneformat.ObjectDoc) bool {
		for i := range objs {
			if objs[i].ID == Object || taken(objs[i].Children) {
				return true
			}
		}
		return false
	}
	for li := range doc.Layers {
		if taken(doc.Layers[li].Objects) {
			return "", fmt.Errorf("playbounds: the scene already has an object %q that is not tagged %s", Object, Group)
		}
	}
	for li := range doc.Layers {
		l := &doc.Layers[li]
		if l.EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		obj.ID = Object
		l.Objects = append(l.Objects, obj)
		return Object, nil
	}
	return "", errors.New("playbounds: the scene has no world-space layer")
}
