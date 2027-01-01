package cadcore

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
)

// withoutSlivers returns the closed mesh m without the triangles that have an edge under minEdge or an area under a quarter of its square, such as a boolean leaves where a cut grazes an edge, and with its surface still closed; coplanar triangles come back as one face where that leaves none either. m itself is returned when it has none, or when the surface would not stay closed.
func (m *PolyMesh) withoutSlivers(minEdge float64) *PolyMesh {
	m = weldCollapsed(m)
	s := meshrepair.Slivers{MinEdge: minEdge, MinArea: minEdge * minEdge / 4}
	for _, p := range m.Verts {
		s.Pos = append(s.Pos, [3]float64{p.X, p.Y, p.Z})
	}
	var face []int
	for fi, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			s.Tris = append(s.Tris, [3]int32{int32(t[0]), int32(t[1]), int32(t[2])})
			face = append(face, fi)
		}
	}
	s.Verts = s.Tris
	s.Split = func(_, _ int32, _ float64, p int32) int32 { return p }
	sharp := NewPolyMesh()
	for k, w := range m.SharpEdges {
		sharp.SetEdgeSharp(k.A, k.B, w)
	}
	// An edge that gives way to two hands its sharpness to both.
	s.Flipped = func(a, b, c int32) {
		if w := sharp.EdgeCrease(int(a), int(b)); w > 0 {
			sharp.SetEdgeSharp(int(a), int(c), max(w, sharp.EdgeCrease(int(a), int(c))))
			sharp.SetEdgeSharp(int(c), int(b), max(w, sharp.EdgeCrease(int(c), int(b))))
			sharp.SetEdgeSharp(int(a), int(b), 0)
		}
	}
	s.Joined = func(v, u int32) {
		for k, w := range sharp.SharpEdges {
			other := k.A
			switch int(v) {
			case k.A:
				other = k.B
			case k.B:
			default:
				continue
			}
			delete(sharp.SharpEdges, k)
			if other != int(u) {
				sharp.SetEdgeSharp(int(u), other, max(w, sharp.EdgeCrease(int(u), other)))
			}
		}
	}
	r := s.Dissolve()
	if r.Removed == 0 {
		return m
	}
	out := NewPolyMesh()
	out.Verts = slices.Clone(m.Verts)
	for i, t := range r.Tris {
		f := m.Faces[face[r.Src[i]]]
		fi := out.AddFace([]int{int(t[0]), int(t[1]), int(t[2])}, f.Tag, f.Smooth)
		out.Faces[fi].Material, out.Faces[fi].Surface, out.Faces[fi].Twisted = f.Material, f.Surface, f.Twisted
	}
	for k, w := range sharp.SharpEdges {
		out.SetEdgeSharp(k.A, k.B, w)
	}
	out = mergeCoplanar(weldCollapsed(out), func(a, b, c Vec3) bool {
		return min(a.Sub(b).Len(), b.Sub(c).Len(), c.Sub(a).Len()) < minEdge || b.Sub(a).Cross(c.Sub(a)).Len()/2 < s.MinArea
	})
	if !out.CheckTopology().Watertight {
		return m
	}
	return out
}

// exportGrid is the cell in metres within which a check of an exported mesh takes vertices for one.
const exportGrid = 1e-5

// WithoutExportSlivers returns m, a closed solid in metres, without the triangles that have no area left once an export rounds them, such as a boolean leaves where a cut grazes an edge. m itself comes back when it has none or would not stay the same solid without them. What is shorter than a thousandth of m is its shape on a tiny part, and stays.
func (m *PolyMesh) WithoutExportSlivers() *PolyMesh {
	if !m.exportSlivers() {
		return m
	}
	b := m.Bounds()
	out := m.withoutSlivers(min(2.2*exportGrid, b.Max.Sub(b.Min).Len()/1000))
	if out == m || !sameSolid(m, out) {
		return m
	}
	out.Finished = m.Finished
	return out
}

// exportSlivers reports whether an export of m, in metres, holds a triangle with two corners in one cell of exportGrid or an area under a cell's.
func (m *PolyMesh) exportSlivers() bool {
	single := func(p Vec3) Vec3 { return Vec3{float64(float32(p.X)), float64(float32(p.Y)), float64(float32(p.Z))} }
	cell := func(p Vec3) [3]int64 {
		return [3]int64{int64(math.Round(p.X / exportGrid)), int64(math.Round(p.Y / exportGrid)), int64(math.Round(p.Z / exportGrid))}
	}
	for _, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			a, b, c := single(m.Verts[t[0]]), single(m.Verts[t[1]]), single(m.Verts[t[2]])
			if ca, cb, cc := cell(a), cell(b), cell(c); ca == cb || cb == cc || cc == ca || b.Sub(a).Cross(c.Sub(a)).Len()/2 < exportGrid*exportGrid {
				return true
			}
		}
	}
	return false
}

// exportsClosed reports whether m, whose units are that many metres, is still a closed surface once exported: its vertices in single precision and rounded to exportGrid, without the triangles that lose a side to it.
func (m *PolyMesh) exportsClosed(metres float64) bool {
	type place [3]int64
	cell := func(v float64) int64 { return int64(math.Round(float64(float32(v*metres)) * 1e5)) }
	at := func(i int) place {
		p := m.Verts[i]
		return place{cell(p.X), cell(p.Y), cell(p.Z)}
	}
	uses := map[[2]place]int{}
	for _, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			p := [3]place{at(t[0]), at(t[1]), at(t[2])}
			if p[0] == p[1] || p[1] == p[2] || p[2] == p[0] {
				continue
			}
			for k := range 3 {
				a, b := p[k], p[(k+1)%3]
				if slices.Compare(a[:], b[:]) > 0 {
					a, b = b, a
				}
				uses[[2]place{a, b}]++
			}
		}
	}
	for _, n := range uses {
		if n != 2 {
			return false
		}
	}
	return true
}
