package cadflute

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// corner is how the curve a face is a facet of goes on at one of its corners: the way out of it there, and how far over the facet it runs.
type corner struct {
	n    cadcore.Vec3
	over float64
}

// corners are those of each face of m. Faces that meet at a low angle are facets of one curve.
func corners(m *cadcore.PolyMesh) [][]corner {
	norms, unit := make([]cadcore.Vec3, len(m.Faces)), make([]cadcore.Vec3, len(m.Faces))
	at := make([][]int, len(m.Verts))
	for i, f := range m.Faces {
		norms[i] = m.FaceNormalArea(f.Verts)
		unit[i] = norms[i].Norm()
		for _, v := range f.Verts {
			at[v] = append(at[v], i)
		}
	}
	one := func(f, g, a, b int) bool {
		most := 25.0
		if m.Faces[f].Smooth && m.Faces[g].Smooth {
			most = 40
		}
		return !m.IsEdgeSharp(a, b) && unit[f].Dot(unit[g]) > math.Cos(most*math.Pi/180)
	}
	out := make([][]corner, len(m.Faces))
	for i, f := range m.Faces {
		out[i] = make([]corner, len(f.Verts))
	}
	for v, inc := range at {
		// The faces round v fall into runs with an edge between one and the next.
		run := make([]int, len(inc))
		sides := make([][2]int, len(inc))
		for i, f := range inc {
			run[i] = i
			vs := m.Faces[f].Verts
			for k, w := range vs {
				if w == v {
					sides[i] = [2]int{vs[(k+len(vs)-1)%len(vs)], vs[(k+1)%len(vs)]}
				}
			}
		}
		for i := range inc {
			for j := range i {
				for _, a := range sides[i] {
					if (a == sides[j][0] || a == sides[j][1]) && run[i] != run[j] && one(inc[i], inc[j], v, a) {
						from, to := run[i], run[j]
						for k := range run {
							if run[k] == from {
								run[k] = to
							}
						}
					}
				}
			}
		}
		for i, f := range inc {
			var sum cadcore.Vec3
			for j, g := range inc {
				if run[j] == run[i] {
					sum = sum.Add(norms[g])
				}
			}
			for k, w := range m.Faces[f].Verts {
				if w == v {
					out[f][k].n = sum.Norm()
				}
			}
		}
	}
	return out
}

// between is the corner t of the way along an edge that goes d from a to b: over its middle the curve runs as far as it turns from one to the other.
func between(a, b corner, d cadcore.Vec3, t float64) corner {
	n := a.n.Lerp(b.n, t).Norm()
	o := a.n.Scale(-t * (1 - t) * (1 - t) * d.Dot(a.n)).Add(b.n.Scale(t * t * (1 - t) * d.Dot(b.n)))
	return corner{n, a.over*(1-t) + b.over*t + o.Dot(n)}
}

// bulges are how far each vertex of m has to go to lie on the curves its faces are facets of. A channel crosses many facets of a plate, and would show the edges between them.
func bulges(m *cadcore.PolyMesh, corners [][]corner) []cadcore.Vec3 {
	// The shortest way w that goes c.over along each c.n solves (sum of n n + e) w = sum of n over, with a small e.
	const e = 1e-4
	type sums struct {
		xx, xy, xz, yy, yz, zz float64
		b                      cadcore.Vec3
		any                    bool
	}
	at := make([]sums, len(m.Verts))
	for i, f := range m.Faces {
		for k, v := range f.Verts {
			c, s := corners[i][k], &at[v]
			s.xx, s.xy, s.xz = s.xx+c.n.X*c.n.X, s.xy+c.n.X*c.n.Y, s.xz+c.n.X*c.n.Z
			s.yy, s.yz, s.zz = s.yy+c.n.Y*c.n.Y, s.yz+c.n.Y*c.n.Z, s.zz+c.n.Z*c.n.Z
			s.b = s.b.Add(c.n.Scale(c.over))
			s.any = s.any || c.over != 0
		}
	}
	out := make([]cadcore.Vec3, len(m.Verts))
	for v, s := range at {
		if !s.any {
			continue
		}
		x, y, z := cadcore.Vec3{X: s.xx + e, Y: s.xy, Z: s.xz}, cadcore.Vec3{X: s.xy, Y: s.yy + e, Z: s.yz}, cadcore.Vec3{X: s.xz, Y: s.yz, Z: s.zz + e}
		det := x.Dot(y.Cross(z))
		out[v] = cadcore.Vec3{X: s.b.Dot(y.Cross(z)), Y: x.Dot(s.b.Cross(z)), Z: x.Dot(y.Cross(s.b))}.Scale(1 / det)
	}
	return out
}
