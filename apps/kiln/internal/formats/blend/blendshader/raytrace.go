package blendshader

import (
	"math"
)

// The Ambient Occlusion and Bevel nodes trace rays against the object's own surface, ported from Cycles' svm/ao.h and svm/bevel.h. Cycles averages random rays over a render's samples; kiln casts a fixed, evenly spread set of rays per point, which converges to the same mean.

func init() {
	register(aoNode, "ShaderNodeAmbientOcclusion")
	register(bevelNode, "ShaderNodeBevel")
}

// aoRays and bevelRays are the rays kiln casts per point, whatever the node's own sample count, which in Cycles only sets how fast the render's samples converge.
const (
	aoRays    = 256
	bevelRays = 64
)

// AO flags (custom2).
const (
	aoInside = 1
	aoLocal  = 2
)

// worldAODistance is the distance an Ambient Occlusion node of distance zero reaches: the world's AO distance, Blender's default 10, which is also what Cycles uses without a world.
const worldAODistance = 10

func aoNode(x *nc) {
	samples, flags := int(x.n.v.Int("custom1")), int(x.n.v.Int("custom2"))
	col, dist := x.get("Color"), x.get("Distance")
	nrm := x.point(srcNormal, "Normal")
	global := !x.linked("Distance") && dist.k.X == 0
	if global {
		x.approx("world", "a distance of zero reaches the world's AO distance, which is not read; Blender's default of %d is used", worldAODistance)
	}
	if flags&aoLocal == 0 {
		x.approx("scene", "only the object's own surface occludes; other objects are not traced")
	}
	x.varies()
	x.c.p.needs.mesh = true
	x.c.p.needs.rays = true
	inside := flags&aoInside != 0
	rc, ra := x.out("Color"), x.out("AO")
	x.run(func(e *ectx) {
		q := e.p
		d := e.f(dist)
		if global {
			d = worldAODistance
		}
		ao := float32(1)
		if q.s != nil && q.s.rt != nil && samples >= 1 && d > 0 {
			n := safeNormalize(e.v(nrm))
			if inside {
				n = n.Scale(-1)
			}
			ao = q.s.rt.unoccluded(q, n, d)
		}
		e.vals[ra] = vec{X: ao}
		e.vals[rc] = e.v(col).Scale(ao)
	})
}

func bevelNode(x *nc) {
	samples := int(x.n.v.Int("custom1"))
	radius := x.get("Radius")
	ref := x.point(srcNormal, "Normal")
	x.varies()
	x.c.p.needs.mesh = true
	x.c.p.needs.rays = true
	r := x.out("Normal")
	x.run(func(e *ectx) {
		q := e.p
		bn := q.N
		if q.s != nil && q.s.rt != nil && samples >= 1 {
			if rad := e.f(radius); rad > 0 {
				bn = q.s.rt.bevel(q, rad)
			}
		}
		// The node keeps what its Normal input adds to the shading normal; unlinked, that input is the shading normal.
		e.vals[r] = e.v(ref).Add(bn.Sub(q.N)).Normalize()
	})
}

// rayScene is the object's whole surface, every material slot, in world space, as the rays of a surface are traced against.
type rayScene struct {
	s    *surface
	tris []tri
	// world holds each triangle's corners in world space; self is the index in tris of each of the surface's own triangles.
	world [][3][3]float64
	self  []int32
	hits  func(o, d [3]float64, maxT float64, hit func(tri int, t float64) bool)
}

