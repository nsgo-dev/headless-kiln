package sceneassembly

import (
	"fmt"
	"math"
	"math/cmplx"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// BakeMarginType chooses how BakeMaps fills the margin texels around each UV island, as Blender Cycles' bake margin type does.
type BakeMarginType string

const (
	// BakeMarginExtend grows each island outward from its own border texels.
	BakeMarginExtend BakeMarginType = "extend"
	// BakeMarginAdjacent fills a margin texel next to a UV seam from the face across the seam in 3D, so mipmapped and filtered seams sample matching colours on both sides; texels beside an open border or beyond reach still extend.
	BakeMarginAdjacent BakeMarginType = "adjacent"
)

// ParseBakeMarginType parses a -margin-type value; empty selects BakeMarginExtend.
func ParseBakeMarginType(spec string) (BakeMarginType, error) {
	switch m := BakeMarginType(strings.ToLower(strings.TrimSpace(spec))); m {
	case "":
		return BakeMarginExtend, nil
	case BakeMarginExtend, BakeMarginAdjacent:
		return m, nil
	default:
		return "", fmt.Errorf("unknown margin type %q (valid: extend, adjacent)", spec)
	}
}

// adjacentTap is one texel an adjacent margin fill reads and its bilinear weight.
type adjacentTap struct {
	o int
	w float64
}

// adjacentFill is one margin texel o filled from the taps around the point across a seam, in the face tri.
type adjacentFill struct {
	O    int `json:"-" yaml:"-" xml:"-"`
	Tri  int32
	taps []adjacentTap
}

// adjacentMarginPlan holds where each margin texel samples across a seam. It depends only on the low-poly UVs and positions, so it is computed once and applied to every baked map.
type adjacentMarginPlan struct {
	Fills []adjacentFill `json:"-" yaml:"-" xml:"-"`
	// owner is the rasterized owner list with the filled texels marked covered, so the extend dilation that follows grows from them.
	owner []int32
}

// applyAdjacentFills writes the seam samples of fills into lin, rows of an atlas from texel first on, three values per texel, reading the texels at lists in rising order from vals; nearest copies the heaviest tap instead of blending, for flat id colours.
func applyAdjacentFills(fills []adjacentFill, lin []float32, first int, vals []float32, at []int32, nearest bool) {
	value := func(o int) []float32 {
		i, _ := slices.BinarySearch(at, int32(o))
		return vals[3*i : 3*i+3]
	}
	for _, f := range fills {
		dst := lin[3*(f.O-first) : 3*(f.O-first)+3]
		if nearest {
			best := f.taps[0]
			for _, t := range f.taps[1:] {
				if t.w > best.w {
					best = t
				}
			}
			copy(dst, value(best.o))
			continue
		}
		var c [3]float64
		for _, t := range f.taps {
			v := value(t.o)
			c[0] += t.w * float64(v[0])
			c[1] += t.w * float64(v[1])
			c[2] += t.w * float64(v[2])
		}
		dst[0], dst[1], dst[2] = float32(c[0]), float32(c[1]), float32(c[2])
	}
}

// adjacentEdgeKey identifies a 3D edge of one mesh by its two quantized end positions in sorted order, so UV seam splits of a vertex still meet.
type adjacentEdgeKey struct {
	mesh int
	a, b [3]int64
}

// adjacentEdgeRef is edge k (corners k and k+1) of triangle tri.
type adjacentEdgeRef struct {
	tri int32
	k   int
}

func adjacentQuantize(m *render3d.Mesh, vi int) [3]int64 {
	p := m.Positions[vi]
	const q = 1e5
	return [3]int64{int64(math.Round(float64(p.X) * q)), int64(math.Round(float64(p.Y) * q)), int64(math.Round(float64(p.Z) * q))}
}

func adjacentLess(a, b [3]int64) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// planAdjacentMargin finds, for every uncovered texel within margin texels of an island, the island border edge nearest it; when that edge is a UV seam, it maps the texel across the seam into the UV space of the face sharing the edge in 3D and records the bilinear taps of the covered texels there. Every loop runs in a fixed order, so the plan depends only on its inputs.
func PlanAdjacentMargin(size int, meshes []render3d.Mesh, owner []int32, tris []scenesculpt.AtlasTri, margin int) *adjacentMarginPlan {
	fs := float64(size)
	edges := make(map[adjacentEdgeKey][]adjacentEdgeRef)
	keyOf := func(t scenesculpt.AtlasTri, k int) adjacentEdgeKey {
		m := &meshes[t.Mesh]
		a, b := adjacentQuantize(m, t.Idx[k]), adjacentQuantize(m, t.Idx[(k+1)%3])
		if adjacentLess(b, a) {
			a, b = b, a
		}
		return adjacentEdgeKey{mesh: t.Mesh, a: a, b: b}
	}
	for i, t := range tris {
		for k := range 3 {
			key := keyOf(t, k)
			edges[key] = append(edges[key], adjacentEdgeRef{tri: int32(i), k: k})
		}
	}

	// Propagate the nearest covered texel outward margin rings, the reach of the extend dilation.
	seed := make([]int32, size*size)
	for o, own := range owner {
		seed[o] = -1
		if own != scenesculpt.AtlasUncovered {
			seed[o] = int32(o)
		}
	}
	type upd struct{ o, s int32 }
	var upds []upd
	for range margin {
		upds = upds[:0]
		for y := range size {
			for x := range size {
				o := y*size + x
				if seed[o] >= 0 {
					continue
				}
				best, bestD := int32(-1), math.MaxInt
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						nx, ny := x+dx, y+dy
						if nx < 0 || nx >= size || ny < 0 || ny >= size {
							continue
						}
						s := seed[ny*size+nx]
						if s < 0 {
							continue
						}
						sx, sy := int(s)%size-x, int(s)/size-y
						if d := sx*sx + sy*sy; d < bestD || (d == bestD && s < best) {
							best, bestD = s, d
						}
					}
				}
				if best >= 0 {
					upds = append(upds, upd{int32(o), best})
				}
			}
		}
		if len(upds) == 0 {
			break
		}
		for _, u := range upds {
			seed[u.o] = u.s
		}
	}

	triOf := func(own int32) int32 {
		if own < scenesculpt.AtlasUncovered {
			return -own - 2
		}
		return own
	}
	uvOf := func(t scenesculpt.AtlasTri, k int) [2]float64 {
		uv := meshes[t.Mesh].UVs[t.Idx[k]]
		return [2]float64{float64(uv.X) * fs, float64(uv.Y) * fs}
	}

	plan := &adjacentMarginPlan{owner: append([]int32(nil), owner...)}
	var cands []int32
	for y := range size {
		for x := range size {
			o := y*size + x
			if owner[o] != scenesculpt.AtlasUncovered || seed[o] < 0 {
				continue
			}
			cands = cands[:0]
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || nx >= size || ny < 0 || ny >= size {
						continue
					}
					s := seed[ny*size+nx]
					if s < 0 {
						continue
					}
					t := triOf(owner[s])
					dup := false
					for _, c := range cands {
						dup = dup || c == t
					}
					if !dup {
						cands = append(cands, t)
					}
				}
			}
			p := [2]float64{float64(x) + 0.5, float64(y) + 0.5}
			bestD := math.Inf(1)
			var bestT int32 = -1
			bestK := 0
			var bestN adjacentEdgeRef
			bestSeam := false
			for _, ti := range cands {
				t := tris[ti]
				for k := range 3 {
					a, b, c := uvOf(t, k), uvOf(t, (k+1)%3), uvOf(t, (k+2)%3)
					// Only edges p lies beyond, on the side away from the opposite corner.
					if adjacentCross(a, b, p)*adjacentCross(a, b, c) > 0 {
						continue
					}
					n, seam, interior := adjacentNeighbour(edges[keyOf(t, k)], ti, t, k, meshes, tris)
					if interior {
						continue
					}
					d := adjacentSegDist(p, a, b)
					if d < bestD || (d == bestD && (ti < bestT || (ti == bestT && k < bestK))) {
						bestD, bestT, bestK, bestN, bestSeam = d, ti, k, n, seam
					}
				}
			}
			if bestT < 0 || !bestSeam {
				continue
			}
			taps, ok := adjacentTaps(size, meshes, owner, tris, bestT, bestK, bestN, p)
			if !ok {
				continue
			}
			plan.Fills = append(plan.Fills, adjacentFill{O: o, Tri: bestN.tri, taps: taps})
			plan.owner[o] = bestN.tri
		}
	}
	return plan
}

