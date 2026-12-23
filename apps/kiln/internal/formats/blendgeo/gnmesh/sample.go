package gnmesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The sampling nodes: Geometry Proximity, Sample Nearest, Sample Nearest Surface, Raycast and Sample UV Surface. Each reads a target geometry and is a field on the geometry it is evaluated on, whose positions or UVs it looks up in the target. Among equally near elements the one of lowest index wins, where Blender's choice depends on its search tree.

// surface is a mesh's tessellation, ready for closest-point and ray queries.
type surface struct {
	m    *gn.Mesh
	ps   [][3]float64
	tris []tri
}

func newSurface(m *gn.Mesh) *surface {
	ps := positions(m)
	return &surface{m: m, ps: ps, tris: tessellate(m, ps)}
}

// corners returns triangle t's corner positions.
func (s *surface) corners(t tri) (a, b, c [3]float64) {
	return s.ps[s.m.CornerVerts[t.c[0]]], s.ps[s.m.CornerVerts[t.c[1]]], s.ps[s.m.CornerVerts[t.c[2]]]
}

// closestOnTriangle returns the point of triangle abc closest to p.
func closestOnTriangle(p, a, b, c [3]float64) [3]float64 {
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		return add(a, scale(ab, d1/(d1-d3)))
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		return add(a, scale(ac, d2/(d2-d6)))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return add(b, scale(sub(c, b), (d4-d3)/((d4-d3)+(d5-d6))))
	}
	den := 1 / (va + vb + vc)
	return add(a, add(scale(ab, vb*den), scale(ac, vc*den)))
}

// barycentric returns the weights of a, b and c that make point p, which lies in their plane.
func barycentric(p, a, b, c [3]float64) [3]float64 {
	v0, v1, v2 := sub(b, a), sub(c, a), sub(p, a)
	d00, d01, d11, d20, d21 := dot(v0, v0), dot(v0, v1), dot(v1, v1), dot(v2, v0), dot(v2, v1)
	den := d00*d11 - d01*d01
	if den == 0 {
		return [3]float64{1, 0, 0}
	}
	v := (d11*d20 - d01*d21) / den
	w := (d00*d21 - d01*d20) / den
	return [3]float64{1 - v - w, v, w}
}

// closestOnSegment returns the point of segment ab closest to p.
func closestOnSegment(p, a, b [3]float64) [3]float64 {
	ab := sub(b, a)
	l := dot(ab, ab)
	if l == 0 {
		return a
	}
	t := math.Max(0, math.Min(1, dot(sub(p, a), ab)/l))
	return add(a, scale(ab, t))
}

// nearestTri returns the index of the triangle of s closest to p, among those whose face keep allows, the closest point on it and its distance; -1 when there is none.
func (s *surface) nearestTri(p [3]float64, keep func(f int32) bool) (int, [3]float64, float64) {
	best, bq, bd := -1, [3]float64{}, math.Inf(1)
	for k, t := range s.tris {
		if keep != nil && !keep(t.f) {
			continue
		}
		a, b, c := s.corners(t)
		q := closestOnTriangle(p, a, b, c)
		if d := dist(p, q); d < bd {
			best, bq, bd = k, q, d
		}
	}
	return best, bq, bd
}

// mixCorners returns the values vals holds on triangle t's corners mixed by weights w, as an element of an array of type ty.
func mixCorners(vals *gn.Array, t tri, w [3]float64, out *gn.Array, i int) {
	var acc []float64
	for k := range 3 {
		v := numeric(vals, int(t.c[k]))
		if acc == nil {
			acc = make([]float64, len(v))
		}
		for j := range v {
			acc[j] += w[k] * v[j]
		}
	}
	setNumeric(out, i, acc)
}

