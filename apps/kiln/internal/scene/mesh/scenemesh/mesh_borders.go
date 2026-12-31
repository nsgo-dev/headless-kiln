package scenemesh

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// BorderPart is the surface of one part, placed where the other parts stand. Without Indices every three positions are a triangle.
type BorderPart struct {
	Positions []math3d.Vec3
	Indices   []uint32
}

// PartBorders says which parts of a model are pieces of one surface. A surface split by material, as a sculpt's is, leaves every part open along its border, and a tool that works on the parts one by one moves the two sides of that border apart.
type PartBorders struct {
	// Group numbers the parts, those that meet alike.
	Group []int
	// shared are the places on a border between parts.
	shared map[scenecore3.QuantVert]bool
}

// MeetingParts finds the parts that meet: an edge only one triangle of one part has is an open edge of another part too.
func MeetingParts(parts []BorderPart) PartBorders {
	type edge struct{ a, b scenecore3.QuantVert }
	pb := PartBorders{Group: make([]int, len(parts)), shared: map[scenecore3.QuantVert]bool{}}
	for i := range pb.Group {
		pb.Group[i] = i
	}
	if len(parts) < 2 {
		return pb
	}
	find := func(i int) int {
		for pb.Group[i] != i {
			i = pb.Group[i]
		}
		return i
	}
	first := map[edge]int{}
	for pi, p := range parts {
		at := make([]scenecore3.QuantVert, len(p.Positions))
		for v, pos := range p.Positions {
			at[v] = scenecore5.QuantizeWorld(pos)
		}
		count := map[edge]int{}
		n := len(p.Positions) / 3 * 3
		if len(p.Indices) > 0 {
			n = len(p.Indices) / 3 * 3
		}
		vert := func(c int) int {
			if len(p.Indices) > 0 {
				return int(p.Indices[c])
			}
			return c
		}
		for c := 0; c < n; c += 3 {
			q := [3]scenecore3.QuantVert{at[vert(c)], at[vert(c+1)], at[vert(c+2)]}
			if q[0] == q[1] || q[1] == q[2] || q[2] == q[0] {
				continue
			}
			for k := range 3 {
				e := edge{q[k], q[(k+1)%3]}
				if quantLess(e.b, e.a) {
					e.a, e.b = e.b, e.a
				}
				count[e]++
			}
		}
		for e, c := range count {
			if c != 1 {
				continue
			}
			other, met := first[e]
			if !met {
				first[e] = pi
				continue
			}
			if other == pi {
				continue
			}
			pb.shared[e.a], pb.shared[e.b] = true, true
			if a, b := find(other), find(pi); a != b {
				pb.Group[max(a, b)] = min(a, b)
			}
		}
	}
	for i := range pb.Group {
		pb.Group[i] = find(i)
	}
	return pb
}

// Any reports whether any two parts meet.
func (pb PartBorders) Any() bool { return len(pb.shared) > 0 }

// Shared reports whether p lies on a border between parts.
func (pb PartBorders) Shared(p math3d.Vec3) bool {
	return len(pb.shared) > 0 && pb.shared[scenecore5.QuantizeWorld(p)]
}

func quantLess(a, b scenecore3.QuantVert) bool {
	if a.X != b.X {
		return a.X < b.X
	}
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	return a.Z < b.Z
}