// prepareRays indexes the whole mesh for the surface's rays.
func (s *surface) prepareRays() {
	m := s.Mesh
	rt := &rayScene{s: s}
	first := make([]int32, m.Faces()+1)
	pts := make([][3]float64, 0, 8)
	for f := range m.Faces() {
		first[f] = int32(len(rt.tris))
		a, b := m.Face(f)
		if b-a < 3 {
			continue
		}
		pts = pts[:0]
		for c := a; c < b; c++ {
			pt := m.Positions[m.CornerVerts[c]]
			pts = append(pts, [3]float64{float64(pt[0]), float64(pt[1]), float64(pt[2])})
		}
		for _, t := range triangulate(pts) {
			rt.tris = append(rt.tris, tri{c: [3]int{a + t[0], a + t[1], a + t[2]}, face: f})
		}
	}
	first[m.Faces()] = int32(len(rt.tris))
	rt.world = make([][3][3]float64, len(rt.tris))
	for i, t := range rt.tris {
		for k, c := range t.c {
			rt.world[i][k] = s.world.Point(arr64(s.pos(c)))
		}
	}
	rt.self = make([]int32, len(s.tris))
	for i, t := range s.tris {
		rt.self[i] = -1
		for j := first[t.face]; j < first[t.face+1]; j++ {
			if rt.tris[j].c == t.c {
				rt.self[i] = j
				break
			}
		}
	}
	rt.hits = s.Rays(rt.world)
	s.rt = rt
}

// unoccluded is the share of rays from the point, spread over the hemisphere around n by cosine as Cycles samples a disk and lifts it, that leave without meeting the surface within dist; rays ignore the point's own triangle, as Cycles' do.
func (rt *rayScene) unoccluded(q *point, n vec, dist float32) float32 {
	t, b := makeOrthonormals(n)
	self := rt.self[q.tri]
	o := arr64(q.P)
	free := 0
	for i := range aoRays {
		u, v := spread(i, aoRays)
		dx, dy := sampleDisk(u, v)
		dz := float32(math.Sqrt(float64(max(0, 1-dx*dx-dy*dy))))
		d := t.Scale(dx).Add(b.Scale(dy)).Add(n.Scale(dz))
		hit := false
		rt.hits(o, arr64(d), float64(dist), func(tri int, at float64) bool {
			if int32(tri) == self || at <= 0 {
				return true
			}
			hit = true
			return false
		})
		if !hit {
			free++
		}
	}
	return float32(free) / aoRays
}

// spread returns point i of n in the unit square, a Hammersley set, evenly spread for any n.
func spread(i, n int) (float32, float32) {
	r := uint32(i)
	r = (r << 16) | (r >> 16)
	r = ((r & 0x55555555) << 1) | ((r & 0xAAAAAAAA) >> 1)
	r = ((r & 0x33333333) << 2) | ((r & 0xCCCCCCCC) >> 2)
	r = ((r & 0x0F0F0F0F) << 4) | ((r & 0xF0F0F0F0) >> 4)
	r = ((r & 0x00FF00FF) << 8) | ((r & 0xFF00FF00) >> 8)
	return (float32(i) + 0.5) / float32(n), float32(float64(r) / 4294967296.0)
}

// sampleDisk maps the unit square evenly onto the unit disk, by Shirley's concentric map.
func sampleDisk(u, v float32) (float32, float32) {
	a, b := 2*u-1, 2*v-1
	if a == 0 && b == 0 {
		return 0, 0
	}
	var r, phi float64
	if a*a > b*b {
		r, phi = float64(a), math.Pi/4*float64(b/a)
	} else {
		r, phi = float64(b), math.Pi/2-math.Pi/4*float64(a/b)
	}
	s, c := math.Sincos(phi)
	return float32(r * c), float32(r * s)
}

// bevelCubic is the normalised cubic falloff of Cycles' bevel, (R-r)^3 within radius R.
func bevelCubic(radius, r float32) float32 {
	if r >= radius {
		return 0
	}
	r5 := radius * radius * radius * radius * radius
	f := radius - r
	return 10 * f * f * f / (r5 * math.Pi)
}

// bevelRadius samples the cubic falloff's radius for xi by Cycles' Newton iteration, returning it and the height above the disk that reaches the sphere of the radius.
func bevelRadius(radius, xi float32) (float32, float32) {
	x := float32(0.25)
	for range 10 {
		x2 := x * x
		x3 := x2 * x
		nx := 1 - x
		f := 10*x2 - 20*x3 + 15*x2*x2 - 4*x2*x3 - xi
		fd := 20 * (x * nx) * (nx * nx)
		if math.Abs(float64(f)) < 1e-6 || fd == 0 {
			break
		}
		x = clamp01(x - f/fd)
	}
	r := x * radius
	return r, float32(math.Sqrt(float64(max(0, radius*radius-r*r))))
}