func scale(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

func vec(a *gn.Array, i int) [3]float64 {
	v := a.Vec(i)
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func toVec(p [3]float64) gn.Vec3 {
	return gn.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

// sampler is a field node whose outputs one lookup per element computes together: fn fills each output's array for the n elements of context c.
func sampler(x *gn.Exec, outs map[string]gn.Type, fn func(c *gn.Context, res map[string]*gn.Array) error) {
	for key, t := range outs {
		x.SetField(key, gn.FromInput(t, input{t: t, fn: func(c *gn.Context) (*gn.Array, error) {
			res := map[string]*gn.Array{}
			for k, tk := range outs {
				res[k] = gn.NewArray(tk, c.N)
			}
			if err := fn(c, res); err != nil {
				return nil, err
			}
			return res[key], nil
		}}))
	}
}

// evalEach evaluates fields fs on every element of context c.
func evalEach(c *gn.Context, fs ...*gn.Field) ([]*gn.Array, error) {
	out := make([]*gn.Array, len(fs))
	for k, f := range fs {
		a, err := c.EvalFull(f)
		if err != nil {
			return nil, err
		}
		out[k] = a
	}
	return out, nil
}

// proximity gives the closest point of the target's points, edges or faces with the sample's group, its distance, and whether there was one.
func proximity(x *gn.Exec) error {
	g, err := x.Geometry("Target")
	if err != nil {
		return err
	}
	fs, err := fields(x, []string{"Group ID", "Source Position", "Sample Group ID"}, []gn.Type{gn.TInt, gn.TVector, gn.TInt})
	if err != nil {
		return err
	}
	mode := x.Storage().Int("target_element")
	// Each candidate is a point, a segment or a triangle, with its group.
	type cand struct {
		pts   [3][3]float64
		n     int
		group int32
	}
	var cands []cand
	if m := g.Mesh; m != nil && m.Verts() > 0 {
		ps := positions(m)
		switch mode {
		case 0:
			gid, err := gn.NewContext(m, gn.Point).EvalFull(fs[0])
			if err != nil {
				return err
			}
			for v, p := range ps {
				cands = append(cands, cand{pts: [3][3]float64{p}, n: 1, group: gid.Int(v)})
			}
		case 1:
			gid, err := gn.NewContext(m, gn.Edge).EvalFull(fs[0])
			if err != nil {
				return err
			}
			for e, ev := range m.Edges {
				cands = append(cands, cand{pts: [3][3]float64{ps[ev[0]], ps[ev[1]]}, n: 2, group: gid.Int(e)})
			}
		default:
			gid, err := gn.NewContext(m, gn.Face).EvalFull(fs[0])
			if err != nil {
				return err
			}
			s := &surface{m: m, ps: ps, tris: tessellate(m, ps)}
			for _, t := range s.tris {
				a, b, c := s.corners(t)
				cands = append(cands, cand{pts: [3][3]float64{a, b, c}, n: 3, group: gid.Int(int(t.f))})
			}
		}
	}
	if p := g.Points; p != nil && mode == 0 && p.Size(gn.Point) > 0 {
		gid, err := gn.NewContext(p, gn.Point).EvalFull(fs[0])
		if err != nil {
			return err
		}
		pos, _, err := gn.Read(p, "position", gn.Point)
		if err != nil {
			return err
		}
		for i := range p.Size(gn.Point) {
			cands = append(cands, cand{pts: [3][3]float64{vec(pos, i)}, n: 1, group: gid.Int(i)})
		}
	}
	sampler(x, map[string]gn.Type{"Position": gn.TVector, "Distance": gn.TFloat, "Is Valid": gn.TBool}, func(c *gn.Context, res map[string]*gn.Array) error {
		vs, err := evalEach(c, fs[1], fs[2])
		if err != nil {
			return err
		}
		for i := range c.N {
			p, group := vec(vs[0], i), vs[1].Int(i)
			found, bq, bd := false, [3]float64{}, math.Inf(1)
			for _, k := range cands {
				if k.group != group {
					continue
				}
				var q [3]float64
				switch k.n {
				case 1:
					q = k.pts[0]
				case 2:
					q = closestOnSegment(p, k.pts[0], k.pts[1])
				default:
					q = closestOnTriangle(p, k.pts[0], k.pts[1], k.pts[2])
				}
				if d := dist(p, q); d < bd {
					found, bq, bd = true, q, d
				}
			}
			if found {
				res["Position"].SetVec(i, toVec(bq))
				res["Distance"].SetFloat(i, float32(bd))
				res["Is Valid"].SetBool(i, true)
			}
		}
		return nil
	})
	return nil
}

// sampleNearest gives the index of the element of the node's domain of the geometry nearest each sample position: the nearest point, edge or face, or the corner of the nearest face whose vertex is nearest.
func sampleNearest(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	pos, err := x.Field("Sample Position", gn.TVector)
	if err != nil {
		return err
	}
	d := gn.Domain(x.Prop("custom2"))
	var pts [][3]float64
	var s *surface
	m := g.Mesh
	switch {
	case m != nil && m.Size(d) > 0:
		if d == gn.Point {
			pts = positions(m)
		} else {
			s = newSurface(m)
		}
	case d == gn.Point && g.Points != nil && g.Points.Size(gn.Point) > 0:
		p, _, err := gn.Read(g.Points, "position", gn.Point)
		if err != nil {
			return err
		}
		for i := range g.Points.Size(gn.Point) {
			pts = append(pts, vec(p, i))
		}
	}
	sampler(x, map[string]gn.Type{"Index": gn.TInt}, func(c *gn.Context, res map[string]*gn.Array) error {
		vs, err := evalEach(c, pos)
		if err != nil {
			return err
		}
		out := res["Index"]
		for i := range c.N {
			p := vec(vs[0], i)
			best, bd := 0, math.Inf(1)
			switch {
			case pts != nil:
				for k, q := range pts {
					if dd := dist(p, q); dd < bd {
						best, bd = k, dd
					}
				}
			case s != nil && d == gn.Edge:
				for e, ev := range s.m.Edges {
					if dd := dist(p, closestOnSegment(p, s.ps[ev[0]], s.ps[ev[1]])); dd < bd {
						best, bd = e, dd
					}
				}
			case s != nil:
				k, _, _ := s.nearestTri(p, nil)
				if k < 0 {
					break
				}
				f := s.tris[k].f
				best = int(f)
				if d == gn.Corner {
					for cn := s.m.FaceOffsets[f]; cn < s.m.FaceOffsets[f+1]; cn++ {
						if dd := dist(p, s.ps[s.m.CornerVerts[cn]]); dd < bd {
							best, bd = int(cn), dd
						}
					}
				}
			}
			out.SetInt(i, int32(best))
		}
		return nil
	})
	return nil
}

// sampleNearestSurface gives Value, evaluated on the mesh's corners, at the point of the mesh's surface with the sample's group nearest each sample position, mixed across its triangle; Is Valid is false where no face has the sample's group.
func sampleNearestSurface(x *gn.Exec) error {
	g, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	t := x.Node.Out("Value").Type
	value, err := x.Field("Value", t)
	if err != nil {
		return err
	}
	fs, err := fields(x, []string{"Group ID", "Sample Position", "Sample Group ID"}, []gn.Type{gn.TInt, gn.TVector, gn.TInt})
	if err != nil {
		return err
	}
	var s *surface
	var vals, gid *gn.Array
	if m := g.Mesh; m != nil && m.Faces() > 0 {
		s = newSurface(m)
		if vals, err = gn.NewContext(m, gn.Corner).EvalFull(value); err != nil {
			return err
		}
		if gid, err = gn.NewContext(m, gn.Face).EvalFull(fs[0]); err != nil {
			return err
		}
	}
	sampler(x, map[string]gn.Type{"Value": t, "Is Valid": gn.TBool}, func(c *gn.Context, res map[string]*gn.Array) error {
		if s == nil {
			return nil
		}
		vs, err := evalEach(c, fs[1], fs[2])
		if err != nil {
			return err
		}
		for i := range c.N {
			group := vs[1].Int(i)
			k, q, _ := s.nearestTri(vec(vs[0], i), func(f int32) bool { return gid.Int(int(f)) == group })
			if k < 0 {
				continue
			}
			tr := s.tris[k]
			a, b, cc := s.corners(tr)
			mixCorners(vals, tr, barycentric(q, a, b, cc), res["Value"], i)
			res["Is Valid"].SetBool(i, true)
		}
		return nil
	})
	return nil
}

// raycast casts a ray from each source position along Ray Direction, as far as Ray Length, at the target mesh's surface, giving whether it hits, where, the hit triangle's normal, how far along, and Attribute, evaluated on the mesh's corners, there: mixed across the triangle, or with the Nearest interpolation that of its corner nearest the hit. A miss gives zeros and the ray's length.
func raycast(x *gn.Exec) error {
	g, err := x.Geometry("Target Geometry")
	if err != nil {
		return err
	}
	t := x.Node.Out("Attribute").Type
	attr, err := x.Field("Attribute", t)
	if err != nil {
		return err
	}
	interp, err := x.Single("Interpolation", gn.TMenu)
	if err != nil {
		return err
	}
	nearest := interp.Int(0) == 1
	fs, err := fields(x, []string{"Source Position", "Ray Direction", "Ray Length"}, []gn.Type{gn.TVector, gn.TVector, gn.TFloat})
	if err != nil {
		return err
	}
	var s *surface
	var vals *gn.Array
	if m := g.Mesh; m != nil && m.Faces() > 0 {
		s = newSurface(m)
		if vals, err = gn.NewContext(m, gn.Corner).EvalFull(attr); err != nil {
			return err
		}
	}
	outs := map[string]gn.Type{"Is Hit": gn.TBool, "Hit Position": gn.TVector, "Hit Normal": gn.TVector, "Hit Distance": gn.TFloat, "Attribute": t}
	sampler(x, outs, func(c *gn.Context, res map[string]*gn.Array) error {
		vs, err := evalEach(c, fs...)
		if err != nil {
			return err
		}
		for i := range c.N {
			length := float64(vs[2].Float(i))
			res["Hit Distance"].SetFloat(i, float32(length))
			if s == nil {
				continue
			}
			o, dir := vec(vs[0], i), unit(vec(vs[1], i))
			best, bt := -1, math.Inf(1)
			for k, tr := range s.tris {
				a, b, cc := s.corners(tr)
				if hit, ok := rayTriangle(o, dir, a, b, cc); ok && hit <= length && hit < bt {
					best, bt = k, hit
				}
			}
			if best < 0 {
				continue
			}
			tr := s.tris[best]
			a, b, cc := s.corners(tr)
			q := add(o, scale(dir, bt))
			res["Is Hit"].SetBool(i, true)
			res["Hit Position"].SetVec(i, toVec(q))
			res["Hit Normal"].SetVec(i, toVec(unit(crossv(sub(b, a), sub(cc, a)))))
			res["Hit Distance"].SetFloat(i, float32(bt))
			w := barycentric(q, a, b, cc)
			if nearest {
				k := 0
				for j, p := range [3][3]float64{a, b, cc} {
					if dist(q, p) < dist(q, [3][3]float64{a, b, cc}[k]) {
						k = j
					}
				}
				w = [3]float64{}
				w[k] = 1
			}
			mixCorners(vals, tr, w, res["Attribute"], i)
		}
		return nil
	})
	return nil
}

// rayTriangle returns how far along unit direction dir from o the ray meets triangle abc, from either side, and whether it does.
func rayTriangle(o, dir, a, b, c [3]float64) (float64, bool) {
	e1, e2 := sub(b, a), sub(c, a)
	h := crossv(dir, e2)
	det := dot(e1, h)
	if math.Abs(det) < 1e-12 {
		return 0, false
	}
	inv := 1 / det
	s := sub(o, a)
	u := dot(s, h) * inv
	if u < 0 || u > 1 {
		return 0, false
	}
	q := crossv(s, e1)
	v := dot(dir, q) * inv
	if v < 0 || u+v > 1 {
		return 0, false
	}
	t := dot(e2, q) * inv
	return t, t >= 0
}

// uvTolerance is the barycentric weight by which Sample UV Surface lets a UV lie outside a triangle and still count as on it, and must lie inside two triangles for them to overlap there, as observed of Blender 5.2.
const uvTolerance = 1e-5

// sampleUVSurface gives Value, evaluated on the mesh's corners, where the mesh's UV map, Source UV Map, covers each Sample UV, mixed across the triangle covering it there; Is Valid is false where no triangle covers it or two overlap.
func sampleUVSurface(x *gn.Exec) error {
	g, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	t := x.Node.Out("Value").Type
	value, err := x.Field("Value", t)
	if err != nil {
		return err
	}
	fs, err := fields(x, []string{"Source UV Map", "Sample UV"}, []gn.Type{gn.TVector, gn.TVector})
	if err != nil {
		return err
	}
	var s *surface
	var vals, uvs *gn.Array
	if m := g.Mesh; m != nil && m.Faces() > 0 {
		s = newSurface(m)
		cc := gn.NewContext(m, gn.Corner)
		if vals, err = cc.EvalFull(value); err != nil {
			return err
		}
		if uvs, err = cc.EvalFull(fs[0]); err != nil {
			return err
		}
	}
	sampler(x, map[string]gn.Type{"Value": t, "Is Valid": gn.TBool}, func(c *gn.Context, res map[string]*gn.Array) error {
		if s == nil {
			return nil
		}
		vs, err := evalEach(c, fs[1])
		if err != nil {
			return err
		}
		for i := range c.N {
			p := vec(vs[0], i)
			p[2] = 0
			// A triangle holds the UV when none of its weights is below -uvTolerance; it holds it inside when all are above uvTolerance. Blender takes the one triangle that holds the UV inside, or else the last that holds it at all, and finds none when two hold it inside.
			inside, edge, deep := -1, -1, 0
			var wi, we [3]float64
			for k, tr := range s.tris {
				var corner [3][3]float64
				for j := range 3 {
					corner[j] = vec(uvs, int(tr.c[j]))
					corner[j][2] = 0
				}
				if crossv(sub(corner[1], corner[0]), sub(corner[2], corner[0]))[2] == 0 {
					continue
				}
				w := barycentric(p, corner[0], corner[1], corner[2])
				switch m := min(w[0], w[1], w[2]); {
				case m > uvTolerance:
					deep++
					inside, wi = k, w
				case m > -uvTolerance:
					edge, we = k, w
				}
			}
			switch {
			case deep > 1:
			case deep == 1:
				mixCorners(vals, s.tris[inside], wi, res["Value"], i)
				res["Is Valid"].SetBool(i, true)
			case edge >= 0:
				mixCorners(vals, s.tris[edge], we, res["Value"], i)
				res["Is Valid"].SetBool(i, true)
			}
		}
		return nil
	})
	return nil
}
