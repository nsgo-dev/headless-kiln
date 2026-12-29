package cadcore

import (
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
		out.Faces[fi].Material, out.Faces[fi].Surface = f.Material, f.Surface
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
