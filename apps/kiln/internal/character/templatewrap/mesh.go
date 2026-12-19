package templatewrap

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// partRef is one part of the template: where its drawable puts it in the world and which welded vertex each of its vertices is.
type partRef struct {
	d     *scenemodel.Drawable
	pi    int
	world math3d.Mat4
	lin   m3 // world's linear part
	inv   m3 // its inverse
	weld  []int32
}

// surface is the template's drawn parts welded by world position into one surface: copies of a vertex split at a UV seam or between parts become one vertex, so the fit moves them together and never tears a seam.
type surface struct {
	pos   []v3 // rest world positions
	tris  [][3]int32
	edges [][2]int32
	adj   [][]int32
	parts []partRef
	// first is the welded vertex of each template vertex counted across parts in drawable then part order, the indices a landmark file's vertex names.
	first []int32
}

func drawableWorld(d *scenemodel.Drawable) math3d.Mat4 {
	if d.Skin != nil && d.Skin.WorldSpace || d.Node == nil {
		return math3d.Mat4Identity()
	}
	return d.Node.WorldMatrix()
}

func linOf(m math3d.Mat4) m3 {
	var r m3
	for i := range 3 {
		for j := range 3 {
			r[i][j] = float64(m.At(i, j))
		}
	}
	return r
}

func xform(m math3d.Mat4, p math3d.Vec3) v3 {
	q := v3{float64(p.X), float64(p.Y), float64(p.Z)}
	var r v3
	for i := range 3 {
		r[i] = float64(m.At(i, 0))*q[0] + float64(m.At(i, 1))*q[1] + float64(m.At(i, 2))*q[2] + float64(m.At(i, 3))
	}
	return r
}

func visible(d *scenemodel.Drawable) bool { return d.Node == nil || d.Node.EffectiveVisible() }

// welder merges points closer than tol, so the two copies of a vertex on a seam, which rounding can leave a hair apart, become one. The first point of a cluster names it, so the result follows the input order.
type welder struct {
	tol   float64
	cells map[[3]int64][]int32
	pos   *[]v3
}

func newWelder(pos *[]v3, tol float64) *welder {
	return &welder{tol: tol, cells: map[[3]int64][]int32{}, pos: pos}
}

func (w *welder) cell(p v3) [3]int64 {
	return [3]int64{int64(math.Floor(p[0] / w.tol)), int64(math.Floor(p[1] / w.tol)), int64(math.Floor(p[2] / w.tol))}
}

func (w *welder) add(p v3) int32 {
	c := w.cell(p)
	best, bd := int32(-1), w.tol
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, i := range w.cells[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
					if d := dist((*w.pos)[i], p); d <= bd && (best < 0 || d < bd || i < best) {
						best, bd = i, d
					}
				}
			}
		}
	}
	if best >= 0 {
		return best
	}
	id := int32(len(*w.pos))
	*w.pos = append(*w.pos, p)
	w.cells[c] = append(w.cells[c], id)
	return id
}

