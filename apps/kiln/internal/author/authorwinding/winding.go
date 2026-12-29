// Package authorwinding finishes the faces of generated meshes: it turns them outwards and leaves out those without an area. A renderer leaves the back faces of single-sided materials out, so a face wound the wrong way round is a hole in the model.
package authorwinding

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// FaceOutward winds the triangles of a mesh so that its closed parts face outwards and its open sheets face the way their vertex normals point. Triangles that meet at an edge no other shares are wound alike, a sheet turning as one to the side most of its area has its normals on: a normal shared across a sharp edge, as at the rim of a plate, points away from one of the faces it is between, and says nothing about how that face is wound. Normals of a closed part that point into it are turned too, as are those of a sheet behind faces the sheet turned against them. It changes the indices and normals in place and returns the indices of the triangles that have an area (WithArea).
//
// It is for generators whose helpers build parts along any axis or in either direction, where the winding would have to depend on the arguments.
func FaceOutward(positions, normals []math3d.Vec3, indices []uint32) []uint32 {
	if len(normals) != len(positions) {
		return WithArea(positions, indices)
	}
	turned := faceClosedParts(positions, indices)
	faceSheets(positions, normals, indices, turned)
	facing := make([]math3d.Vec3, len(positions)) // sum of the face normals at each vertex of the parts whose normals follow their faces
	for i := range turned {
		if turned[i] {
			t := indices[i*3 : i*3+3]
			n := faceNormal(positions, t)
			for _, v := range t {
				facing[v] = facing[v].Add(n)
			}
		}
	}
	for v, n := range facing {
		if n.Dot(normals[v]) < 0 {
			normals[v] = normals[v].Scale(-1)
		}
	}
	return WithArea(positions, indices)
}

// faceSheets winds the triangles that faceClosedParts left, those of open sheets, and adds to follow those of the sheets with a triangle that ends up against its vertex normals. Only an edge of exactly two triangles joins them, since where more meet, as where a fin stands on a deck, which two are one sheet is not known. A sheet that cannot be wound alike throughout, such as a Moebius strip, has each triangle follow its normals.
func faceSheets(positions, normals []math3d.Vec3, indices []uint32, follow []bool) {
	n := len(indices) / 3
	beside := neighbours(positions, indices, true)
	along := make([]float64, n) // how far each triangle, by its winding, goes with its vertex normals, times its area
	for i := range n {
		t := indices[i*3 : i*3+3]
		along[i] = float64(faceNormal(positions, t).Dot(normals[t[0]].Add(normals[t[1]]).Add(normals[t[2]])))
	}
	turn := func(i int) { indices[i*3+1], indices[i*3+2] = indices[i*3+2], indices[i*3+1] }
	seen := slices.Clone(follow)
	flipped := make([]bool, n)
	for first := range n {
		if seen[first] {
			continue
		}
		seen[first] = true
		sheet := []int{first}
		alike, sum := true, 0.0
		for at := 0; at < len(sheet); at++ {
			i := sheet[at]
			if flipped[i] {
				sum -= along[i]
			} else {
				sum += along[i]
			}
			for _, b := range beside[i*3 : i*3+3] {
				if b < 0 || follow[b>>1] {
					continue
				}
				j, want := int(b>>1), flipped[i] != (b&1 != 0)
				if !seen[j] {
					seen[j], flipped[j] = true, want
					sheet = append(sheet, j)
				} else if flipped[j] != want {
					alike = false
				}
			}
		}
		against := false
		for _, i := range sheet {
			if alike && flipped[i] != (sum < 0) || !alike && along[i] < 0 {
				turn(i)
				along[i] = -along[i]
			}
			against = against || along[i] < 0
		}
		for _, i := range sheet {
			follow[i] = against
		}
	}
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
	beside := neighbours(positions, indices, false)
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

// neighbours returns for each edge of each triangle twice the number of the triangle on its other side, plus one when the two are wound opposite ways. Vertices at the same place count as one. Where more than two triangles share an edge they pair up in the order they were made, unless pairs is set, which leaves such an edge without neighbours.
func neighbours(positions []math3d.Vec3, indices []uint32, pairs bool) []int32 {
	place := places(positions)
	type side struct {
		at    int32 // offset in indices
		forth bool  // runs along the edge from its lower to its higher vertex
	}
	// Triangles on an edge pair up in the order they were made, so that boxes that touch along an edge stay apart. waiting holds the one without a partner.
	waiting := make(map[[2]int32]side, len(indices)/2)
	beside := make([]int32, len(indices))
	var uses map[[2]int32]int
	if pairs {
		uses = make(map[[2]int32]int, len(indices)/2)
		for i := 0; i+2 < len(indices); i += 3 {
			a, b, c := place[indices[i]], place[indices[i+1]], place[indices[i+2]]
			if a != b && b != c && c != a {
				uses[[2]int32{min(a, b), max(a, b)}]++
				uses[[2]int32{min(b, c), max(b, c)}]++
				uses[[2]int32{min(c, a), max(c, a)}]++
			}
		}
	}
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
			if pairs && uses[edge] != 2 {
				beside[self.at] = none
				continue
			}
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

// places numbers the places of the vertices, so that vertices at the same place have the same number.
func places(positions []math3d.Vec3) []int32 {
	lo, hi := math3d.Vec3{}, math3d.Vec3{}
	for i, p := range positions {
		if i == 0 {
			lo, hi = p, p
		}
		lo, hi = lo.Min(p), hi.Max(p)
	}
	cell := max(float64(hi.Sub(lo).Len())*1e-5, 1e-9)
	numbers := make(map[[3]int64]int32, len(positions))
	place := make([]int32, len(positions))
	for i, p := range positions {
		k := [3]int64{int64(math.Round(float64(p.X) / cell)), int64(math.Round(float64(p.Y) / cell)), int64(math.Round(float64(p.Z) / cell))}
		id, ok := numbers[k]
		if !ok {
			id = int32(len(numbers))
			numbers[k] = id
		}
		place[i] = id
	}
	return place
}
