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
	// Tangents returns MikkTSpace tangents for triangles given as consecutive corners, one per corner, in glTF's convention: xyz the tangent, w the sign that turns cross(normal, tangent) toward decreasing V of UVs laid out as glTF reads an image. Nil leaves normal maps in tangent space unperturbed.
	Tangents func(positions, normals [][3]float32, uvs [][2]float32) [][4]float32
}

// point is what the shader reads of the surface at one texel: positions and normals in world and object space, the mesh's texture space coordinate, the UV maps and colour attributes the program names, and MikkTSpace tangents of its UV maps.
type point struct {
	s *surface
	// P and N are the world position and shading normal, Ng the geometric normal; Pobj and Nobj are P and N in object space.
	P, N, Ng   vec
	Pobj, Nobj vec
	// Nsmooth is the interpolated, unnormalised object-space normal a tangent-space normal map is built on.
	Nsmooth vec
	gen     vec
	uv      []vec
	col     [][4]float32
	tan     []vec
	tsign   []float32
	// dP is the size of a texel on the surface, the compact differential of Cycles' bake.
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

// prepare triangulates the slot's faces as Blender does and reads the layers p names.
func prepare(S *Surface, p *program) *surface {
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
		if slot != S.Slot {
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
	if p.needs.tangent && S.Tangents != nil {
		for i, uv := range s.uvs {
			if uv == nil || !p.tangentMaps[i] {
				continue
			}
			s.ctan[i] = s.tangents(uv)
		}
	}
	return s
}

// tangents runs MikkTSpace over the triangles with the UV map uv, returning tangents per triangle corner in Blender's convention: the sign turns cross(normal, tangent) toward increasing V.
func (s *surface) tangents(uv [][2]float32) [][4]float32 {
	n := len(s.tris) * 3
	pos, nrm, uvs := make([][3]float32, n), make([][3]float32, n), make([][2]float32, n)
	for i, t := range s.tris {
		for k, c := range t.c {
			pos[i*3+k] = s.Mesh.Positions[s.Mesh.CornerVerts[c]]
			if c < len(s.Normals) {
				nrm[i*3+k] = s.Normals[c]
			}
			// glTF reads V down; the tangents' sign in that convention is MikkTSpace's sign on Blender's V-up UVs.
			uvs[i*3+k] = [2]float32{uv[c][0], 1 - uv[c][1]}
		}
	}
	return s.Tangents(pos, nrm, uvs)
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
	if auto && len(m.Positions) > 0 {
		lo, hi := m.Positions[0], m.Positions[0]
		for _, p := range m.Positions {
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

// fill sets p to the point at barycentric b of triangle ti.
func (s *surface) fill(p *point, ti int, b [3]float32) {
	t := s.tris[ti]
	p.s, p.tri, p.bary = s, ti, b
	var pobj, nsm vec
	for k, c := range t.c {
		pobj = pobj.Add(s.pos(c).Scale(b[k]))
		if c < len(s.Normals) {
			nsm = nsm.Add(vec3(s.Normals[c]).Scale(b[k]))
		}
	}
	p0, p1, p2 := s.pos(t.c[0]), s.pos(t.c[1]), s.pos(t.c[2])
	ngObj := safeNormalize(p1.Sub(p0).Cross(p2.Sub(p0)))
	if isZero(nsm) {
		nsm = ngObj
	}
	p.Pobj, p.Nsmooth = pobj, nsm
	p.P = vec64(s.world.Point(arr64(pobj)))
	p.Ng = safeNormalize(s.mulNormal(ngObj))
	p.N = safeNormalize(s.mulNormal(nsm))
	p.Nobj = s.toObject(xformNormal, p.N)
	p.gen = vec{X: pobj.X*s.texScale[0] - s.texLoc[0], Y: pobj.Y*s.texScale[1] - s.texLoc[1], Z: pobj.Z*s.texScale[2] - s.texLoc[2]}
	p.uv = resize(p.uv, len(s.uvs))
	for i, uv := range s.uvs {
		var v vec
		if uv != nil {
			for k, c := range t.c {
				v = v.Add(vec2(uv[c]).Scale(b[k]))
			}
		}
		p.uv[i] = v
	}
	if cap(p.col) < len(s.cols) {
		p.col = make([][4]float32, len(s.cols))
	}
	p.col = p.col[:len(s.cols)]
	for i, col := range s.cols {
		var v [4]float32
		if col != nil {
			for k, c := range t.c {
				e := c
				if !col.Corner {
					e = int(s.Mesh.CornerVerts[c])
				}
				d := col.Data[e]
				for j := range v {
					v[j] += d[j] * b[k]
				}
			}
		}
		p.col[i] = v
	}
	p.tan, p.tsign = resize(p.tan, len(s.ctan)), p.tsign[:0]
	for i, ct := range s.ctan {
		var tv vec
		var sign float32
		if ct != nil {
			for k := range 3 {
				g := ct[ti*3+k]
				tv = tv.Add(vec{X: g[0], Y: g[1], Z: g[2]}.Scale(b[k]))
				sign += g[3] * b[k]
			}
		}
		p.tan[i] = tv
		if sign < 0 {
			p.tsign = append(p.tsign, -1)
		} else {
			p.tsign = append(p.tsign, 1)
		}
	}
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
		p.dP = 0.5 * (dPdx.Len() + dPdy.Len())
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
