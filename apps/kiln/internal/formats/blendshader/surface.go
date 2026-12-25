package blendshader

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Surface is the geometry a material is baked over: one object's mesh, the faces of one of its material slots, placed in the world.
type Surface struct {
	// Name names the object in reports.
	Name string
	Mesh *blend.Mesh
	// Normals are the mesh's shading normals per corner, as blend.Mesh.CornerNormals gives them.
	Normals [][3]float32
	// World places the object in the world.
	World polymesh.Mat4
	// Slot is the material slot whose faces are baked, of Slots slots; a face's slot index is clamped into range, as Blender renders it.
	Slot, Slots int
	// Object is the object the surface belongs to, whose colour and pass index the Object Info node reads; nil reads Blender's defaults. The node's random number comes from Name, the object's name, as Cycles derives it.
	Object *blend.Object
	// Rays indexes triangles for the rays the Ambient Occlusion and Bevel nodes trace: given the object's triangles in world space, it returns a function calling hit for the triangles the ray o + t·d meets at t in [0, maxT], in any order, until hit returns false. Nil traces nothing, so ambient occlusion reads as unoccluded and a bevel as the point's own normal.
	Rays func(tris [][3][3]float64) func(o, d [3]float64, maxT float64, hit func(tri int, t float64) bool)
	// Tangents returns MikkTSpace tangents for triangles given as consecutive corners, one per corner, in glTF's convention: xyz the tangent, w the sign that turns cross(normal, tangent) toward decreasing V of UVs laid out as glTF reads an image. Nil leaves normal maps in tangent space unperturbed.
	Tangents func(positions, normals [][3]float32, uvs [][2]float32) [][4]float32
	// Undisplaced are the mesh's vertex positions before its materials displaced it (see DisplaceMesh), which Cycles reads Generated coordinates and the automatic texture space from; nil when the mesh was not displaced.
	Undisplaced [][3]float32
}

// point is what the shader reads of the surface at one texel: positions and normals in world and object space, the mesh's texture space coordinate, the UV maps and colour attributes the program names, and MikkTSpace tangents of its UV maps.
type point struct {
	s *surface
	// P and N are the world position and shading normal, Ng the geometric normal; Pobj and Nobj are P and N in object space.
	P, N, Ng   vec
	Pobj, Nobj vec
	// Nsmooth is the object-space normal a tangent-space normal map is built on: the corner normals interpolated and normalised, or the geometric normal on a flat face.
	Nsmooth vec
	gen     vec
	uv      []vec
	col     [][4]float32
	tan     []vec
	tsign   []float32
	// dP is the compact differential of Cycles' bake: half the size of a texel on the surface.
	dP float32
	// tri and bary locate the point on its triangle, and du, dv are the barycentric steps of unit moves along the two directions makeOrthonormals gives around Ng, for the bump node.
	tri    int
	bary   [3]float32
	du, dv [2]float32
}

// shift returns the point moved by fx and fy texel sizes along the two directions the bump node samples its height at, every attribute interpolated there.
func (p *point) shift(fx, fy float32) *point {
	if p.s == nil {
		q := *p
		return &q
	}
	b1 := p.bary[1] + (fx*p.du[0]+fy*p.du[1])*p.dP
	b2 := p.bary[2] + (fx*p.dv[0]+fy*p.dv[1])*p.dP
	q := &point{}
	p.s.fill(q, p.tri, [3]float32{1 - b1 - b2, b1, b2})
	q.dP, q.du, q.dv = p.dP, p.du, p.dv
	return q
}

// tri is one triangle of the surface: its corners in the mesh.
type tri struct {
	c    [3]int
	face int
}

