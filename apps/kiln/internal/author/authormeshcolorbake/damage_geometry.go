package authormeshcolorbake

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// damageCells are the Voronoi cells of the partial fracture, by seed, and which of them are gone.
type damageCells struct {
	seeds   []cadcore.Vec3
	removed []bool
}

// nearest returns the seed closest to p other than skip, the cell p lies in when skip is -1.
func (c *damageCells) Nearest(p cadcore.Vec3, skip int) int {
	best, bestD := -1, math.Inf(1)
	for i, s := range c.seeds {
		if i == skip {
			continue
		}
		if d := p.Sub(s).LenSq(); d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// damageClipVert is a corner of a clipped polygon: its world position and its barycentric weights over the source triangle, from which every attribute is interpolated.
type damageClipVert struct {
	w cadcore.Vec3
	b [3]float64
}

// damagePlane holds a point x inside a cell when n.x <= off.
type damagePlane struct {
	n   cadcore.Vec3
	off float64
}

// cellPlanes returns the bisector planes bounding cell r.
func (c *damageCells) cellPlanes(r int) []damagePlane {
	sr := c.seeds[r]
	out := make([]damagePlane, 0, len(c.seeds)-1)
	for j, sj := range c.seeds {
		if j == r {
			continue
		}
		d := sj.Sub(sr)
		l := d.Len()
		if l < 1e-12 {
			continue
		}
		n := d.Scale(1 / l)
		out = append(out, damagePlane{n: n, off: n.Dot(sr.Add(sj).Scale(0.5))})
	}
	return out
}

// damageCutter removes the parts of triangles inside the removed cells.
type damageCutter struct {
	planes [][]damagePlane // per removed cell
	eps    float64
}

func newDamageCutter(c *damageCells, eps float64) *damageCutter {
	k := &damageCutter{eps: eps}
	for r, gone := range c.removed {
		if gone {
			k.planes = append(k.planes, c.cellPlanes(r))
		}
	}
	return k
}

// outside reports whether every corner of poly is strictly outside one plane of the cell, so the cell cannot touch it.
func (k *damageCutter) outside(poly []damageClipVert, planes []damagePlane) bool {
	for _, pl := range planes {
		all := true
		for _, v := range poly {
			if pl.n.Dot(v.w)-pl.off <= k.eps {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// untouched reports whether no removed cell reaches poly.
func (k *damageCutter) untouched(poly []damageClipVert) bool {
	for _, planes := range k.planes {
		if !k.outside(poly, planes) {
			return false
		}
	}
	return true
}

// keep returns the convex pieces of poly outside every removed cell: each cell is subtracted by peeling off, plane by plane, what lies outside it, and dropping what remains inside.
func (k *damageCutter) keep(poly []damageClipVert) [][]damageClipVert {
	pieces := [][]damageClipVert{poly}
	for _, planes := range k.planes {
		var next [][]damageClipVert
		for _, p := range pieces {
			if k.outside(p, planes) {
				next = append(next, p)
				continue
			}
			rest := p
			for _, pl := range planes {
				out, in := k.split(rest, pl)
				if len(out) >= 3 {
					next = append(next, out)
				}
				rest = in
				if len(rest) < 3 {
					break
				}
			}
		}
		pieces = next
		if len(pieces) == 0 {
			break
		}
	}
	return pieces
}

// split cuts a convex polygon by a plane into the part outside it (n.x > off) and the part inside.
func (k *damageCutter) split(poly []damageClipVert, pl damagePlane) (out, in []damageClipVert) {
	n := len(poly)
	d := make([]float64, n)
	for i, v := range poly {
		d[i] = pl.n.Dot(v.w) - pl.off
		if math.Abs(d[i]) <= k.eps {
			d[i] = 0
		}
	}
	for i := range n {
		a, da := poly[i], d[i]
		j := (i + 1) % n
		b, db := poly[j], d[j]
		switch {
		case da > 0:
			out = append(out, a)
		case da < 0:
			in = append(in, a)
		default:
			out = append(out, a)
			in = append(in, a)
		}
		if (da > 0 && db < 0) || (da < 0 && db > 0) {
			t := da / (da - db)
			v := damageClipVert{w: a.w.Add(b.w.Sub(a.w).Scale(t))}
			for c := range 3 {
				v.b[c] = a.b[c] + (b.b[c]-a.b[c])*t
			}
			out = append(out, v)
			in = append(in, v)
		}
	}
	return out, in
}

// damageCutBuilt removes from every part of b what lies inside the removed cells, keeping each kept triangle's vertices and interpolating the attributes of the vertices the cut makes.
func damageCutBuilt(b *scenemodel.Built, cells *damageCells) {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, s := range cells.seeds {
		for k, v := range [3]float64{s.X, s.Y, s.Z} {
			lo[k], hi[k] = min(lo[k], v), max(hi[k], v)
		}
	}
	span := math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
	cut := newDamageCutter(cells, 1e-9*max(span, 1))
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			p.Mesh, p.VertexColors = damageCutMesh(p.Mesh, p.VertexColors, wm, cut)
			for li := range p.LODs {
				lod := &p.LODs[li]
				lod.Mesh, lod.VertexColors = damageCutMesh(lod.Mesh, lod.VertexColors, wm, cut)
				lod.Triangles = uint32(mnoiTriCount(lod.Mesh))
				lod.Vertices = uint32(len(lod.Mesh.Positions))
			}
		}
	}
	damageUniqueMeshIDs(b)
}

// damageCutMesh cuts one mesh in its node's space wm, returning it with only the vertices its triangles use.
func damageCutMesh(m render3d.Mesh, colors []math3d.Vec4, wm math3d.Mat4, cut *damageCutter) (render3d.Mesh, []math3d.Vec4) {
	tris := mnoiExtractTriangles(&m)
	if len(tris) == 0 {
		return m, colors
	}
	world := make([]cadcore.Vec3, len(m.Positions))
	for i, p := range m.Positions {
		w := wm.TransformPoint(p)
		world[i] = cadcore.Vec3{X: float64(w.X), Y: float64(w.Y), Z: float64(w.Z)}
	}
	hasColors := len(colors) == len(m.Positions)
	out := render3d.Mesh{}
	var outColors []math3d.Vec4
	remap := make(map[uint32]uint32)
	use := func(i uint32) uint32 {
		if j, ok := remap[i]; ok {
			return j
		}
		j := uint32(len(out.Positions))
		remap[i] = j
		damageCopyVertex(&out, m, i)
		if hasColors {
			outColors = append(outColors, colors[i])
		}
		return j
	}
	add := func(t [3]uint32, v damageClipVert) uint32 {
		for c := range 3 {
			if v.b[c] == 1 {
				return use(t[c])
			}
		}
		j := uint32(len(out.Positions))
		damageLerpVertex(&out, m, t, v.b)
		if hasColors {
			var c math3d.Vec4
			for k := range 3 {
				c = c.Add(colors[t[k]].Scale(float32(v.b[k])))
			}
			outColors = append(outColors, c)
		}
		return j
	}
	for _, t := range tris {
		poly := []damageClipVert{
			{w: world[t[0]], b: [3]float64{1, 0, 0}},
			{w: world[t[1]], b: [3]float64{0, 1, 0}},
			{w: world[t[2]], b: [3]float64{0, 0, 1}},
		}
		if cut.untouched(poly) {
			out.Indices = append(out.Indices, use(t[0]), use(t[1]), use(t[2]))
			continue
		}
		for _, piece := range cut.keep(poly) {
			if damagePolyArea(piece) <= 1e-14 {
				continue
			}
			first := add(t, piece[0])
			prev := add(t, piece[1])
			for _, v := range piece[2:] {
				next := add(t, v)
				out.Indices = append(out.Indices, first, prev, next)
				prev = next
			}
		}
	}
	if len(out.Indices) == 0 {
		return render3d.Mesh{}, nil
	}
	return out, outColors
}

func damagePolyArea(poly []damageClipVert) float64 {
	var a cadcore.Vec3
	for i := 1; i+1 < len(poly); i++ {
		a = a.Add(poly[i].w.Sub(poly[0].w).Cross(poly[i+1].w.Sub(poly[0].w)))
	}
	return a.Len() / 2
}

// damageCopyVertex appends vertex i of m to out with every attribute m has.
func damageCopyVertex(out *render3d.Mesh, m render3d.Mesh, i uint32) {
	n := len(m.Positions)
	out.Positions = append(out.Positions, m.Positions[i])
	if len(m.Normals) == n {
		out.Normals = append(out.Normals, m.Normals[i])
	}
	if len(m.UVs) == n {
		out.UVs = append(out.UVs, m.UVs[i])
	}
	if len(m.UV2s) == n {
		out.UV2s = append(out.UV2s, m.UV2s[i])
	}
	if len(m.Tangents) == n {
		out.Tangents = append(out.Tangents, m.Tangents[i])
	}
	if len(m.LinearColors) == n {
		out.LinearColors = append(out.LinearColors, m.LinearColors[i])
	}
	if len(m.Colors) == n {
		out.Colors = append(out.Colors, m.Colors[i])
	}
}

// damageLerpVertex appends the vertex at barycentric weights b over triangle t of m; packed 8-bit colours take the nearest corner's.
func damageLerpVertex(out *render3d.Mesh, m render3d.Mesh, t [3]uint32, b [3]float64) {
	n := len(m.Positions)
	w := [3]float32{float32(b[0]), float32(b[1]), float32(b[2])}
	v3 := func(s []math3d.Vec3) math3d.Vec3 {
		return s[t[0]].Scale(w[0]).Add(s[t[1]].Scale(w[1])).Add(s[t[2]].Scale(w[2]))
	}
	v2 := func(s []math3d.Vec2) math3d.Vec2 {
		return math3d.Vec2{
			X: s[t[0]].X*w[0] + s[t[1]].X*w[1] + s[t[2]].X*w[2],
			Y: s[t[0]].Y*w[0] + s[t[1]].Y*w[1] + s[t[2]].Y*w[2],
		}
	}
	out.Positions = append(out.Positions, v3(m.Positions))
	if len(m.Normals) == n {
		out.Normals = append(out.Normals, v3(m.Normals).Norm())
	}
	if len(m.UVs) == n {
		out.UVs = append(out.UVs, v2(m.UVs))
	}
	if len(m.UV2s) == n {
		out.UV2s = append(out.UV2s, v2(m.UV2s))
	}
	if len(m.Tangents) == n {
		var xyz math3d.Vec3
		for k := range 3 {
			tg := m.Tangents[t[k]]
			xyz = xyz.Add(math3d.Vec3{X: tg.X, Y: tg.Y, Z: tg.Z}.Scale(w[k]))
		}
		xyz = xyz.Norm()
		out.Tangents = append(out.Tangents, math3d.Vec4{X: xyz.X, Y: xyz.Y, Z: xyz.Z, W: m.Tangents[t[0]].W})
	}
	if len(m.LinearColors) == n {
		var c math3d.Vec4
		for k := range 3 {
			c = c.Add(m.LinearColors[t[k]].Scale(w[k]))
		}
		out.LinearColors = append(out.LinearColors, c)
	}
	if len(m.Colors) == n {
		near := 0
		for k := 1; k < 3; k++ {
			if b[k] > b[near] {
				near = k
			}
		}
		out.Colors = append(out.Colors, m.Colors[t[near]])
	}
}

// damageUniqueMeshIDs gives every part and LOD its own MeshID, since the exporter shares the geometry of parts with one ID and a cut or dent makes instances differ.
func damageUniqueMeshIDs(b *scenemodel.Built) {
	var next uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			next = max(next, p.MeshID)
			for _, l := range p.LODs {
				next = max(next, l.MeshID)
			}
		}
	}
	seen := map[uint32]bool{}
	claim := func(id *uint32) {
		if !seen[*id] {
			seen[*id] = true
			return
		}
		next++
		*id = next
		seen[next] = true
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			claim(&p.MeshID)
			for li := range p.LODs {
				claim(&p.LODs[li].MeshID)
			}
		}
	}
	b.Meshes = max(b.Meshes, int(next))
}

// addCaps closes the holes with the cut faces of the kept chunks that border a removed one, as one drawable with the preset's interior material and planar UVs.
func (p *damagePlan) addCaps(b *scenemodel.Built, removed []bool) error {
	capMesh := cadcore.NewPolyMesh()
	for i, sh := range p.capShards {
		owner := p.shardOwner[i]
		if removed[owner] {
			continue
		}
		for _, f := range sh.Mesh.Faces {
			if f.Material != DamageCapMaterialName || len(f.Verts) < 3 {
				continue
			}
			var c cadcore.Vec3
			for _, vi := range f.Verts {
				c = c.Add(sh.Mesh.Verts[vi])
			}
			c = c.Scale(1 / float64(len(f.Verts))).Add(sh.CenterOfMass)
			if !removed[p.cells.Nearest(c, owner)] {
				continue
			}
			idx := make([]int, len(f.Verts))
			for k, vi := range f.Verts {
				idx[k] = capMesh.AddVert(sh.Mesh.Verts[vi].Add(sh.CenterOfMass))
			}
			fi := capMesh.AddFace(idx, "cap", false)
			capMesh.Faces[fi].Material = DamageCapMaterialName
		}
	}
	if len(capMesh.Faces) == 0 {
		return nil
	}
	parts := authormeshislands.TriangulateWithPlanarUVs(capMesh, cadcore.Vec3{}, p.uvOrigin, p.uvScale, DamageCapMaterialName)

	root := b.Layers["main"]
	if root == nil {
		for _, n := range b.Layers {
			root = n
			break
		}
	}
	node := scene3d.NewNode("damage_caps")
	inv := math3d.Mat4Identity()
	if root != nil {
		if err := root.AddChild(node); err != nil {
			return err
		}
		if m, ok := root.WorldMatrix().Inverse(); ok {
			inv = m
		}
	}
	var matID, meshID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, pt := range d.Parts {
			matID = max(matID, pt.MaterialID)
			meshID = max(meshID, pt.MeshID)
			for _, l := range pt.LODs {
				meshID = max(meshID, l.MeshID)
			}
		}
	}
	matID++
	mat := scenemodel.Material{
		Name:      DamageCapMaterialName,
		BaseColor: authormeshislands.DestructSRGBToLinear(p.preset.InnerColor),
		Roughness: p.preset.InnerRoughness,
		Metallic:  p.preset.OuterMetallic * 0.5,
	}
	d := &scenemodel.Drawable{Node: node, Object: "damage_caps"}
	for _, tp := range parts {
		m := tp.Mesh
		for i, v := range m.Positions {
			m.Positions[i] = inv.TransformPoint(v)
		}
		meshID++
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: m, MeshID: meshID, Material: mat, MaterialID: matID})
	}
	b.Drawables = append(b.Drawables, d)
	if b.Objects != nil {
		b.Objects["damage_caps"] = node
	}
	b.Meshes = max(b.Meshes, int(meshID))
	b.Materials++
	return nil
}