// adjacentNeighbour finds the face across edge k of triangle ti in 3D: seam reports a neighbour whose UVs along the edge differ, interior one whose UVs match (an edge inside the island). Neither is set for an open border.
func adjacentNeighbour(refs []adjacentEdgeRef, ti int32, t scenesculpt.AtlasTri, k int, meshes []render3d.Mesh, tris []scenesculpt.AtlasTri) (adjacentEdgeRef, bool, bool) {
	for _, r := range refs {
		if r.tri == ti {
			continue
		}
		n := tris[r.tri]
		m := &meshes[t.Mesh]
		a0, a1 := m.UVs[t.Idx[k]], m.UVs[t.Idx[(k+1)%3]]
		na, nb := adjacentMatch(m, t, k, n, r.k)
		b0, b1 := m.UVs[n.Idx[na]], m.UVs[n.Idx[nb]]
		const eps = 1e-6
		same := math.Abs(float64(a0.X-b0.X)) < eps && math.Abs(float64(a0.Y-b0.Y)) < eps && math.Abs(float64(a1.X-b1.X)) < eps && math.Abs(float64(a1.Y-b1.Y)) < eps
		return r, !same, same
	}
	return adjacentEdgeRef{}, false, false
}

// adjacentMatch is which corners of neighbour n's edge nk sit at the 3D ends of t's edge k, in t's order.
func adjacentMatch(m *render3d.Mesh, t scenesculpt.AtlasTri, k int, n scenesculpt.AtlasTri, nk int) (int, int) {
	if adjacentQuantize(m, n.Idx[nk]) == adjacentQuantize(m, t.Idx[k]) {
		return nk, (nk + 1) % 3
	}
	return (nk + 1) % 3, nk
}

