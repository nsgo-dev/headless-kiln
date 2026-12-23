package sceneimport

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendhair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// hair adds the particle systems of mesh object o below its node n, which Blender's glTF exporter leaves out: each hair system a node named <object>.<system> drawing one glTF LINES primitive through the points Blender draws its hairs through (blendhair.System.Strands), and each emitter as blendImport.emitter draws it. Hair rendered as an object or a collection is drawn as the copies of it Blender makes on the hairs, as hairCopies adds them. Only hair edited in Particle Edit mode is stored in the file; the rest, hair rendered as halos or lines and hair growing from a mesh that modifiers before its system change are reported and left out, child hairs and hair dynamics reported and the parent hairs drawn at rest.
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
			bi.emitter(o, n, md, s)
			continue
		case !s.Hair:
			drop("particles", "the particle system %q is left out: kiln imports hair and emitter particle systems, and this one is of another kind, such as a fluid domain's liquid particles")
			continue
		case s.Render == blendhair.RenderNone:
			continue
		case s.Render != blendhair.RenderPath && s.Instancing == nil:
			drop("particles", "the hair particle system %q renders its hairs as halos or lines, which kiln does not draw; it is left out")
			continue
		case s.Instancing != nil && len(s.Instancing.Objects) == 0:
			// Blender draws nothing for a system that names no object, an empty collection or only counts of zero.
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
		if s.Instancing != nil {
			bi.hairCopies(o, s, drop)
			continue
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

// hairCopies adds the copies of an object or a collection that hair system s of mesh object o makes on its hairs (blendhair.System.HairInstances) in a node <object>.<system> at the scene's root, as emitter does, reporting with drop the hairs it leaves out and a collection's objects picked at random.
func (bi *blendImport) hairCopies(o *blend.Object, s *blendhair.System, drop func(kind, format string, args ...any)) {
	if s.Instancing.Random {
		drop("particles", "the hair particle system %q picks the objects of its collection for its hairs at random, from a seed the file does not keep; they are taken in turn")
	}
	copies, skipped := s.HairInstances(o.Mesh, o.World)
	if skipped > 0 {
		bi.bd.drop("particles", o.Name, fmt.Sprintf("%d hairs of particle system %q are left out: they have fewer than two keys, no length or no face of the mesh to grow from", skipped, s.Name))
	}
	pn := &ixNode{name: o.Name + "." + s.Name, m: polymesh.Identity()}
	reported := map[*blend.Object]bool{}
	for _, c := range copies {
		bi.copyObject(o, pn, c.Object, c.World, reported)
	}
	bi.ix.roots = append(bi.ix.roots, pn)
}

// emitter adds the particles emitter system s of mesh object o, read from its Particle System modifier md, shows at the posed frame below o's node n, in a node named <object>.<system>: particles drawn as halos as a point cloud, glTF points or, with -point-cloud spheres, spheres, each particle's size its radius, and particles rendered as an object or a collection as the copies of it Blender makes on them (blendhair.System.Instances), in a node of that name at the scene's root instead. The particles alive at the frame, their places, rotations and sizes come from the system's point cache (blendhair.System.Show). Particles rendered as lines or paths, a cache that cannot be read or does not hold the frame, the unborn and dead particles Blender shows, random lifetimes and sizes, which the file does not keep, and a collection's objects picked at random are reported.
func (bi *blendImport) emitter(o *blend.Object, n *ixNode, md blend.Modifier, s *blendhair.System) {
	drop := func(kind, format string, args ...any) {
		bi.bd.drop(kind, o.Name, fmt.Sprintf(format, append([]any{s.Name}, args...)...))
	}
	switch s.Render {
	case blendhair.RenderNone:
		return
	case blendhair.RenderHalo:
	case blendhair.RenderObject, blendhair.RenderCollection:
		// Blender draws nothing for a system that names no object, an empty collection or only counts of zero.
		if len(s.Instancing.Objects) == 0 {
			return
		}
		if s.Instancing.Random {
			drop("particles", "the emitter %q picks the objects of its collection for its particles at random, from a seed the file does not keep; they are taken in turn")
		}
	default:
		drop("particles", "the emitter %q renders its particles as lines or paths, which kiln does not draw; it is left out")
		return
	}
	c, err := blendsim.Open(s.Cache, o.Name, blendsim.KindParticles, bi.at.FileName, md.Open)
	if err != nil {
		drop("particles", "the emitter %q is left out: %v", err)
		return
	}
	if !c.Baked {
		drop("simulation", "the particle cache of emitter %q is not baked; its particles are drawn as simulated when the file was saved")
	}
	if s.RandomLifetime > 0 {
		drop("particles", "the particles of emitter %q live random lifetimes, which the file does not keep; each is drawn alive for the base lifetime")
	}
	if s.RandomSize > 0 {
		drop("particles", "the particles of emitter %q have random sizes, which the file does not keep; each is drawn at the base size")
	}
	if s.ShowUnborn || s.ShowDead {
		drop("particles", "Blender also shows the unborn or dead particles of emitter %q, whose places its cache does not keep; only the living ones are drawn")
	}
	frame := int(math.Round(bi.at.Frame))
	sh, err := s.Show(c, frame)
	if err != nil {
		drop("particles", "the emitter %q is left out: %v", err)
		return
	}
	if len(sh.Positions) == 0 {
		detail := "no particle of emitter %q is alive at frame %d"
		if !bi.current {
			detail += "; -pose current draws the frame the file was saved on"
		}
		drop("particles", detail, frame)
		return
	}
	if len(c.Frames()) > 1 {
		drop("animation", "the particles of emitter %q are drawn as they are at frame %d, not animated", frame)
	}
	if s.Instancing != nil {
		// The copies hang from a node at the scene's root, at their world transforms: below an emitter that scales unevenly they would shear, which a node cannot.
		pn := &ixNode{name: o.Name + "." + s.Name, m: polymesh.Identity()}
		reported := map[*blend.Object]bool{}
		for _, c := range s.Instances(sh) {
			bi.copyObject(o, pn, c.Object, c.World, reported)
		}
		bi.ix.roots = append(bi.ix.roots, pn)
		return
	}
	inv, ok := o.World.Inverse()
	if !ok {
		drop("particles", "the emitter %q is left out: its object's transform has no inverse to take the particles' world places into its space")
		return
	}
	pc := &blend.PointCloud{Name: s.Name, Positions: make([][3]float32, len(sh.Positions)), Radius: sh.Size}
	for i, p := range sh.Positions {
		q := inv.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		pc.Positions[i] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
	}
	var mat *blend.Material
	if s.Material >= 1 && s.Material <= len(o.Materials) {
		mat = o.Materials[s.Material-1]
	}
	pc.Materials = []*blend.Material{mat}
	m := pointMesh(pc)
	d := ixDraw{points: bi.glPoints(o, m)}
	if bi.spheres {
		d = bi.meshDraw(o, sphereMesh(m, pc.Radius))
	} else if mat != nil {
		// NSGo Game draws glTF points with their material, but its ExportGLB writes no points to hang one from (https://github.com/nsgo-dev/nsgo-game/issues/4867).
		drop("material", "the material of emitter %q is left out of its glTF points; -point-cloud spheres draws the particles as spheres with it")
	}
	n.kids = append(n.kids, &ixNode{name: o.Name + "." + s.Name, m: polymesh.Identity(), draws: []ixDraw{d}})
}
