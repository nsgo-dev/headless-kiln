package blendconstraint

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Shrinkwrap constraint fields, as the Python API sets them in the saved file.
const (
	shrinkSurface = 0
	shrinkProject = 1
	shrinkVertex  = 2

	wrapOnSurface      = 0
	wrapInside         = 1
	wrapOutside        = 2
	wrapOutsideSurface = 3
	wrapAbove          = 4

	shrinkTrackNormal = 4

	// Projection flags (bShrinkwrapConstraint.flag).
	projectOpposite   = 1
	projectInvertCull = 2
	projectCullFront  = 8
	projectCullBack   = 16
)

// shrinkwrap moves its owner's location onto the target mesh: to its nearest vertex or nearest surface point in the target's own space, or to where a ray cast along the projection axis meets it, then keeps the constraint's distance off it by its wrap mode: a nearest point along the face normal (the blended vertex normals of a smooth face, which approximates Blender's) or the line to the owner, a projection back along the ray in world space, in the projection space's units. Above Surface keeps it along the vertex normals blended across the face, which Blender 5.2 takes as the surface's normal on a flat face too; a projection above the surface is approximated. Align to Normal turns the track axis onto that normal, except for the nearest vertex, which Blender leaves turned as it is.
func shrinkwrap(x *solveCtx) (blend.Mat4, bool) {
	d := x.c.Data
	t := x.c.Targets[0].Object
	if t == nil || t.Mesh == nil || len(t.Mesh.Positions) == 0 {
		return x.own, false
	}
	m := t.Mesh
	tw := x.tarWorld[0]
	// The search runs in the target's own space, where its mesh is.
	pts := make([]vec3, len(m.Positions))
	for i, p := range m.Positions {
		pts[i] = vec3{float64(p[0]), float64(p[1]), float64(p[2])}
	}
	w := x.world
	p := transformPoint(invert(tw), translation(w))
	var hit, normal, surface vec3
	dist := d.Float("dist")
	// The surface's normal, which Align to Normal turns to, is the vertex normals blended across the face, flat or smooth.
	var vn []vec3
	vertexNormal := func() []vec3 {
		if vn == nil {
			vn = vertexNormals(m, pts)
		}
		return vn
	}
	switch d.Int("shrinkType") {
	case shrinkVertex:
		best, bi := math.Inf(1), 0
		for i, q := range pts {
			if l := q.sub(p).length(); l < best {
				best, hit, bi = l, q, i
			}
		}
		normal = p.sub(hit).normalized()
		_ = bi
	case shrinkSurface:
		best := math.Inf(1)
		for f := 0; f+1 < len(m.FaceOffsets); f++ {
			corners := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
			for k := 1; k+1 < len(corners); k++ {
				a, b, c := pts[corners[0]], pts[corners[k]], pts[corners[k+1]]
				q := closestOnTriangle(p, a, b, c)
				if l := q.sub(p).length(); l < best {
					best, hit = l, q
					normal = b.sub(a).cross(c.sub(a)).normalized()
					u, v, w := barycentric(q, a, b, c)
					vn := vertexNormal()
					surface = vn[corners[0]].scale(u).add(vn[corners[k]].scale(v)).add(vn[corners[k+1]].scale(w)).normalized()
					if smooth(m, f) {
						normal = surface
					}
				}
			}
		}
		if math.IsInf(best, 1) {
			return x.own, false
		}
	case shrinkProject:
		var ok bool
		var scale float64
		hit, normal, surface, scale, ok = x.project(m, pts, p, invert(tw))
		if !ok {
			return x.own, false
		}
		if d.Int("shrinkMode") != wrapAbove {
			// A projection keeps its distance back along the ray in world space, in the projection space's units; above the surface it keeps it along the surface normal in the target's space.
			p, hit = translation(w), transformPoint(tw, hit)
			normal = to3(tw).apply(normal).normalized()
			tw = identity()
			dist *= scale
		}
	default:
		return x.own, false
	}
	side := p.sub(hit).dot(normal)
	out := p
	switch d.Int("shrinkMode") {
	case wrapInside:
		if side > -dist {
			out = hit.sub(normal.scale(dist))
		}
	case wrapOutside:
		if side < dist {
			out = hit.add(normal.scale(dist))
		}
	case wrapOutsideSurface:
		out = hit.add(normal.scale(dist))
	case wrapAbove:
		n := normal
		if d.Int("shrinkType") == shrinkSurface {
			n = surface
		}
		out = hit.add(n.scale(dist))
	default:
		dir := p.sub(hit)
		if l := dir.length(); l > 1e-12 {
			out = hit.add(dir.scale(dist / l))
		} else {
			out = hit
		}
	}
	out = transformPoint(tw, out)
	normal = inverse3(to3(tw)).transpose().apply(normal).normalized()
	trackNormal := to3(invert(x.tarWorld[0])).transpose().apply(surface).normalized()
	res := w
	setTranslation(&res, out)
	if d.Int("flag")&shrinkTrackNormal != 0 && surface.length() > 0 {
		// The track axis turns by the shortest rotation onto the normal as Blender 5.2 carries it through the owner's axes: into them by the transpose of the owner's matrix, scale and all, and back out by the matrix.
		axis := trackAxis(d.Int("trackAxis"))
		r := to3(res)
		to := r.apply(r.transpose().apply(trackNormal)).normalized()
		res = fromMat3(rotationBetween(r.apply(axis).normalized(), to).mul(r), out)
	}
	return invert(x.space).Mul(res), true
}