// adjacentTaps maps p across edge k of triangle ti into the UV space of the neighbour n by the similarity transform taking the edge's UVs on one side to the other, flipped when needed so p lands on n's side, then clamps the point into n's UV triangle and returns the bilinear taps of the covered texels around it, normalized.
func adjacentTaps(size int, meshes []render3d.Mesh, owner []int32, tris []scenesculpt.AtlasTri, ti int32, k int, n adjacentEdgeRef, p [2]float64) ([]adjacentTap, bool) {
	fs := float64(size)
	t, nt := tris[ti], tris[n.tri]
	m := &meshes[t.Mesh]
	uv := func(tr scenesculpt.AtlasTri, c int) complex128 {
		v := m.UVs[tr.Idx[c]]
		return complex(float64(v.X)*fs, float64(v.Y)*fs)
	}
	na, nb := adjacentMatch(m, t, k, nt, n.k)
	a, b, c := uv(t, k), uv(t, (k+1)%3), uv(t, (k+2)%3)
	a2, b2 := uv(nt, na), uv(nt, nb)
	c2 := uv(nt, 3-na-nb)
	e, e2 := b-a, b2-a2
	if cmplx.Abs(e) < 1e-9 || cmplx.Abs(e2) < 1e-9 {
		return nil, false
	}
	mapRot := func(z complex128) complex128 { return a2 + (z-a)/e*e2 }
	mapRef := func(z complex128) complex128 { return a2 + cmplx.Conj((z-a)/e)*e2 }
	mp := mapRot
	if adjacentSide(a2, b2, mapRot(c))*adjacentSide(a2, b2, c2) > 0 {
		mp = mapRef
	}
	q := mp(complex(p[0], p[1]))
	q = adjacentClampToTri(q, a2, b2, c2)

	qx, qy := real(q)-0.5, imag(q)-0.5
	x0, y0 := int(math.Floor(qx)), int(math.Floor(qy))
	fx, fy := qx-float64(x0), qy-float64(y0)
	var taps []adjacentTap
	sum := 0.0
	for j := range 2 {
		for i := range 2 {
			x, y := x0+i, y0+j
			if x < 0 || x >= size || y < 0 || y >= size || owner[y*size+x] == scenesculpt.AtlasUncovered {
				continue
			}
			w := (1 - math.Abs(float64(i)-fx)) * (1 - math.Abs(float64(j)-fy))
			if w <= 0 {
				continue
			}
			taps = append(taps, adjacentTap{o: y*size + x, w: w})
			sum += w
		}
	}
	if sum <= 0 {
		// The point sits on a sliver of n no bilinear tap covers: take the nearest covered texel within one texel.
		cx, cy := min(max(int(math.Floor(real(q))), 0), size-1), min(max(int(math.Floor(imag(q))), 0), size-1)
		bestD := math.Inf(1)
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				x, y := cx+dx, cy+dy
				if x < 0 || x >= size || y < 0 || y >= size || owner[y*size+x] == scenesculpt.AtlasUncovered {
					continue
				}
				ddx, ddy := float64(x)+0.5-real(q), float64(y)+0.5-imag(q)
				if d := ddx*ddx + ddy*ddy; d < bestD {
					bestD = d
					taps = []adjacentTap{{o: y*size + x, w: 1}}
				}
			}
		}
		return taps, len(taps) > 0
	}
	for i := range taps {
		taps[i].w /= sum
	}
	return taps, true
}

