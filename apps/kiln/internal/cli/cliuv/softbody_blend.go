package cliuv

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// blendSoft is a .blend file's soft body scene as kiln softbody takes it.
type blendSoft struct {
	// soft names the objects with a Soft Body modifier, which alone Blender simulates; objects names every object.
	soft, objects map[string]bool
	// fields are the force fields acting on the soft body, weighed by the first soft body's effector weights.
	fields []scenesculpt.ForceField
	// notes are what kiln softbody approximates or leaves out.
	notes []string
}

// readBlendSoft reads the soft bodies of the .blend file at path, the force fields that act on them and what kiln softbody approximates or leaves out of them, collision objects among it.
func readBlendSoft(path string) (*blendSoft, error) {
	sc, err := blendsim.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fields, notes := blendsim.ReadFields(sc)
	b := &blendSoft{soft: map[string]bool{}, objects: map[string]bool{}, notes: notes}
	var first string
	for _, o := range sc.Objects {
		b.objects[o.Name] = true
		if sb := o.Value.Get("soft"); sb.Valid() && hasModifier(o.Modifiers, "softbody") {
			b.soft[o.Name] = true
			if first == "" {
				first = o.Name
				fields, _ = blendsim.Weigh(fields, sb.Get("effector_weights"))
			}
		}
		if hasModifier(o.Modifiers, "collision") {
			b.notes = append(b.notes, fmt.Sprintf("%s: kiln softbody collides with its ground alone, and the collision object is left out", o.Name))
		}
	}
	if len(b.soft) > 1 {
		b.notes = append(b.notes, fmt.Sprintf("%d objects have soft bodies, and the force fields are weighed by the effector weights of the first, %s", len(b.soft), first))
	}
	b.fields = make([]scenesculpt.ForceField, len(fields))
	for i, f := range fields {
		b.fields[i] = f.Field
	}
	return b, nil
}

// keep leaves in built only the drawables of the soft body objects, as Blender simulates those alone: a drawable belongs to the nearest object at or above its node. It returns how many it kept.
func (b *blendSoft) keep(built *scenemodel.Built) int {
	built.Drawables = slices.DeleteFunc(built.Drawables, func(d *scenemodel.Drawable) bool {
		return d == nil || !b.soft[b.objectOf(d.Node)]
	})
	return len(built.Drawables)
}

// objectOf returns the name of the object node n belongs to, the nearest at or above it named after one, empty for none.
func (b *blendSoft) objectOf(n *scene3d.Node) string {
	for ; n != nil; n = n.Parent() {
		if b.objects[n.Name] {
			return n.Name
		}
	}
	return ""
}

// hasModifier reports whether mods holds a modifier of kind on in the viewport.
func hasModifier(mods []blend.Modifier, kind string) bool {
	return slices.ContainsFunc(mods, func(m blend.Modifier) bool { return m.Viewport && m.Kind == kind })
}
