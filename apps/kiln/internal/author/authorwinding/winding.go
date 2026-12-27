// Package authorwinding finishes the faces of generated meshes: it turns them outwards and leaves out those without an area. A renderer leaves the back faces of single-sided materials out, so a face wound the wrong way round is a hole in the model.
package authorwinding

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// FaceOutward winds the triangles of a mesh so that its closed parts face outwards and its open sheets face the way their vertex normals point. Normals of a closed part that point into it are turned too. It changes the indices and normals in place and returns the indices of the triangles that have an area (WithArea).
//
// It is for generators whose helpers build parts along any axis or in either direction, where the winding would have to depend on the arguments.
func FaceOutward(positions, normals []math3d.Vec3, indices []uint32) []uint32 {
	if len(normals) != len(positions) {
		return WithArea(positions, indices)
	}
	closed := faceClosedParts(positions, indices)
	facing := make([]math3d.Vec3, len(positions)) // sum of the face normals of closed parts at each vertex
	for i := range closed {
		t := indices[i*3 : i*3+3]
		n := faceNormal(positions, t)
		if closed[i] {
			for _, v := range t {
				facing[v] = facing[v].Add(n)
			}
		} else if n.Dot(normals[t[0]].Add(normals[t[1]]).Add(normals[t[2]])) < 0 {
			t[1], t[2] = t[2], t[1]
		}
	}
	for v, n := range facing {
		if n.Dot(normals[v]) < 0 {
			normals[v] = normals[v].Scale(-1)
		}
	}
	return WithArea(positions, indices)
}

// WithArea returns the indices of the triangles that have an area, in their order, and leaves indices as it is. Helpers that revolve a profile or build a sphere make quads throughout, so where the profile meets the axis one triangle of each quad has two corners at one place; its other two sides lie on each other, so the mesh stays closed without it.
func WithArea(positions []math3d.Vec3, indices []uint32) []uint32 {
	has := func(t []uint32) bool {
		return scenetopology.HasArea(positions[t[0]], positions[t[1]], positions[t[2]])
	}
	first := 0
	for first+2 < len(indices) && has(indices[first:first+3]) {
		first += 3
	}
	if first+2 >= len(indices) {
		return indices
	}
	kept := append(make([]uint32, 0, len(indices)-3), indices[:first]...)
	for i := first + 3; i+2 < len(indices); i += 3 {
		if t := indices[i : i+3]; has(t) {
			kept = append(kept, t...)
		}
	}
	return kept
}

// faceNormal returns the normal of triangle t by its winding, as long as twice its area.
func faceNormal(positions []math3d.Vec3, t []uint32) math3d.Vec3 {
	return positions[t[1]].Sub(positions[t[0]]).Cross(positions[t[2]].Sub(positions[t[0]]))
}

// faceClosedParts winds the triangles of every closed part of a mesh outwards and returns which triangles are of one. A part is closed when each edge of its triangles has another one beside it and it encloses a volume.
func faceClosedParts(positions []math3d.Vec3, indices []uint32) []bool {
	n := len(indices) / 3
	closed := make([]bool, n)
	beside := neighbours(positions, indices)
	const (
		unseen = iota
		kept
		turned
	)
	state := make([]uint8, n)
	for first := range n {
		if state[first] != unseen || beside[first*3] == flat {
			continue
		}
		// Wind the part the way its first triangle is.
		state[first] = kept
		part := []int{first}
		whole := true
		for at := 0; at < len(part); at++ {
			i := part[at]
			for _, b := range beside[i*3 : i*3+3] {
				if b == none {
					whole = false
					continue
				}
				j, want := int(b>>1), state[i]
				if b&1 != 0 {
					want = kept + turned - want
				}
				if state[j] == unseen {
					state[j] = want
					part = append(part, j)
				} else if state[j] != want {
					whole = false // as on a Moebius strip, or where sheets meet
				}
			}
		}
		if !whole {
			continue
		}
		origin := positions[indices[first*3]]
		volume, area := 0.0, 0.0
		for _, i := range part {
			normal := faceNormal(positions, indices[i*3:i*3+3])
			v := float64(positions[indices[i*3]].Sub(origin).Dot(normal)) / 6
			if state[i] == turned {
				v = -v
			}
			volume += v
			area += float64(normal.Len()) / 2
		}
		if math.Abs(volume) < 1e-6*math.Pow(area, 1.5) {
			continue // two sheets back to back
		}
		for _, i := range part {
			closed[i] = true
			if (state[i] == turned) != (volume < 0) {
				indices[i*3+1], indices[i*3+2] = indices[i*3+2], indices[i*3+1]
			}
		}
	}
	return closed
}

const (
	none = -1 // an edge without a neighbour
	flat = -2 // a triangle without an area, as at the pole of a sphere
)

// neighbours returns for each edge of each triangle twice the number of the triangle on its other side, plus one when the two are wound opposite ways. Vertices at the same place count as one.
func neighbours(positions []math3d.Vec3, indices []uint32) []int32 {
	lo, hi := math3d.Vec3{}, math3d.Vec3{}
	for i, p := range positions {
		if i == 0 {
			lo, hi = p, p
		}
		lo, hi = lo.Min(p), hi.Max(p)
	}
	cell := max(float64(hi.Sub(lo).Len())*1e-5, 1e-9)
	places := make(map[[3]int64]int32, len(positions))
	place := make([]int32, len(positions))
	for i, p := range positions {
		k := [3]int64{int64(math.Round(float64(p.X) / cell)), int64(math.Round(float64(p.Y) / cell)), int64(math.Round(float64(p.Z) / cell))}
		id, ok := places[k]
		if !ok {
			id = int32(len(places))
			places[k] = id
		}
		place[i] = id
	}
	type side struct {
		at    int32 // offset in indices
		forth bool  // runs along the edge from its lower to its higher vertex
	}
	// Triangles on an edge pair up in the order they were made, so that boxes that touch along an edge stay apart. waiting holds the one without a partner.
	waiting := make(map[[2]int32]side, len(indices)/2)
	beside := make([]int32, len(indices))
	for i := 0; i+2 < len(indices); i += 3 {
		p := [3]int32{place[indices[i]], place[indices[i+1]], place[indices[i+2]]}
		if p[0] == p[1] || p[1] == p[2] || p[2] == p[0] {
			beside[i], beside[i+1], beside[i+2] = flat, flat, flat
			continue
		}
		for e := range int32(3) {
			a, b := p[e], p[(e+1)%3]
			self := side{int32(i) + e, a < b}
			edge := [2]int32{min(a, b), max(a, b)}
			other, ok := waiting[edge]
			if !ok {
				waiting[edge] = self
				beside[self.at] = none
				continue
			}
			delete(waiting, edge)
			opposite := int32(0)
			if self.forth == other.forth {
				opposite = 1
			}
			beside[self.at], beside[other.at] = other.at/3*2+opposite, self.at/3*2+opposite
		}
	}
	return beside
}