// weldTolerance is a millionth of the extent of the points the visible parts of b draw, at least a nanometre.
func weldTolerance(b *scenemodel.Built, posed bool) float64 {
	lo := v3{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := v3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, d := range b.Drawables {
		if d == nil || !visible(d) {
			continue
		}
		for pi := range d.Parts {
			m, w := d.Parts[pi].Mesh, drawableWorld(d)
			if posed {
				m, w = d.PosedMesh(pi)
			}
			for _, p := range m.Positions {
				q := xform(w, p)
				for k := range 3 {
					if !math.IsNaN(q[k]) && !math.IsInf(q[k], 0) {
						lo[k], hi[k] = min(lo[k], q[k]), max(hi[k], q[k])
					}
				}
			}
		}
	}
	if lo[0] > hi[0] {
		return 1e-9
	}
	return max(1e-9, 1e-6*dist(lo, hi))
}

// newSurface welds every visible part of b that has triangles.
func newSurface(b *scenemodel.Built) *surface {
	s := &surface{}
	wd := newWelder(&s.pos, weldTolerance(b, false))
	for _, d := range b.Drawables {
		if d == nil || !visible(d) {
			continue
		}
		w := drawableWorld(d)
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Indices) < 3 || len(m.Positions) == 0 {
				continue
			}
			lin := linOf(w)
			inv, _ := lin.inverse()
			pr := partRef{d: d, pi: pi, world: w, lin: lin, inv: inv, weld: make([]int32, len(m.Positions))}
			for vi, p := range m.Positions {
				id := wd.add(xform(w, p))
				pr.weld[vi] = id
				s.first = append(s.first, id)
			}
			for t := 0; t+2 < len(m.Indices); t += 3 {
				a, bb, c := pr.weld[m.Indices[t]], pr.weld[m.Indices[t+1]], pr.weld[m.Indices[t+2]]
				if a == bb || bb == c || a == c {
					continue
				}
				s.tris = append(s.tris, [3]int32{a, bb, c})
			}
			s.parts = append(s.parts, pr)
		}
	}
	seen := map[[2]int32]bool{}
	for _, t := range s.tris {
		for k := range 3 {
			e := edgeKey(t[k], t[(k+1)%3])
			if !seen[e] {
				seen[e] = true
				s.edges = append(s.edges, e)
			}
		}
	}
	slices.SortFunc(s.edges, func(a, b [2]int32) int {
		if a[0] != b[0] {
			return int(a[0] - b[0])
		}
		return int(a[1] - b[1])
	})
	s.adj = make([][]int32, len(s.pos))
	for _, e := range s.edges {
		s.adj[e[0]] = append(s.adj[e[0]], e[1])
		s.adj[e[1]] = append(s.adj[e[1]], e[0])
	}
	return s
}

// vertexNormals are the area-weighted normals of positions p over s's welded triangles.
func (s *surface) vertexNormals(p []v3) []v3 {
	n := make([]v3, len(p))
	for _, t := range s.tris {
		fn := cross(sub(p[t[1]], p[t[0]]), sub(p[t[2]], p[t[0]]))
		for k := range 3 {
			n[t[k]] = add(n[t[k]], fn)
		}
	}
	for i := range n {
		n[i] = unit(n[i])
	}
	return n
}

// targetFromBuilt is the target's visible parts as drawn in their current pose, welded by world position.
func targetFromBuilt(b *scenemodel.Built) *targetSurface {
	var pos []v3
	var tris [][3]int32
	var first []int32
	wd := newWelder(&pos, weldTolerance(b, true))
	for _, d := range b.Drawables {
		if d == nil || !visible(d) {
			continue
		}
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Indices) < 3 {
				continue
			}
			m, w := d.PosedMesh(pi)
			ids := make([]int32, len(m.Positions))
			for vi, p := range m.Positions {
				wp := xform(w, p)
				if math.IsNaN(wp[0]+wp[1]+wp[2]) || math.IsInf(wp[0]+wp[1]+wp[2], 0) {
					ids[vi] = -1
					continue
				}
				ids[vi] = wd.add(wp)
			}
			first = append(first, ids...)
			for t := 0; t+2 < len(m.Indices); t += 3 {
				a, bb, c := ids[m.Indices[t]], ids[m.Indices[t+1]], ids[m.Indices[t+2]]
				if a < 0 || bb < 0 || c < 0 || a == bb || bb == c || a == c {
					continue
				}
				tris = append(tris, [3]int32{a, bb, c})
			}
		}
	}
	t := newTargetSurface(pos, tris)
	t.first = first
	return t
}

// bounds returns the corners of the box around p.
func bounds(p []v3) (lo, hi v3) {
	lo = v3{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = v3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, q := range p {
		for k := range 3 {
			lo[k] = min(lo[k], q[k])
			hi[k] = max(hi[k], q[k])
		}
	}
	return lo, hi
}