// damageSnapshotNormals keeps every part's normals before the dents, which tell creases from smooth surface.
func damageSnapshotNormals(b *scenemodel.Built) map[*render3d.Mesh][]math3d.Vec3 {
	out := map[*render3d.Mesh][]math3d.Vec3{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			out[m] = append([]math3d.Vec3(nil), m.Normals...)
			for li := range d.Parts[pi].LODs {
				lm := &d.Parts[pi].LODs[li].Mesh
				out[lm] = append([]math3d.Vec3(nil), lm.Normals...)
			}
		}
	}
	return out
}

// damageRecalcNormals shades the dents: each vertex averages the normals of the faces around its position whose corners were shaded with it before (within 60 degrees), so the dents read in the light while creases and the edges of the caps stay sharp. Tangents follow where the part has them or a normal map.
func damageRecalcNormals(b *scenemodel.Built, before map[*render3d.Mesh][]math3d.Vec3) {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			damageRecalcMeshNormals(&p.Mesh, before[&p.Mesh], len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil)
			for li := range p.LODs {
				lm := &p.LODs[li].Mesh
				damageRecalcMeshNormals(lm, before[lm], len(lm.Tangents) > 0 || p.Material.NormalTexture != nil)
			}
		}
	}
}

func damageRecalcMeshNormals(m *render3d.Mesh, orig []math3d.Vec3, tangents bool) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	if len(orig) != n {
		mnoiRecalcSmoothNormals(m)
	} else {
		group := map[mnoiPosKey][]uint32{}
		keys := make([]mnoiPosKey, n)
		for i, p := range m.Positions {
			k := mnoiQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
			keys[i] = k
			group[k] = append(group[k], uint32(i))
		}
		acc := make([][3]float64, n)
		for _, t := range mnoiExtractTriangles(m) {
			p0, p1, p2 := mnoiVec3To64(m.Positions[t[0]]), mnoiVec3To64(m.Positions[t[1]]), mnoiVec3To64(m.Positions[t[2]])
			fn, area := mnoiTriangleNormalArea(p0, p1, p2)
			if area <= 0 {
				continue
			}
			angles := [3]float64{mnoiCornerAngle(p0, p1, p2), mnoiCornerAngle(p1, p2, p0), mnoiCornerAngle(p2, p0, p1)}
			for c := range 3 {
				v := t[c]
				w := area * angles[c]
				for _, u := range group[keys[v]] {
					if orig[u].Dot(orig[v]) < 0.5 {
						continue
					}
					acc[u][0] += fn[0] * w
					acc[u][1] += fn[1] * w
					acc[u][2] += fn[2] * w
				}
			}
		}
		m.Normals = make([]math3d.Vec3, n)
		for i, a := range acc {
			l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
			if l < 1e-18 {
				m.Normals[i] = orig[i]
				continue
			}
			m.Normals[i] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
		}
	}
	if tangents && len(m.UVs) == n {
		mnoiRefreshTangents(m)
	}
}