// surface is a Surface prepared for one program: its triangles, transforms, texture space and the attribute layers the program reads in its order.
type surface struct {
	*Surface
	tris []tri
	// world and its inverse, and the normal matrix (the inverse transpose of world's linear part).
	world, inv polymesh.Mat4
	nrm        [9]float64
	texLoc     [3]float32
	texScale   [3]float32
	// uvs and cols are the program's UV maps and colour attributes, nil where the mesh lacks one; ctan the tangents of each UV map the program reads them for, per triangle corner.
	uvs  [][][2]float32
	cols []*blend.ColorAttribute
	ctan [][][4]float32
	// pointy and islands are Cycles' pointiness and random per island attributes per vertex, nil unless the program reads them; rt is the surface's whole object for the rays the program traces, nil when it traces none.
	pointy, islands []float32
	rt              *rayScene
	// obColor, obIndex and obRandom are the Object Info node's colour and alpha, pass index and random number.
	obColor           [4]float32
	obIndex, obRandom float32
}

func vec3(a [3]float32) vec      { return vec{X: a[0], Y: a[1], Z: a[2]} }
func vec64(a [3]float64) vec     { return vec{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])} }
func arr64(a vec) [3]float64     { return [3]float64{float64(a.X), float64(a.Y), float64(a.Z)} }
func vec2(a [2]float32) vec      { return vec{X: a[0], Y: a[1]} }
func (s *surface) pos(c int) vec { return vec3(s.Mesh.Positions[s.Mesh.CornerVerts[c]]) }

