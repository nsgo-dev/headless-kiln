package quakemap

import (
	"errors"
	"math"
)

// Tri is one triangle of a mesh to fit a brush to, in map units, wound counterclockwise seen from outside.
type Tri struct {
	P [3]Vec3
	// Texel holds the corners' texture coordinates in texels (UV times the texture's size) when HasUV is set.
	Texel   [3][2]float64
	HasUV   bool
	Texture string
}

// ErrNotConvex reports a mesh that is not one convex solid: a vertex lies in front of the plane of another face.
var ErrNotConvex = errors.New("mesh is not convex")

// ErrNoVolume reports a mesh that encloses no volume, such as a single plane.
var ErrNoVolume = errors.New("mesh encloses no volume")

// faceGroup gathers the triangles of a mesh that lie on one plane.
type faceGroup struct {
	normal Vec3
	area   float64
	tris   []int
}

// FitBrush returns the Valve 220 brush whose faces are the planes of the closed convex mesh tris: coplanar triangles become one face, named after the texture of its largest triangle, with texture axes, scale and offset fitted to that triangle's texels so the brush projects them as the mesh maps them, and the paraxial projection at scale 1 where it has none. Plane points are corners of the mesh, snapped to whole units within 1e-3. It returns ErrNotConvex when the mesh is not convex, ErrNoVolume when it is flat, and ErrOpenBrush when its faces leave the solid open.
func FitBrush(tris []Tri) (Brush, error) {
	var lo, hi Vec3
	for i, t := range tris {
		for _, p := range t.P {
			for k := range 3 {
				if i == 0 || p[k] < lo[k] {
					lo[k] = p[k]
				}
				if i == 0 || p[k] > hi[k] {
					hi[k] = p[k]
				}
			}
		}
	}
	extent := hi.Sub(lo).Len()
	if len(tris) < 4 || extent == 0 {
		return Brush{}, ErrNoVolume
	}
	// Single-precision meshes carry relative error near 1e-7, so planes match within a part in 1e5 of the mesh's size.
	tol := 1e-3 + 1e-5*extent
	var groups []faceGroup
	for i, t := range tris {
		n := t.P[1].Sub(t.P[0]).Cross(t.P[2].Sub(t.P[0]))
		a := n.Len()
		if a <= 1e-12*extent*extent {
			continue
		}
		n = n.Scale(1 / a)
		found := false
		for g := range groups {
			if groups[g].normal.Dot(n) > 1-1e-5 {
				groups[g].tris = append(groups[g].tris, i)
				groups[g].area += a
				found = true
				break
			}
		}
		if !found {
			groups = append(groups, faceGroup{normal: n, area: a, tris: []int{i}})
		}
	}
	if len(groups) < 4 {
		return Brush{}, ErrNoVolume
	}
	var b Brush
	for _, g := range groups {
		// The area-weighted normal of the group, and the distance its corners agree on.
		var n Vec3
		for _, ti := range g.tris {
			t := tris[ti]
			n = n.Add(t.P[1].Sub(t.P[0]).Cross(t.P[2].Sub(t.P[0])))
		}
		n = n.Normalize()
		dmin, dmax := math.Inf(1), math.Inf(-1)
		var corners []Vec3
		for _, ti := range g.tris {
			for _, p := range tris[ti].P {
				d := n.Dot(p)
				dmin, dmax = math.Min(dmin, d), math.Max(dmax, d)
				corners = appendUnique(corners, p, tol)
			}
		}
		if dmax-dmin > tol {
			// Two parallel faces facing one way: the mesh has a step or a notch.
			return Brush{}, ErrNotConvex
		}
		d := (dmin + dmax) / 2
		for _, t := range tris {
			for _, p := range t.P {
				if n.Dot(p)-d > tol {
					return Brush{}, ErrNotConvex
				}
			}
		}
		f := Face{Points: planePoints(corners, n), Valve: true, Scale: [2]float64{1, 1}}
		// Snapping may tilt a plane that was never on whole units; keep the unsnapped corners then.
		if p, err := f.Plane(); err != nil || p.Normal.Dot(n) < 1-1e-9 {
			f.Points = planePointsRaw(corners, n)
		}
		// The largest triangle, preferring one with texture coordinates, names the texture and fixes the projection.
		best, bestArea := -1, 0.0
		for _, ti := range g.tris {
			t := tris[ti]
			a := t.P[1].Sub(t.P[0]).Cross(t.P[2].Sub(t.P[0])).Len()
			if best < 0 || t.HasUV && !tris[best].HasUV || t.HasUV == tris[best].HasUV && a > bestArea {
				best, bestArea = ti, a
			}
		}
		f.Texture = tris[best].Texture
		fitAxes(&f, tris[best], n)
		b.Faces = append(b.Faces, f)
	}
	polys, err := b.Polygons()
	if err != nil {
		return Brush{}, err
	}
	// Faces that leave the solid open let the polygons run past the mesh.
	for _, p := range polys {
		for _, v := range p.Points {
			for k := range 3 {
				if v[k] < lo[k]-tol*10 || v[k] > hi[k]+tol*10 {
					return Brush{}, ErrOpenBrush
				}
			}
		}
	}
	return b, nil
}

