// Package draw writes dimensioned vector engineering drawings: third-angle orthographic views of a mesh with visible and hidden edges, overall and feature dimensions, and a title block.
package draw

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/features"
)

// featureEdgeRad is the smallest dihedral angle at which an edge is drawn whether or not it is on the silhouette.
const featureEdgeRad = 30 * math.Pi / 180

// basis is an orthographic view direction: model points project to (p·right, p·up), and toward points at the viewer.
type basis struct {
	right, up, toward cadcore.Vec3
}

// The third-angle views of a Y-up model whose front faces +Z.
var (
	frontBasis = basis{right: cadcore.Vec3{X: 1}, up: cadcore.Vec3{Y: 1}, toward: cadcore.Vec3{Z: 1}}
	topBasis   = basis{right: cadcore.Vec3{X: 1}, up: cadcore.Vec3{Z: -1}, toward: cadcore.Vec3{Y: 1}}
	rightBasis = basis{right: cadcore.Vec3{Z: -1}, up: cadcore.Vec3{Y: 1}, toward: cadcore.Vec3{X: 1}}
	isoBasis   = func() basis {
		t := cadcore.Vec3{X: 1, Y: 1, Z: 1}.Norm()
		r := cadcore.Vec3{Y: 1}.Cross(t).Norm()
		return basis{right: r, up: t.Cross(r), toward: t}
	}()
)

func (b basis) project(p cadcore.Vec3) [2]float64 {
	return [2]float64{p.Dot(b.right), p.Dot(b.up)}
}

// seg2 is a 2D segment in a view's model coordinates.
type seg2 struct{ a, b [2]float64 }

// viewLines returns the edges of m seen along b, split into visible and hidden runs and merged along shared lines so each run is drawn once. pxPerUnit sets how finely edges are sampled for occlusion.
func viewLines(m *features.Mesh, bvh *cadcore.TriBVH, b basis, pxPerUnit float64) (visible, hidden []seg2) {
	eps := max(1e-6*m.Diag, 1e-12)
	lines := lineSet{tol: eps}
	for _, e := range m.Edges {
		if !drawnEdge(m, e, b) || inFace(m, bvh, e) {
			continue
		}
		pa, pb := m.Pos[e.A], m.Pos[e.B]
		a2, b2 := b.project(pa), b.project(pb)
		l := math.Hypot(b2[0]-a2[0], b2[1]-a2[1])
		if l*pxPerUnit < 0.05 {
			continue
		}
		n := min(max(int(math.Ceil(l*pxPerUnit/1.5)), 1), 256)
		runStart, runHidden := 0.0, false
		for i := range n {
			t := (float64(i) + 0.5) / float64(n)
			h := occluded(bvh, pa.Lerp(pb, t), b.toward, e.Tris, eps)
			if i == 0 {
				runHidden = h
				continue
			}
			if h != runHidden {
				cut := float64(i) / float64(n)
				lines.add(lerp2(a2, b2, runStart), lerp2(a2, b2, cut), runHidden)
				runStart, runHidden = cut, h
			}
		}
		lines.add(lerp2(a2, b2, runStart), b2, runHidden)
	}
	return lines.resolve(0.5 / pxPerUnit)
}

// drawnEdge reports whether e is on the silhouette seen along b, a feature edge, or a boundary or non-manifold edge.
func drawnEdge(m *features.Mesh, e features.Edge, b basis) bool {
	if len(e.Tris) != 2 {
		return true
	}
	if m.Dihedral(e) >= featureEdgeRad {
		return true
	}
	f0 := m.Normal[e.Tris[0]].Dot(b.toward) > 1e-9
	f1 := m.Normal[e.Tris[1]].Dot(b.toward) > 1e-9
	return f0 != f1
}

// inFace reports whether the surface goes on smoothly across e, an edge of one triangle, beside a sliver or of a fold: where a boolean leaves a corner in the middle of another triangle's edge, the two sides of a flat face do not share their edges, or a sliver whose normal means nothing fills the crack; and a bevel may fold a narrow triangle of a flat face back over its neighbours.
func inFace(m *features.Mesh, bvh *cadcore.TriBVH, e features.Edge) bool {
	if len(e.Tris) > 2 {
		return false
	}
	if len(e.Tris) == 2 && m.Normal[e.Tris[0]].Dot(m.Normal[e.Tris[1]]) < -0.9999 {
		return goesOn(m, bvh, e, e.Tris[0], 0) || goesOn(m, bvh, e, e.Tris[1], 0)
	}
	ti, narrow := -1, 0.0
	for _, i := range e.Tris {
		if h := height(m, i); h < 1e-4*m.Diag {
			narrow = max(narrow, h)
		} else if ti >= 0 {
			return false
		} else {
			ti = i
		}
	}
	return ti < 0 || goesOn(m, bvh, e, ti, narrow)
}

// goesOn reports whether another triangle carries the surface of triangle ti on beyond its edge e, across a crack narrow wide.
func goesOn(m *features.Mesh, bvh *cadcore.TriBVH, e features.Edge, ti int, narrow float64) bool {
	t, nrm := m.Tris[ti], m.Normal[ti]
	a, b := m.Pos[e.A], m.Pos[e.B]
	inner := m.Pos[t[0]+t[1]+t[2]-e.A-e.B].Sub(a)
	out := b.Sub(a).Cross(nrm).Norm()
	if out.Dot(inner) > 0 {
		out = out.Neg()
	}
	step := max(1e-5*m.Diag, 2*narrow)
	for _, at := range []float64{0.5, 0.2, 0.8} {
		p := a.Lerp(b, at).Add(out.Scale(step)).Add(nrm.Scale(step))
		if hit := bvh.Raycast(p, nrm.Neg(), 0, 2*step); hit.Hit && hit.TriIndex != ti && m.Normal[hit.TriIndex].Dot(nrm) > math.Cos(featureEdgeRad) {
			return true
		}
	}
	return false
}