// triangulate splits a face as Blender's corner triangles do, which Cycles bakes over: a quad along its first diagonal unless the quad folds over it, other faces as kiln's import does. Measured against Cycles bakes of quads with differing corner colours.
func triangulate(pts [][3]float64) [][3]int {
	if len(pts) != 4 {
		return polymesh.Triangulate(pts)
	}
	sub := func(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	cross := func(a, b [3]float64) [3]float64 {
		return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}
	d := sub(pts[2], pts[0])
	n1, n2 := cross(sub(pts[1], pts[0]), d), cross(d, sub(pts[3], pts[0]))
	if n1[0]*n2[0]+n1[1]*n2[1]+n1[2]*n2[2] < 0 {
		return [][3]int{{0, 1, 3}, {1, 2, 3}}
	}
	return [][3]int{{0, 1, 2}, {0, 2, 3}}
}

// prepare triangulates the slot's faces, those in the UDIM tile when it is not 0, as Blender does and reads the layers p names.
func prepare(S *Surface, p *program, tile int) *surface {
	s := &surface{Surface: S, world: S.World}
	if inv, ok := S.World.Inverse(); ok {
		s.inv = inv
		// Mat4 is column-major, so row r of the inverse transpose is column r of the inverse.
		s.nrm = [9]float64{inv[0], inv[1], inv[2], inv[4], inv[5], inv[6], inv[8], inv[9], inv[10]}
	} else {
		s.inv = polymesh.Identity()
		s.nrm = [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	m := S.Mesh
	nSlots := max(1, S.Slots)
	pts := make([][3]float64, 0, 8)
	for f := range m.Faces() {
		a, b := m.Face(f)
		if b-a < 3 {
			continue
		}
		slot := 0
		if m.MaterialIndex != nil {
			slot = int(max(0, min(m.MaterialIndex[f], int32(nSlots-1))))
		}
		if slot != S.Slot || (tile != 0 && FaceTile(m, f) != tile) {
			continue
		}
		pts = pts[:0]
		for c := a; c < b; c++ {
			pt := m.Positions[m.CornerVerts[c]]
			pts = append(pts, [3]float64{float64(pt[0]), float64(pt[1]), float64(pt[2])})
		}
		for _, t := range triangulate(pts) {
			s.tris = append(s.tris, tri{c: [3]int{a + t[0], a + t[1], a + t[2]}, face: f})
		}
	}
	s.texSpace()
	for i, name := range p.uvNames {
		var data [][2]float32
		for j, uv := range m.UVs {
			if (i == 0 && j == 0) || (i > 0 && uv.Name == name) {
				data = uv.Data
				break
			}
		}
		s.uvs = append(s.uvs, data)
	}
	for _, name := range p.colorNames {
		var col *blend.ColorAttribute
		for j := range m.Colors {
			if name == "" || m.Colors[j].Name == name {
				col = &m.Colors[j]
				break
			}
		}
		s.cols = append(s.cols, col)
	}
	s.ctan = make([][][4]float32, len(s.uvs))
	if (p.needs.tangent || p.needs.normalMap) && S.Tangents != nil {
		for i, uv := range s.uvs {
			if uv == nil || !p.tangentMaps[i] {
				continue
			}
			s.ctan[i] = s.tangents(uv)
		}
	}
	s.prepareObject(p)
	return s
}

// fill sets p to the surface at barycentric coordinates bary of triangle ti. It follows how Cycles (Apache-2.0, tag v5.2.0) sets up a bake sample: src/kernel/geom/triangle.h for the geometric normal of the world-space triangle, flipped under a mirroring transform, the smooth normal interpolated from corner normals moved to world space, and the normalised object-space normal the Normal Map node builds on; src/kernel/geom/primitive.h for corner and vertex attributes, interpolated linearly with weight bary[k] for corner k. A UV map's tangents and signs are interpolated as they are, unnormalised, as the Normal Map node reads them.
func (s *surface) fill(p *point, ti int, bary [3]float32) {
	t := s.tris[ti]
	p.s, p.tri, p.bary = s, ti, bary
	mix := func(a [3]vec) vec {
		return a[0].Scale(bary[0]).Add(a[1].Scale(bary[1])).Add(a[2].Scale(bary[2]))
	}
	var obj, world [3]vec
	for k, c := range t.c {
		obj[k] = s.pos(c)
		world[k] = vec64(s.world.Point(arr64(obj[k])))
	}
	p.Pobj, p.P = mix(obj), mix(world)
	e1, e2 := world[1].Sub(world[0]), world[2].Sub(world[0])
	if s.mirrored() {
		e1, e2 = e2, e1
	}
	p.Ng = safeNormalize(e1.Cross(e2))

	m := s.Mesh
	smooth := t.face >= len(m.SharpFaces) || !m.SharpFaces[t.face]
	if smooth && len(s.Normals) == len(m.CornerVerts) {
		var nw, no [3]vec
		for k, c := range t.c {
			n := vec3(s.Normals[c])
			nw[k], no[k] = s.toWorld(xformNormal, n), safeNormalize(n)
		}
		p.N, p.Nsmooth = safeNormalize(mix(nw)), safeNormalize(mix(no))
		if isZero(p.N) {
			p.N = p.Ng
		}
		if isZero(p.Nsmooth) {
			p.Nsmooth = s.toObject(xformNormal, p.Ng)
		}
	} else {
		p.N, p.Nsmooth = p.Ng, s.toObject(xformNormal, p.Ng)
	}
	p.Nobj = s.toObject(xformNormal, p.N)
	g := p.Pobj
	if u := s.Undisplaced; u != nil {
		var a [3]vec
		for k, c := range t.c {
			a[k] = vec3(u[m.CornerVerts[c]])
		}
		g = mix(a)
	}
	p.gen = vec{X: g.X*s.texScale[0] - s.texLoc[0], Y: g.Y*s.texScale[1] - s.texLoc[1], Z: g.Z*s.texScale[2] - s.texLoc[2]}

	p.uv = resize(p.uv, len(s.uvs))
	for i, uv := range s.uvs {
		p.uv[i] = vec{}
		if uv != nil {
			p.uv[i] = mix([3]vec{vec2(uv[t.c[0]]), vec2(uv[t.c[1]]), vec2(uv[t.c[2]])})
		}
	}
	if cap(p.col) < len(s.cols) {
		p.col = make([][4]float32, len(s.cols))
	}
	p.col = p.col[:len(s.cols)]
	for i, a := range s.cols {
		p.col[i] = [4]float32{}
		if a == nil {
			continue
		}
		for k, c := range t.c {
			e := c
			if !a.Corner {
				e = int(m.CornerVerts[c])
			}
			if e >= len(a.Data) {
				continue
			}
			for j := range 4 {
				p.col[i][j] += bary[k] * a.Data[e][j]
			}
		}
	}
	p.tan = resize(p.tan, len(s.ctan))
	if cap(p.tsign) < len(s.ctan) {
		p.tsign = make([]float32, len(s.ctan))
	}
	p.tsign = p.tsign[:len(s.ctan)]
	for i, ct := range s.ctan {
		p.tan[i], p.tsign[i] = vec{}, 0
		if ct == nil {
			continue
		}
		for k := range 3 {
			c := ct[3*ti+k]
			p.tan[i] = p.tan[i].Add(vec{X: c[0], Y: c[1], Z: c[2]}.Scale(bary[k]))
			p.tsign[i] += bary[k] * c[3]
		}
	}
}

// mirrored reports whether the object's transform turns the surface inside out, which reverses the winding its geometric normal is taken from.
func (s *surface) mirrored() bool {
	w := s.world
	c0 := [3]float64{w[0], w[1], w[2]}
	c1 := [3]float64{w[4], w[5], w[6]}
	c2 := [3]float64{w[8], w[9], w[10]}
	det := c0[0]*(c1[1]*c2[2]-c1[2]*c2[1]) - c1[0]*(c0[1]*c2[2]-c0[2]*c2[1]) + c2[0]*(c0[1]*c1[2]-c0[2]*c1[1])
	return det < 0
}

// tangents returns MikkTSpace tangents of the UV map uv for the surface's triangles, three per triangle in order, from the object-space positions and corner normals. Blender's UVs run V up and Surface.Tangents takes them as glTF lays them out, V down, so V is flipped on the way in; the tangent is unchanged by the flip and the sign comes back as the Normal Map node reads it, +1 where the UVs are not mirrored. Nil when the surface gives no tangents.
func (s *surface) tangents(uv [][2]float32) [][4]float32 {
	if s.Tangents == nil {
		return nil
	}
	n := 3 * len(s.tris)
	pos, nrm, uvs := make([][3]float32, n), make([][3]float32, n), make([][2]float32, n)
	for ti, t := range s.tris {
		for k, c := range t.c {
			i := 3*ti + k
			pos[i] = s.Mesh.Positions[s.Mesh.CornerVerts[c]]
			if c < len(s.Normals) {
				nrm[i] = s.Normals[c]
			}
			uvs[i] = [2]float32{uv[c][0], 1 - uv[c][1]}
		}
	}
	out := s.Tangents(pos, nrm, uvs)
	if len(out) != n {
		return nil
	}
	return out
}

// texSpace reads the mesh's texture space, Blender's own for a mesh whose texture space is not automatic and otherwise its bounds, as Cycles' mesh_texture_space scales it into Generated coordinates.
func (s *surface) texSpace() {
	m := s.Mesh
	var loc, size [3]float32
	auto := true
	if v := m.Value; v.Valid() {
		// ME_TEXSPACE_FLAG_AUTO
		if v.Has("texspace_flag", "texflag") && v.Int("texspace_flag", "texflag")&1 == 0 {
			l, z := v.Floats("texspace_location", "loc"), v.Floats("texspace_size", "size")
			if len(l) == 3 && len(z) == 3 {
				auto = false
				for i := range 3 {
					loc[i], size[i] = float32(l[i]), float32(z[i])
				}
			}
		}
	}
	ps := m.Positions
	if s.Undisplaced != nil {
		ps = s.Undisplaced
	}
	if auto && len(ps) > 0 {
		lo, hi := ps[0], ps[0]
		for _, p := range ps {
			for i := range 3 {
				lo[i], hi[i] = min(lo[i], p[i]), max(hi[i], p[i])
			}
		}
		for i := range 3 {
			loc[i], size[i] = (lo[i]+hi[i])/2, (hi[i]-lo[i])/2
		}
	}
	for i := range 3 {
		if size[i] != 0 {
			s.texScale[i] = 0.5 / size[i]
		}
		s.texLoc[i] = loc[i]*s.texScale[i] - 0.5
	}
}

// toWorld and toObject move a vector of the kind (xformVector, xformPoint or xformNormal) between object and world space, as Cycles' object transforms do; normals come out normalised.
func (s *surface) toWorld(kind int, v vec) vec {
	if s == nil {
		return v
	}
	switch kind {
	case xformPoint:
		return vec64(s.world.Point(arr64(v)))
	case xformNormal:
		return safeNormalize(s.mulNormal(v))
	}
	return vec64(s.world.Vector(arr64(v)))
}

func (s *surface) toObject(kind int, v vec) vec {
	if s == nil {
		return v
	}
	switch kind {
	case xformPoint:
		return vec64(s.inv.Point(arr64(v)))
	case xformNormal:
		// The inverse normal transform is the transpose of world's linear part.
		w := s.world
		return safeNormalize(vec64([3]float64{
			w[0]*float64(v.X) + w[1]*float64(v.Y) + w[2]*float64(v.Z),
			w[4]*float64(v.X) + w[5]*float64(v.Y) + w[6]*float64(v.Z),
			w[8]*float64(v.X) + w[9]*float64(v.Y) + w[10]*float64(v.Z),
		}))
	}
	return vec64(s.inv.Vector(arr64(v)))
}

func (s *surface) mulNormal(v vec) vec {
	m := s.nrm
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	return vec64([3]float64{m[0]*x + m[1]*y + m[2]*z, m[3]*x + m[4]*y + m[5]*z, m[6]*x + m[7]*y + m[8]*z})
}

func resize(v []vec, n int) []vec {
	if cap(v) < n {
		return make([]vec, n)
	}
	return v[:n]
}

// differentials sets the point's texel size from how far a texel of a w by h image spans on the triangle, and the barycentric steps the bump node takes.
func (s *surface) differentials(p *point, uvs [][2]float32, w, h int) {
	t := s.tris[p.tri]
	wp := [3]vec{}
	for k, c := range t.c {
		wp[k] = vec64(s.world.Point(arr64(s.pos(c))))
	}
	e1, e2 := wp[1].Sub(wp[0]), wp[2].Sub(wp[0])
	u0, u1, u2 := uvs[t.c[0]], uvs[t.c[1]], uvs[t.c[2]]
	a, b := u1[0]-u0[0], u2[0]-u0[0]
	c, d := u1[1]-u0[1], u2[1]-u0[1]
	det := a*d - b*c
	p.dP = 0
	if det != 0 && w > 0 && h > 0 {
		// The barycentric change of one texel step in x and in y, and the world step it makes.
		dxb := [2]float32{d / det / float32(w), -c / det / float32(w)}
		dyb := [2]float32{-b / det / float32(h), a / det / float32(h)}
		dPdx := e1.Scale(dxb[0]).Add(e2.Scale(dxb[1]))
		dPdy := e1.Scale(dyb[0]).Add(e2.Scale(dyb[1]))
		// Blender's bake hands Cycles differentials of half a texel step, so their compact size, the mean of their lengths, is half the texel's: measured with the Wireframe node's pixel size, whose bands it sets.
		p.dP = 0.25 * (dPdx.Len() + dPdy.Len())
	}
	// The barycentric steps of unit moves along the two directions around Ng, by Cramer's rule in the triangle's plane.
	ax, ay := makeOrthonormals(p.Ng)
	g11, g12, g22 := e1.Dot(e1), e1.Dot(e2), e2.Dot(e2)
	gd := g11*g22 - g12*g12
	if gd == 0 {
		p.du, p.dv = [2]float32{}, [2]float32{}
		return
	}
	solve := func(dir vec) (float32, float32) {
		r1, r2 := e1.Dot(dir), e2.Dot(dir)
		return (g22*r1 - g12*r2) / gd, (g11*r2 - g12*r1) / gd
	}
	ux, vx := solve(ax)
	uy, vy := solve(ay)
	p.du, p.dv = [2]float32{ux, uy}, [2]float32{vx, vy}
}

func finite32(f float32) bool { return !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) }

// FaceTile returns the UDIM tile face f of m lies in: the tile of the centre of its corners in the render UV map (UDIMTile), 1001 when the mesh has no UV map.
func FaceTile(m *blend.Mesh, f int) int {
	if len(m.UVs) == 0 {
		return 1001
	}
	uv := m.UVs[0].Data
	a, b := m.Face(f)
	var u, v float32
	for c := a; c < b; c++ {
		u, v = u+uv[c][0], v+uv[c][1]
	}
	n := float32(max(b-a, 1))
	return UDIMTile(u/n, v/n)
}