func appendUnique(ps []Vec3, p Vec3, tol float64) []Vec3 {
	for _, q := range ps {
		if q.Sub(p).Len() <= tol {
			return ps
		}
	}
	return append(ps, p)
}

// planePointsRaw picks three well-spread corners and orders them so (P2-P0)×(P1-P0) runs along n.
func planePointsRaw(corners []Vec3, n Vec3) [3]Vec3 {
	var c Vec3
	for _, p := range corners {
		c = c.Add(p)
	}
	c = c.Scale(1 / float64(len(corners)))
	far := func(score func(Vec3) float64) Vec3 {
		best, bs := corners[0], -1.0
		for _, p := range corners {
			if s := score(p); s > bs+1e-9 {
				best, bs = p, s
			}
		}
		return best
	}
	a := far(func(p Vec3) float64 { return p.Sub(c).Len() })
	b := far(func(p Vec3) float64 { return p.Sub(a).Len() })
	ab := b.Sub(a)
	d := far(func(p Vec3) float64 { return ab.Cross(p.Sub(a)).Len() })
	if d.Sub(a).Cross(b.Sub(a)).Dot(n) < 0 {
		b, d = d, b
	}
	return [3]Vec3{a, b, d}
}

func planePoints(corners []Vec3, n Vec3) [3]Vec3 {
	pts := planePointsRaw(corners, n)
	for i := range pts {
		for k := range 3 {
			pts[i][k] = Snap(pts[i][k])
		}
	}
	return pts
}

// Snap rounds v to a whole unit within 1e-3, and otherwise to 1e-6.
func Snap(v float64) float64 {
	if r := math.Round(v); math.Abs(v-r) < 1e-3 {
		return r + 0
	}
	return math.Round(v*1e6)/1e6 + 0
}

// fitAxes sets f's Valve 220 axes, offsets and scales so the projection maps t's corners to its texels, or to the paraxial projection at scale 1 when t has none.
func fitAxes(f *Face, t Tri, n Vec3) {
	if t.HasUV {
		e1, e2 := t.P[1].Sub(t.P[0]), t.P[2].Sub(t.P[0])
		a11, a12, a22 := e1.Dot(e1), e1.Dot(e2), e2.Dot(e2)
		det := a11*a22 - a12*a12
		ok := det > 1e-12*a11*a22
		var axis [2]Vec3
		var off [2]float64
		for k := range 2 {
			if !ok {
				break
			}
			d1, d2 := t.Texel[1][k]-t.Texel[0][k], t.Texel[2][k]-t.Texel[0][k]
			x := (d1*a22 - d2*a12) / det
			y := (d2*a11 - d1*a12) / det
			// The in-plane gradient of the texel coordinate.
			g := e1.Scale(x).Add(e2.Scale(y))
			l := g.Len()
			if l < 1e-9 {
				ok = false
				break
			}
			axis[k] = g.Scale(1 / l)
			f.Scale[k] = 1 / l
			off[k] = t.Texel[0][k] - g.Dot(t.P[0])
		}
		if ok {
			f.UAxis, f.VAxis = roundVec(axis[0]), roundVec(axis[1])
			f.Offset = [2]float64{round(off[0], 1e4), round(off[1], 1e4)}
			f.Scale = [2]float64{round(f.Scale[0], 1e6), round(f.Scale[1], 1e6)}
			return
		}
	}
	f.UAxis, f.VAxis = ParaxialAxes(n)
	f.Offset, f.Scale = [2]float64{}, [2]float64{1, 1}
}

func round(v, q float64) float64 { return math.Round(v*q)/q + 0 }

func roundVec(v Vec3) Vec3 { return Vec3{round(v[0], 1e6), round(v[1], 1e6), round(v[2], 1e6)} }

// Components splits tris into the groups that share corners, within tol, in the order their first triangles come.
func Components(tris []Tri, tol float64) [][]Tri {
	parent := make([]int, len(tris))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	type key [3]int64
	q := func(p Vec3) key {
		return key{int64(math.Round(p[0] / tol)), int64(math.Round(p[1] / tol)), int64(math.Round(p[2] / tol))}
	}
	owner := map[key]int{}
	for i, t := range tris {
		for _, p := range t.P {
			k := q(p)
			// Neighbouring cells catch corners that round apart.
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for dz := int64(-1); dz <= 1; dz++ {
						if j, ok := owner[key{k[0] + dx, k[1] + dy, k[2] + dz}]; ok {
							if a, b := find(i), find(j); a != b {
								parent[max(a, b)] = min(a, b)
							}
						}
					}
				}
			}
			if _, ok := owner[k]; !ok {
				owner[k] = i
			}
		}
	}
	idx := map[int]int{}
	var out [][]Tri
	for i, t := range tris {
		r := find(i)
		g, ok := idx[r]
		if !ok {
			g = len(out)
			idx[r] = g
			out = append(out, nil)
		}
		out[g] = append(out[g], t)
	}
	return out
}