// height is that of triangle ti over its longest side.
func height(m *features.Mesh, ti int) float64 {
	t := m.Tris[ti]
	longest := 0.0
	for k := range 3 {
		longest = max(longest, m.Pos[t[k]].Sub(m.Pos[t[(k+1)%3]]).Len())
	}
	return 2 * m.Area[ti] / longest
}

// occluded reports whether a ray from p toward the viewer hits a triangle other than the ones the edge belongs to.
func occluded(bvh *cadcore.TriBVH, p, toward cadcore.Vec3, own []int, eps float64) bool {
	tMin := eps
	for range 8 {
		hit := bvh.Raycast(p, toward, tMin, math.Inf(1))
		if !hit.Hit {
			return false
		}
		if !slices.Contains(own, hit.TriIndex) {
			return true
		}
		tMin = hit.Dist + eps
	}
	return true
}

func lerp2(a, b [2]float64, t float64) [2]float64 {
	return [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
}

// lineSet collects 2D segments to merge those on one line, so overlapping edges are drawn once and a visible run hides a hidden one beneath it. Lines match within tolerances, since float32 meshes put one model line a few ulps apart.
type lineSet struct {
	tol  float64
	segs []rawSeg
}

type rawSeg struct {
	a, b   [2]float64
	dir    [2]float64
	angle  float64
	hidden bool
}

// angleTol is the largest difference in direction, in radians, between segments of one line.
const angleTol = 5e-5

func (s *lineSet) add(a, b [2]float64, hidden bool) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := math.Hypot(dx, dy)
	if l <= s.tol {
		return
	}
	dx, dy = dx/l, dy/l
	if dx < -angleTol || (math.Abs(dx) <= angleTol && dy < 0) {
		dx, dy = -dx, -dy
	}
	s.segs = append(s.segs, rawSeg{a: a, b: b, dir: [2]float64{dx, dy}, angle: math.Atan2(dy, dx), hidden: hidden})
}

// resolve groups the segments by direction and then by offset, each group within the tolerance of its first member, merges each line's runs, removes hidden runs under visible ones and drops pieces shorter than minLen, in a deterministic order.
func (s *lineSet) resolve(minLen float64) (visible, hidden []seg2) {
	order := make([]int, len(s.segs))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(x, y int) int { return cmp.Compare(s.segs[x].angle, s.segs[y].angle) })
	offTol := s.tol * 10
	for start := 0; start < len(order); {
		end := start + 1
		for end < len(order) && s.segs[order[end]].angle-s.segs[order[start]].angle <= angleTol {
			end++
		}
		dir := s.segs[order[start]].dir
		normal := [2]float64{-dir[1], dir[0]}
		group := slices.Clone(order[start:end])
		offset := func(i int) float64 {
			sg := s.segs[i]
			return normal[0]*(sg.a[0]+sg.b[0])/2 + normal[1]*(sg.a[1]+sg.b[1])/2
		}
		slices.SortStableFunc(group, func(x, y int) int { return cmp.Compare(offset(x), offset(y)) })
		for ls := 0; ls < len(group); {
			le := ls + 1
			for le < len(group) && offset(group[le])-offset(group[ls]) <= offTol {
				le++
			}
			var vis, hid [][2]float64
			for _, i := range group[ls:le] {
				sg := s.segs[i]
				ta, tb := dir[0]*sg.a[0]+dir[1]*sg.a[1], dir[0]*sg.b[0]+dir[1]*sg.b[1]
				iv := [2]float64{math.Min(ta, tb), math.Max(ta, tb)}
				if sg.hidden {
					hid = append(hid, iv)
				} else {
					vis = append(vis, iv)
				}
			}
			off := offset(group[ls])
			point := func(t float64) [2]float64 {
				return [2]float64{normal[0]*off + dir[0]*t, normal[1]*off + dir[1]*t}
			}
			vis = unionIntervals(vis, s.tol)
			hid = subtractIntervals(unionIntervals(hid, s.tol), vis)
			for _, iv := range vis {
				if iv[1]-iv[0] >= minLen {
					visible = append(visible, seg2{point(iv[0]), point(iv[1])})
				}
			}
			for _, iv := range hid {
				if iv[1]-iv[0] >= minLen {
					hidden = append(hidden, seg2{point(iv[0]), point(iv[1])})
				}
			}
			ls = le
		}
		start = end
	}
	return visible, hidden
}

func unionIntervals(ivs [][2]float64, tol float64) [][2]float64 {
	if len(ivs) == 0 {
		return nil
	}
	s := slices.Clone(ivs)
	slices.SortFunc(s, func(a, b [2]float64) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) })
	out := [][2]float64{s[0]}
	for _, iv := range s[1:] {
		last := &out[len(out)-1]
		if iv[0] <= last[1]+tol {
			last[1] = math.Max(last[1], iv[1])
			continue
		}
		out = append(out, iv)
	}
	return out
}

// subtractIntervals removes the sorted, disjoint intervals cut from the sorted, disjoint intervals ivs.
func subtractIntervals(ivs, cut [][2]float64) [][2]float64 {
	var out [][2]float64
	for _, iv := range ivs {
		lo := iv[0]
		for _, c := range cut {
			if c[1] <= lo || c[0] >= iv[1] {
				continue
			}
			if c[0] > lo {
				out = append(out, [2]float64{lo, c[0]})
			}
			lo = math.Max(lo, c[1])
		}
		if lo < iv[1] {
			out = append(out, [2]float64{lo, iv[1]})
		}
	}
	return out
}