// bevel is Cycles' bevel normal at the point: rays cast through disks around it, in the planes across its geometric normal and its two tangents, gather the normals of the surface they meet, weighted by the falloff over the distance from the point and by multiple importance over the three axes.
func (rt *rayScene) bevel(q *point, radius float32) vec {
	ng := q.Ng
	ta, tb := makeOrthonormals(ng)
	var sum vec
	for i := range bevelRays {
		u, v := spread(i, bevelRays)
		dn, dt, db := ng, ta, tb
		var pn, pt, pb float32
		switch {
		case u < 0.5:
			pn, pt, pb = 0.5, 0.25, 0.25
			u *= 2
		case u < 0.75:
			dn, dt = ta, ng
			pn, pt, pb = 0.25, 0.5, 0.25
			u = (u - 0.5) * 4
		default:
			dn, db = tb, ng
			pn, pt, pb = 0.25, 0.25, 0.5
			u = (u - 0.75) * 4
		}
		phi := 2 * math.Pi * float64(u)
		r, h := bevelRadius(radius, v)
		s, c := math.Sincos(phi)
		diskP := dt.Scale(r * float32(c)).Add(db.Scale(r * float32(s)))
		o := q.P.Add(dn.Scale(h)).Add(diskP)
		d := dn.Scale(-1)
		diskPDF := bevelCubic(radius, r)
		if diskPDF == 0 {
			continue
		}
		rt.hits(arr64(o), arr64(d), float64(2*h), func(ti int, at float64) bool {
			hp := o.Add(d.Scale(float32(at)))
			hn, sn := rt.normalsAt(ti, hp)
			pdfN := pn * float32(math.Abs(float64(dn.Dot(hn))))
			pdfT := pt * float32(math.Abs(float64(dt.Dot(hn))))
			pdfB := pb * float32(math.Abs(float64(db.Dot(hn))))
			den := pdfN*pdfN + pdfT*pdfT + pdfB*pdfB
			if den == 0 {
				return true
			}
			w := pdfN / den
			w *= bevelCubic(radius, hp.Sub(q.P).Len()) / diskPDF
			sum = sum.Add(sn.Scale(w))
			return true
		})
	}
	n := safeNormalize(sum)
	if isZero(n) || !finite(n) {
		return q.N
	}
	return n
}

// normalsAt returns the world geometric normal of triangle ti and its shading normal at world point p on it, interpolated from the corner normals.
func (rt *rayScene) normalsAt(ti int, p vec) (vec, vec) {
	s := rt.s
	w := rt.world[ti]
	a, b, c := vec64(w[0]), vec64(w[1]), vec64(w[2])
	t := rt.tris[ti]
	p0, p1, p2 := s.pos(t.c[0]), s.pos(t.c[1]), s.pos(t.c[2])
	ng := safeNormalize(s.mulNormal(safeNormalize(p1.Sub(p0).Cross(p2.Sub(p0)))))
	// Barycentric coordinates of p in the world triangle.
	e1, e2, ep := b.Sub(a), c.Sub(a), p.Sub(a)
	d11, d12, d22 := e1.Dot(e1), e1.Dot(e2), e2.Dot(e2)
	dp1, dp2 := ep.Dot(e1), ep.Dot(e2)
	det := d11*d22 - d12*d12
	if det == 0 || len(s.Normals) == 0 {
		return ng, ng
	}
	bv := (d22*dp1 - d12*dp2) / det
	bw := (d11*dp2 - d12*dp1) / det
	bu := 1 - bv - bw
	var n vec
	for k, wt := range [3]float32{bu, bv, bw} {
		if c := t.c[k]; c < len(s.Normals) {
			n = n.Add(vec3(s.Normals[c]).Scale(wt))
		}
	}
	if isZero(n) {
		return ng, ng
	}
	return ng, safeNormalize(s.mulNormal(n))
}