// project casts a ray from p, in the target's space whose inverse world matrix is twi, along the constraint's projection axis in its projection space, and its opposite with Project Opposite, to the nearest face it meets within the projection limit (none for 0): the hit, and the direction the wrap modes keep their distance along, back toward where the ray came from, or the surface's normal for Above Surface. A nearest face the cull setting culls is no hit; Invert Cull swaps front and back for the opposite ray.
func (x *solveCtx) project(m *blend.Mesh, pts []vec3, p vec3, twi blend.Mat4) (vec3, vec3, vec3, float64, bool) {
	d := x.c.Data
	space := to3(x.sv.spaceMat(x.owner, int(d.Int("projAxisSpace")), x.c))
	if d.Int("projAxisSpace") == spaceLocal {
		// The owner's own axes, scale included.
		space = to3(x.world)
	}
	axis := space.apply(trackAxis(d.Int("projAxis")))
	scale := axis.length()
	dir := to3(twi).apply(axis).normalized()
	if dir.length() == 0 {
		return vec3{}, vec3{}, vec3{}, 0, false
	}
	flag := d.Int("flag")
	cullFront, cullBack := flag&projectCullFront != 0, flag&projectCullBack != 0
	type ray struct {
		dir         vec3
		front, back bool
	}
	rays := []ray{{dir, cullFront, cullBack}}
	if flag&projectOpposite != 0 {
		r := ray{dir.scale(-1), cullFront, cullBack}
		if flag&projectInvertCull != 0 {
			r.front, r.back = cullBack, cullFront
		}
		rays = append(rays, r)
	}
	tw := invert(twi)
	pw := transformPoint(tw, p)
	limit := d.Float("projLimit")
	best := math.Inf(1)
	var hit, normal, surface vec3
	found := false
	for _, r := range rays {
		q, fn, sn, ok := raycast(m, pts, p, r.dir)
		if !ok {
			continue
		}
		facing := r.dir.dot(fn) < 0
		if (facing && r.front) || (!facing && r.back) {
			continue
		}
		l := transformPoint(tw, q).sub(pw).length()
		if (limit > 0 && l > limit) || l >= best {
			continue
		}
		best, hit, found, surface = l, q, true, sn
		normal = r.dir.scale(-1)
		if d.Int("shrinkMode") == wrapAbove {
			normal = sn
		}
	}
	return hit, normal, surface, scale, found
}

