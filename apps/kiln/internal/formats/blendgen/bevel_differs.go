package blendgen

import (
	"slices"
	"strings"
)

// differs names what of the bevel res may differ from Blender's where kiln knows it does not follow every one of Blender's choices, the positions and faces being the same: the values of the new faces, and the corner and point values that come from them, where a UV seam or the border of an open mesh reaches a bevelled vertex and on the patches of vertex bevels and miters, and the corner and point values where one hangs on Blender's rounding (beveller.rounded).
func (b *beveller) differs() []string {
	m := b.m
	if len(b.corners) == 0 {
		return nil
	}
	patches := b.opts.Segments > 1 && (b.opts.VertexSlides != nil || len(b.mitres) > 0)
	edges := patches
	uv := b.uvSeams()
	for k, cs := range b.corners {
		if edges {
			break
		}
		edges = (len(cs) == 1 || uv.seam[k]) && (b.about[k[0]] != nil || b.about[k[1]] != nil)
	}
	corner, face, point := len(m.UVs) > 0, false, m.Weights != nil
	for _, c := range m.Colors {
		corner, point = corner || c.Corner, point || !c.Corner
	}
	for _, a := range m.Attributes {
		if strings.HasPrefix(a.Name, ".") {
			continue
		}
		corner, face, point = corner || a.Domain == "corner", face || a.Domain == "face", point || a.Domain == "point"
	}
	var out []string
	if (edges || b.rounded) && corner {
		out = append(out, "the UVs and other corner values")
	}
	if edges && (face || slices.Max(append([]int32{0}, m.MaterialIndex...)) > 0) {
		out = append(out, "the materials and other face values")
	}
	if point && !b.opts.CopyPoints && (edges || b.rounded) {
		out = append(out, "the vertex group weights and other point values")
	}
	return out
}

// Warning is what a modifier says of res where its values may differ from Blender's, or "".
func (r *Bevelled) Warning() string {
	if len(r.Differs) == 0 {
		return ""
	}
	return strings.Join(r.Differs, ", ") + " of some new faces or vertices of the bevel may differ from Blender's"
}
