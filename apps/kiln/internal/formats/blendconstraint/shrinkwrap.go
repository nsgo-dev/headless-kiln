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
)

// shrinkwrap moves its owner's location onto the target mesh in world space: to its nearest vertex or nearest surface point, kept the constraint's distance off it by its wrap mode, all in the target's own space as Blender searches it (along the face normal, or the blended vertex normals of a smooth face, which approximates Blender's), and with Align to Normal turns the track axis to the surface normal by the shortest rotation, which approximates Blender's. Projection is not evaluated; Read reports both.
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
	var hit, normal vec3
	switch d.Int("shrinkType") {
	case shrinkVertex:
		best := math.Inf(1)
		for _, q := range pts {
			if l := q.sub(p).length(); l < best {
				best, hit = l, q
			}
		}
		normal = p.sub(hit).normalized()
	case shrinkSurface:
		best := math.Inf(1)
		var vn []vec3
		for f := 0; f+1 < len(m.FaceOffsets); f++ {
			corners := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
			for k := 1; k+1 < len(corners); k++ {
				a, b, c := pts[corners[0]], pts[corners[k]], pts[corners[k+1]]
				q := closestOnTriangle(p, a, b, c)
				if l := q.sub(p).length(); l < best {
					best, hit = l, q
					normal = b.sub(a).cross(c.sub(a)).normalized()
					if smooth(m, f) {
						if vn == nil {
							vn = vertexNormals(m, pts)
						}
						u, v, w := barycentric(q, a, b, c)
						normal = vn[corners[0]].scale(u).add(vn[corners[k]].scale(v)).add(vn[corners[k+1]].scale(w)).normalized()
					}
				}
			}
		}
		if math.IsInf(best, 1) {
			return x.own, false
		}
	default:
		return x.own, false
	}
	dist := d.Float("dist")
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
	case wrapOutsideSurface, wrapAbove:
		out = hit.add(normal.scale(dist))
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
	res := w
	setTranslation(&res, out)
	if d.Int("flag")&shrinkTrackNormal != 0 {
		axis := trackAxis(d.Int("trackAxis"))
		r := to3(res)
		cur := r.apply(axis).normalized()
		turn := rotationBetween(cur, normal)
		res = fromMat3(turn.mul(r), out)
	}
	return invert(x.space).Mul(res), true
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
