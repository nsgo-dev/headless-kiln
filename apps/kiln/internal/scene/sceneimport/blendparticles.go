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
		keep, points, _ := bi.finiteCurves(o, st.Offsets, st.Positions)
		if len(keep) == 0 {
			continue
		}
		if s.Material >= 1 && s.Material <= len(o.Materials) && o.Materials[s.Material-1] != nil {
			// NSGo Game draws glTF lines with their material, but kiln writes the lines itself (addPointPrimitives) and leaves materials out.
			drop("material", "the material of hair particle system %q is left out of its glTF lines")
		}
		ip := &ixPoints{name: s.Name, pos: make([][3]float64, len(points)), lines: []uint32{}, curves: len(keep)}
		for i, v := range points {
			p := st.Positions[v]
			ip.pos[i] = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
		}
		next := uint32(0)
		for _, c := range keep {
			end := next + uint32(st.Offsets[c+1]-st.Offsets[c])
			for i := next; i+1 < end; i++ {
				ip.lines = append(ip.lines, i, i+1)
			}
			next = end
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

// emitter adds the particles emitter system s of mesh object o, read from its Particle System modifier md, shows over the frames its point cache holds below o's node n, in a node named <object>.<system>: particles drawn as halos as a point cloud, glTF points or, with -point-cloud spheres, spheres, each particle's size its radius, and particles rendered as an object or a collection as the copies of it Blender makes on them (blendhair.System.Instances), in a node of that name at the scene's root instead. The particles alive at each frame, their places, rotations and sizes come from the system's point cache (blendhair.System.Show). When the cache holds more than one frame, the clip "simulation" plays them: a point cloud is a child named <object>.<system> <frame> for each cached frame, shown at its frame until the next and scaled to nothing otherwise, and one, <object>.<system> outside, drawing nothing, shown before and after them, as a liquid's frames are (fluidAnim); a copy is a node per particle, keyed at each cached frame to the particle's place, rotation and size there and scaled to nothing while the particle is unborn or dead (particleAnim). The scene as posed shows the frame it is posed at. A hidden child of glTF points still draws them, at one point at the emitter's origin, as glTF points cannot be scaled away. Particles rendered as lines or paths, a cache that cannot be read or does not hold the posed frame, the unborn and dead particles Blender shows, random lifetimes and sizes, which the file does not keep, and a collection's objects picked at random are reported.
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
	bi.reportDamaged(o.Name, fmt.Sprintf("emitter %q", s.Name), c.Damaged())
	frame := int(math.Round(bi.at.Frame))
	sh, err := s.Show(c, frame)
	if err != nil {
		drop("particles", "the emitter %q is left out: %v", err)
		return
	}
	// The particles of each frame the cache holds, which the clip plays when there are two frames or more.
	var frames []int
	var shows []*blendhair.Shown
	total := 0
	for _, f := range c.Frames() {
		if fs, err := s.Show(c, f); err == nil {
			frames, shows = append(frames, f), append(shows, fs)
			total += len(fs.Positions)
		}
	}
	animated := len(frames) > 1
	if animated && total > maxMorphDeltas {
		drop("animation", "the particles of emitter %q over its cached frames number more than the %d kiln keeps; they are drawn as they are at frame %d, not animated", maxMorphDeltas, frame)
		animated = false
	}
	if len(sh.Positions) == 0 && !animated {
		detail := "no particle of emitter %q is alive at frame %d"
		if !bi.current {
			detail += "; -pose current draws the frame the file was saved on"
		}
		drop("particles", detail, frame)
		return
	}
	name := o.Name + "." + s.Name
	shown := fluidShown(frames, bi.at.Frame)
	if s.Instancing != nil {
		// The copies hang from a node at the scene's root, at their world transforms: below an emitter that scales unevenly they would shear, which a node cannot.
		pn := &ixNode{name: name, m: polymesh.Identity()}
		bi.ix.roots = append(bi.ix.roots, pn)
		reported := map[*blend.Object]bool{}
		if !animated {
			for _, c := range s.Instances(sh) {
				bi.copyObject(o, pn, c.Object, c.World, reported)
			}
			return
		}
		// A particle's copies are told apart by their order among its copies, which its index fixes, so each keeps its object over the frames.
		type copyKey struct{ particle, k int }
		var keys []copyKey
		objects := map[copyKey]*blend.Object{}
		mats := map[copyKey][]polymesh.Mat4{}
		for i, fs := range shows {
			seen := map[int]int{}
			for _, in := range s.Instances(fs) {
				k := copyKey{in.Particle, seen[in.Particle]}
				seen[in.Particle]++
				if _, ok := mats[k]; !ok {
					keys = append(keys, k)
					objects[k] = in.Object
					mats[k] = slices.Repeat([]polymesh.Mat4{hiddenNode}, len(frames))
				}
				mats[k][i] = in.World
			}
		}
		pa := particleAnim{frames: frames}
		for _, k := range keys {
			m := hiddenNode
			if shown >= 0 {
				m = mats[k][shown]
			}
			bi.copyObject(o, pn, objects[k], m, reported)
			pa.nodes = append(pa.nodes, pn.kids[len(pn.kids)-1])
			pa.mats = append(pa.mats, mats[k])
		}
		bi.particleAnims = append(bi.particleAnims, pa)
		return
	}
	inv, ok := o.World.Inverse()
	if !ok {
		drop("particles", "the emitter %q is left out: its object's transform has no inverse to take the particles' world places into its space")
		return
	}
	var mat *blend.Material
	if s.Material >= 1 && s.Material <= len(o.Materials) {
		mat = o.Materials[s.Material-1]
	}
	if mat != nil && !bi.spheres {
		// NSGo Game draws glTF points with their material, but kiln writes the points itself (addPointPrimitives) and leaves materials out.
		drop("material", "the material of emitter %q is left out of its glTF points; -point-cloud spheres draws the particles as spheres with it")
	}
	// draw draws the particles sh shows in o's space.
	draw := func(sh *blendhair.Shown) []ixDraw {
		pc := &blend.PointCloud{Name: s.Name, Positions: make([][3]float32, len(sh.Positions)), Radius: sh.Size}
		for i, p := range sh.Positions {
			q := inv.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
			pc.Positions[i] = [3]float32{float32(q[0]), float32(q[1]), float32(q[2])}
		}
		pc.Materials = []*blend.Material{mat}
		pc = bi.finitePoints(o, pc)
		if len(pc.Positions) == 0 {
			return nil
		}
		m := pointMesh(pc)
		if bi.spheres {
			return []ixDraw{bi.meshDraw(o, sphereMesh(m, pc.Radius))}
		}
		return []ixDraw{{points: bi.glPoints(o, m)}}
	}
	if !animated {
		n.kids = append(n.kids, &ixNode{name: name, m: polymesh.Identity(), draws: draw(sh)})
		return
	}
	pn := &ixNode{name: name, m: polymesh.Identity()}
	fa := fluidAnim{frames: frames}
	for i, f := range frames {
		k := &ixNode{name: fmt.Sprintf("%s %d", name, f), m: hiddenNode}
		if i == shown {
			k.m = polymesh.Identity()
		}
		if len(shows[i].Positions) > 0 {
			k.draws = draw(shows[i])
		}
		fa.kids = append(fa.kids, k)
	}
	fa.outside = &ixNode{name: name + " outside", m: hiddenNode}
	if shown < 0 {
		fa.outside.m = polymesh.Identity()
	}
	pn.kids = append(slices.Clone(fa.kids), fa.outside)
	n.kids = append(n.kids, pn)
	bi.fluids = append(bi.fluids, fa)
}

// particleAnim is the copies of an emitter's particles, whose nodes the simulation clip keys at each cached frame to their matrices there, hiddenNode where the particle is not alive, and hides before and after the frames.
type particleAnim struct {
	frames []int
	nodes  []*ixNode
	// mats holds each node's matrix at each of frames.
	mats [][]polymesh.Mat4
}
