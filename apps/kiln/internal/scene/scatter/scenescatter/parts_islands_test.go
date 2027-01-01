package scenescatter

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestMeshLooseIslandsAgainstSearch holds the islands to spreading from triangle to triangle over shared corners, on random triangles over a small lattice, each with its own vertices, some of them naming none.
func TestMeshLooseIslandsAgainstSearch(t *testing.T) {
	r := rand.New(rand.NewPCG(2, 9))
	for range 200 {
		var m render3d.Mesh
		n := 1 + r.IntN(60)
		for range 3 * n {
			m.Indices = append(m.Indices, uint32(len(m.Positions)))
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(r.IntN(6)), Y: float32(r.IntN(5)), Z: float32(r.IntN(4))})
		}
		if n > 4 {
			m.Indices[3*r.IntN(n)+1] = uint32(3*n + 7)
		}
		corners := func(tri int) (ps []math3d.Vec3) {
			for _, i := range m.Indices[3*tri : 3*tri+3] {
				if int(i) >= len(m.Positions) {
					return nil
				}
				ps = append(ps, m.Positions[i])
			}
			return ps
		}
		seen := make([]bool, n)
		var want [][]int
		for start := range n {
			if seen[start] || corners(start) == nil {
				continue
			}
			seen[start] = true
			island := []int{start}
			for k := 0; k < len(island); k++ {
				for u := range n {
					if !seen[u] && slices.ContainsFunc(corners(u), func(p math3d.Vec3) bool { return slices.Contains(corners(island[k]), p) }) {
						seen[u] = true
						island = append(island, u)
					}
				}
			}
			slices.Sort(island)
			want = append(want, island)
		}
		if got := MeshLooseIslands(m); !slices.EqualFunc(got, want, slices.Equal) {
			t.Fatalf("islands %v, want %v", got, want)
		}
	}
}