// adjacentCross is the 2D cross product (b - a) x (p - a).
func adjacentCross(a, b, p [2]float64) float64 {
	return (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0])
}

// adjacentSegDist is the distance from p to segment ab.
func adjacentSegDist(p, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := dx*dx + dy*dy
	s := 0.0
	if l > 0 {
		s = scenesculpt.ClampF64(((p[0]-a[0])*dx+(p[1]-a[1])*dy)/l, 0, 1)
	}
	ex, ey := p[0]-(a[0]+s*dx), p[1]-(a[1]+s*dy)
	return math.Hypot(ex, ey)
}

func adjacentSide(a, b, p complex128) float64 {
	return (real(b)-real(a))*(imag(p)-imag(a)) - (imag(b)-imag(a))*(real(p)-real(a))
}

// adjacentClampToTri is q when it lies in triangle abc, else the closest point on the triangle's border.
func adjacentClampToTri(q, a, b, c complex128) complex128 {
	s0, s1, s2 := adjacentSide(a, b, q), adjacentSide(b, c, q), adjacentSide(c, a, q)
	if (s0 >= 0 && s1 >= 0 && s2 >= 0) || (s0 <= 0 && s1 <= 0 && s2 <= 0) {
		return q
	}
	best, bestD := q, math.Inf(1)
	for _, e := range [3][2]complex128{{a, b}, {b, c}, {c, a}} {
		d := e[1] - e[0]
		l := real(d)*real(d) + imag(d)*imag(d)
		s := 0.0
		if l > 0 {
			s = scenesculpt.ClampF64((real(q-e[0])*real(d)+imag(q-e[0])*imag(d))/l, 0, 1)
		}
		pt := e[0] + complex(s, 0)*d
		if dd := cmplx.Abs(q - pt); dd < bestD {
			best, bestD = pt, dd
		}
	}
	return best
}