// raycast is the nearest point where the ray from p along dir meets a face of m, whose positions are pts, that face's normal, and the vertex normals blended across the face there, which Blender 5.2 takes as the surface's normal even on a flat face.
func raycast(m *blend.Mesh, pts []vec3, p, dir vec3) (vec3, vec3, vec3, bool) {
	best := math.Inf(1)
	var normal, surface vec3
	var vn []vec3
	for f := 0; f+1 < len(m.FaceOffsets); f++ {
		cs := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		for k := 1; k+1 < len(cs); k++ {
			a, b, c := pts[cs[0]], pts[cs[k]], pts[cs[k+1]]
			e1, e2 := b.sub(a), c.sub(a)
			h := dir.cross(e2)
			det := e1.dot(h)
			if math.Abs(det) < 1e-12 {
				continue
			}
			s := p.sub(a)
			u := s.dot(h) / det
			if u < 0 || u > 1 {
				continue
			}
			qv := s.cross(e1)
			v := dir.dot(qv) / det
			if v < 0 || u+v > 1 {
				continue
			}
			if t := e2.dot(qv) / det; t > 0 && t < best {
				best, normal = t, e1.cross(e2).normalized()
				if vn == nil {
					vn = vertexNormals(m, pts)
				}
				surface = vn[cs[0]].scale(1 - u - v).add(vn[cs[k]].scale(u)).add(vn[cs[k+1]].scale(v)).normalized()
			}
		}
	}
	if math.IsInf(best, 1) {
		return vec3{}, vec3{}, vec3{}, false
	}
	return p.add(dir.scale(best)), normal, surface, true
}

// closestOnTriangle is the point of triangle abc nearest p.
func closestOnTriangle(p, a, b, c vec3) vec3 {
	ab, ac, ap := b.sub(a), c.sub(a), p.sub(a)
	d1, d2 := ab.dot(ap), ac.dot(ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := p.sub(b)
	d3, d4 := ab.dot(bp), ac.dot(bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		return a.add(ab.scale(d1 / (d1 - d3)))
	}
	cp := p.sub(c)
	d5, d6 := ab.dot(cp), ac.dot(cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		return a.add(ac.scale(d2 / (d2 - d6)))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return b.add(c.sub(b).scale((d4 - d3) / ((d4 - d3) + (d5 - d6))))
	}
	den := 1 / (va + vb + vc)
	return a.add(ab.scale(vb * den)).add(ac.scale(vc * den))
}

// smooth reports whether face f of m is shaded smooth, which gives the surface its vertex normals blended across the face.
func smooth(m *blend.Mesh, f int) bool {
	return f >= len(m.SharpFaces) || !m.SharpFaces[f]
}

// vertexNormals are the normals of m's vertices at pts: each face's normal, weighted by the face's angle at the vertex, summed and normalized.
func vertexNormals(m *blend.Mesh, pts []vec3) []vec3 {
	vn := make([]vec3, len(pts))
	for f := 0; f+1 < len(m.FaceOffsets); f++ {
		cs := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		n := len(cs)
		var fn vec3
		for k := range n {
			fn = fn.add(pts[cs[k]].cross(pts[cs[(k+1)%n]]))
		}
		fn = fn.normalized()
		for k := range n {
			e1 := pts[cs[(k+1)%n]].sub(pts[cs[k]]).normalized()
			e2 := pts[cs[(k+n-1)%n]].sub(pts[cs[k]]).normalized()
			ang := math.Acos(math.Max(-1, math.Min(1, e1.dot(e2))))
			vn[cs[k]] = vn[cs[k]].add(fn.scale(ang))
		}
	}
	for i := range vn {
		vn[i] = vn[i].normalized()
	}
	return vn
}

// barycentric is the weights of a, b and c that make q, a point in triangle abc.
func barycentric(q, a, b, c vec3) (float64, float64, float64) {
	v0, v1, v2 := b.sub(a), c.sub(a), q.sub(a)
	d00, d01, d11 := v0.dot(v0), v0.dot(v1), v1.dot(v1)
	d20, d21 := v2.dot(v0), v2.dot(v1)
	den := d00*d11 - d01*d01
	if den == 0 {
		return 1, 0, 0
	}
	v := (d11*d20 - d01*d21) / den
	w := (d00*d21 - d01*d20) / den
	return 1 - v - w, v, w
}
