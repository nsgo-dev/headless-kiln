package meshfaces

import (
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Carry gives out the polygons of in that it still has whole, for an edit that split vertices, dropped or reordered triangles, or joined meshes without moving corners. It finds the triangles of in again by the positions of their corners and winding, puts the triangles of a polygon next to each other where the edit moved them apart, at the place of the first, and leaves every other triangle a face of its own. A polygon that lost a triangle or a corner becomes triangles.
func Carry(out *render3d.Mesh, in ...*render3d.Mesh) {
	out.Faces = nil
	type face struct{ mesh, id int32 }
	var faces []*Faces
	sources := map[[9]uint32][]face{}
	for _, m := range in {
		f := Read(m)
		if f.Polygons == 0 {
			continue
		}
		for t, id := range f.Of {
			if from, to := f.Tris(int(id)); to-from > 1 {
				k := f.triKey(t)
				sources[k] = append(sources[k], face{int32(len(faces)), id})
			}
		}
		faces = append(faces, f)
	}
	n := Triangles(out)
	if len(faces) == 0 || n == 0 {
		return
	}
	// A triangle met several times, as on both sides of a doubled face or in copies in one place, takes its sources in turn, so each copy gets a polygon of its own.
	list := &Faces{mesh: out}
	groups := map[[3]int32][]int32{}
	used := map[[9]uint32]int{}
	of := make([][3]int32, n)
	for t := range n {
		k := list.triKey(t)
		src := sources[k]
		if len(src) == 0 {
			of[t] = [3]int32{-1}
			continue
		}
		s := src[used[k]%len(src)]
		of[t] = [3]int32{s.mesh, s.id, int32(used[k] / len(src))}
		used[k]++
		groups[of[t]] = append(groups[of[t]], int32(t))
	}
	var b Builder
	b.Indices = make([]uint32, 0, 3*n)
	b.counts = make([]uint32, 0, n)
	done := make([]bool, n)
	var tris []uint32
	for t := range n {
		if done[t] {
			continue
		}
		if g := of[t]; g[0] >= 0 {
			from, to := faces[g[0]].Tris(int(g[1]))
			if members := groups[g]; len(members) == to-from {
				tris = tris[:0]
				for _, m := range members {
					tris = append(tris, list.vertex(3*int(m)), list.vertex(3*int(m)+1), list.vertex(3*int(m)+2))
					done[m] = true
				}
				b.Keep(tris...)
				continue
			}
		}
		b.Tri(list.vertex(3*t), list.vertex(3*t+1), list.vertex(3*t+2))
	}
	if !b.polygon {
		return
	}
	if len(out.Indices) == 0 && slices.IsSorted(b.Indices) {
		b.Indices = nil
	}
	if len(out.Groups) > 0 && !slices.Equal(b.Indices, out.Indices) {
		// Draw ranges name triangles by place, so nothing may move.
		return
	}
	b.Into(out)
}

// triKey is the triangle's corner positions from its smallest on, so a triangle whose corners were rotated has the same.
func (f *Faces) triKey(t int) (k [9]uint32) {
	var p [3][3]uint32
	for c := range p {
		if v := f.vertex(3*t + c); int(v) < len(f.mesh.Positions) {
			p[c] = PosKey(f.mesh.Positions[v])
		}
	}
	lo := 0
	for c := 1; c < 3; c++ {
		if slices.Compare(p[c][:], p[lo][:]) < 0 {
			lo = c
		}
	}
	for c := range 3 {
		copy(k[3*c:], p[(lo+c)%3][:])
	}
	return k
}

// Join returns the faces of a mesh whose triangle list is those of the meshes one after the other.
func Join(meshes ...*render3d.Mesh) []uint32 {
	var out []uint32
	polygon := false
	for _, m := range meshes {
		f := Read(m)
		for i := range f.Len() {
			from, to := f.Tris(i)
			out = append(out, uint32(to-from+2))
		}
		polygon = polygon || f.Polygons > 0
	}
	if !polygon {
		return nil
	}
	return out
}
