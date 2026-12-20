package spawns

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// NSGoGroup tags every object ApplyNSGo writes, so a rerun replaces them.
const NSGoGroup = "kiln_spawns"

// The trigger3d volumes of pickups and objectives, upright cylinders standing on the marker's floor point, in metres.
const (
	PickupTriggerRadius    = 0.75
	PickupTriggerHeight    = 1.5
	ObjectiveTriggerRadius = 2.0
	ObjectiveTriggerHeight = 3.0
)

// NSGoNotes say how each marker kind maps to NSGo Game, for the kinds without a dedicated counterpart.
var NSGoNotes = []string{
	"spawn and respawn: NSGo Game v0.7.0 has no spawn point component (pkg/spawn places enemy waves at 2D points, which kiln spawnwaves writes), so they are empty objects facing along rotY, found by group",
	"pickup kind: NSGo Game has no pickup or item component, so the kind is only the pickup_<kind> group; the game gives the item on the trigger3d enter event",
	"objective: NSGo Game has no capture or objective component, so it is a trigger3d zone the game scores on enter and stay",
}

// NSGoRegistry is a component registry with NSGo Game's physics components, the ones ApplyNSGo writes.
func NSGoRegistry() *sceneformat.ComponentRegistry {
	reg := sceneformat.NewComponentRegistry()
	if err := sceneformat.RegisterPhysicsComponents(reg); err != nil {
		panic(err)
	}
	return reg
}

// NSGoID is the scene object ID of m: its socket name without the socket_ prefix.
func NSGoID(m Marker) string { return strings.TrimPrefix(m.Name, "socket_") }

// NSGoGroups are the groups of m's object, sorted as NSGo Game encodes them: NSGoGroup, its kind, for team markers team_<n> and <kind>_team_<n>, and for pickups pickup_<kind>.
func NSGoGroups(m Marker) []string {
	g := []string{NSGoGroup, string(m.Kind)}
	if m.Team >= 0 {
		g = append(g, fmt.Sprintf("team_%d", m.Team), fmt.Sprintf("%s_team_%d", m.Kind, m.Team))
	}
	if m.PickupKind != "" {
		g = append(g, "pickup_"+safeName(m.PickupKind))
	}
	slices.Sort(g)
	return g
}

// NSGoObjects are the scene objects of res's markers in a Y-up 3D scene, in marker order: each at its floor point with its yaw as rotY, and pickups and objectives carrying an upright trigger3d cylinder.
func NSGoObjects(res *Result) []sceneformat.ObjectDoc {
	out := make([]sceneformat.ObjectDoc, 0, len(res.Markers))
	for _, m := range res.Markers {
		o := sceneformat.ObjectDoc{ID: NSGoID(m), Name: m.Name, Groups: NSGoGroups(m), X: float32(m.Position[0]), Y: float32(m.Position[1]), PosZ: float32(m.Position[2]), RotY: float32(m.Yaw)}
		r, h := 0.0, 0.0
		switch m.Kind {
		case KindPickup:
			r, h = PickupTriggerRadius, PickupTriggerHeight
		case KindObjective:
			r, h = ObjectiveTriggerRadius, ObjectiveTriggerHeight
		}
		if r > 0 {
			o.Components = map[string]any{sceneformat.Trigger3DComponentName: map[string]any{
				"version": sceneformat.PhysicsComponentVersion, "shape": "cylinder", "radius": r, "height": h, "offsetY": h / 2,
			}}
		}
		out = append(out, o)
	}
	return out
}

// PruneNSGo removes the objects an earlier ApplyNSGo wrote, wherever they stand, and reports how many it removed.
func PruneNSGo(doc *sceneformat.SceneDoc) int {
	n := 0
	var prune func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc
	prune = func(objs []sceneformat.ObjectDoc) []sceneformat.ObjectDoc {
		out := objs[:0]
		for _, o := range objs {
			if slices.Contains(o.Groups, NSGoGroup) {
				n++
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
	return n
}

// ApplyNSGo removes an earlier run's objects from doc and appends res's at the top of its first world-space layer, where the level's world coordinates the markers are in hold; it reports how many objects it replaced. Every written component is checked against NSGo Game's schema.
func ApplyNSGo(doc *sceneformat.SceneDoc, res *Result) (int, error) {
	if doc == nil || res == nil {
		return 0, errors.New("spawns: nil scene or result")
	}
	replaced := PruneNSGo(doc)
	objs := NSGoObjects(res)
	reg := NSGoRegistry()
	for _, o := range objs {
		for name, raw := range o.Components {
			if _, err := reg.Resolve(name, raw.(map[string]any)); err != nil {
				return 0, fmt.Errorf("spawns: object %q: %s: %w", o.ID, name, err)
			}
		}
	}
	ids := map[string]bool{}
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			ids[o.ID] = true
			return true
		})
	}
	for _, o := range objs {
		if ids[o.ID] {
			return 0, fmt.Errorf("spawns: the scene already has an object %q that is not in group %s", o.ID, NSGoGroup)
		}
	}
	for li := range doc.Layers {
		l := &doc.Layers[li]
		if l.EffectiveSpace() == sceneformat.SpaceScreen {
			continue
		}
		l.Objects = append(l.Objects, objs...)
		return replaced, nil
	}
	return 0, errors.New("spawns: the scene has no world-space layer")
}

// NewNSGoScene is a 3D scene of the level model at model, a slash-separated path, for ApplyNSGo to add to.
func NewNSGoScene(name, model string) *sceneformat.SceneDoc {
	return &sceneformat.SceneDoc{Version: 4, Name: name, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "level", Model: model}}}}}
}
