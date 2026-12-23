package cliuv

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// blendSoftFields reads the force fields of the .blend file at path that act on its soft body, weighed by the soft body's effector weights when one object has a soft body, and what they approximate or leave out, collision objects and the meshes without a soft body among it.
func blendSoftFields(path string) ([]scenesculpt.ForceField, []string, error) {
	sc, err := blendsim.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	fields, notes := blendsim.ReadFields(sc)
	var soft, others []string
	for _, o := range sc.Objects {
		if o.Type == "mesh" && !hasModifier(o.Modifiers, "softbody") {
			others = append(others, o.Name)
		}
		if sb := o.Value.Get("soft"); sb.Valid() && hasModifier(o.Modifiers, "softbody") {
			soft = append(soft, o.Name)
			if len(soft) == 1 {
				fields, _ = blendsim.Weigh(fields, sb.Get("effector_weights"))
			}
		}
		if hasModifier(o.Modifiers, "collision") {
			notes = append(notes, fmt.Sprintf("%s: kiln softbody collides with its ground alone, and the collision object is left out", o.Name))
		}
	}
	if len(soft) > 0 && len(others) > 0 {
		notes = append(notes, fmt.Sprintf("kiln softbody simulates every visible mesh as a soft body, where Blender simulates %s alone, so %d other meshes such as %s move too", strings.Join(soft, ", "), len(others), others[0]))
	}
	if len(soft) > 1 {
		notes = append(notes, fmt.Sprintf("%d objects have soft bodies, and the force fields are weighed by the effector weights of the first, %s", len(soft), soft[0]))
	}
	out := make([]scenesculpt.ForceField, len(fields))
	for i, f := range fields {
		out[i] = f.Field
	}
	return out, notes, nil
}

// hasModifier reports whether mods holds a modifier of kind on in the viewport.
func hasModifier(mods []blend.Modifier, kind string) bool {
	return slices.ContainsFunc(mods, func(m blend.Modifier) bool { return m.Viewport && m.Kind == kind })
}
