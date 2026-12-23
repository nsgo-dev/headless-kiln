package sceneimport

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendhair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// hair adds the hair particle systems of mesh object o below its node n, each a node named <object>.<system> drawing one glTF LINES primitive through the points Blender draws its hairs through (blendhair.System.Strands), which Blender's glTF exporter leaves out. Only hair edited in Particle Edit mode is stored in the file; the rest, emitter particles, hair rendered as objects and hair growing from a mesh that modifiers before its system change are reported and left out, child hairs and hair dynamics reported and the parent hairs drawn at rest.
func (bi *blendImport) hair(o *blend.Object, n *ixNode) {
	for k, md := range o.Modifiers {
		if !md.Viewport || md.Kind != "particlesystem" {
			continue
		}
		s := blendhair.ReadSystem(md)
		if s == nil {
			continue
		}
		drop := func(kind, format string, args ...any) {
			bi.bd.drop(kind, o.Name, fmt.Sprintf(format, append([]any{s.Name}, args...)...))
		}
		switch {
		case s.Type == blendhair.TypeEmitter:
			drop("particles", "the emitter particle system %q is left out: kiln imports hair particle systems")
			continue
		case !s.Hair:
			drop("particles", "the particle system %q is left out: kiln imports hair particle systems, and this one is of another kind, such as a fluid domain's liquid particles")
			continue
		case s.Render == blendhair.RenderNone:
			continue
		case s.Render != blendhair.RenderPath:
			drop("particles", "the hair particle system %q renders its hairs as objects or a collection, which kiln does not instance; it is left out")
			continue
		case !s.Edited:
			drop("particles", "the hair particle system %q is left out: it was never edited in Particle Edit mode, so the file does not store its hairs, which Blender grows anew from its random distribution")
			continue
		case slices.ContainsFunc(o.Modifiers[:k], func(m blend.Modifier) bool { return m.Viewport && m.Kind != "particlesystem" }):
			drop("particles", "the hair particle system %q is left out: modifiers before it change the mesh its hairs grow from")
			continue
		}
		if s.Children {
			drop("particles", "the hair particle system %q grows child hairs, which kiln does not; its parent hairs are drawn instead")
		}
		if s.Dynamics {
			drop("simulation", "the hair dynamics of particle system %q are not simulated; its hairs are drawn at rest")
		}
		st := s.Strands(o.Mesh)
		if st.Skipped > 0 {
			bi.bd.drop("particles", o.Name, fmt.Sprintf("%d hairs of particle system %q are left out: they have fewer than two keys or no face of the mesh to grow from", st.Skipped, s.Name))
		}
		if len(st.Offsets) < 2 {
			continue
		}
		if s.Material >= 1 && s.Material <= len(o.Materials) && o.Materials[s.Material-1] != nil {
			// NSGo Game draws glTF lines with their material, but its ExportGLB writes no lines to hang one from (https://github.com/nsgo-dev/nsgo-game/issues/4867).
			drop("material", "the material of hair particle system %q is left out of its glTF lines")
		}
		ip := &ixPoints{name: s.Name, pos: make([][3]float64, len(st.Positions)), lines: []uint32{}, curves: len(st.Offsets) - 1}
		for i, p := range st.Positions {
			ip.pos[i] = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
		}
		for c := range ip.curves {
			for i := uint32(st.Offsets[c]); i+1 < uint32(st.Offsets[c+1]); i++ {
				ip.lines = append(ip.lines, i, i+1)
			}
		}
		n.kids = append(n.kids, &ixNode{name: o.Name + "." + s.Name, m: polymesh.Identity(), draws: []ixDraw{{points: ip}}})
	}
}
