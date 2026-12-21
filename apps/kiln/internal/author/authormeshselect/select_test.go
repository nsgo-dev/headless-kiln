package authormeshselect

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestParseVertices(t *testing.T) {
	for _, data := range []string{"# corners\n3\n0.5 0.5, 0\n", `[3, [0.5, 0.5, 0]]`, `{"vertices": [3, [0.5, 0.5, 0]]}`} {
		vs, err := ParseVertices([]byte(data))
		if err != nil {
			t.Fatalf("%q: %v", data, err)
		}
		if len(vs) != 2 || vs[0].ByPos || vs[0].Index != 3 || !vs[1].ByPos || vs[1].Pos != [3]float64{0.5, 0.5, 0} {
			t.Fatalf("%q = %+v", data, vs)
		}
	}
	for _, bad := range []string{"", "-1", "1.5", "1 2", `[[1, 2]]`, "x"} {
		if _, err := ParseVertices([]byte(bad)); err == nil {
			t.Fatalf("%q parsed, want an error", bad)
		}
	}
}

// twoQuads is two separate unit quads side by side, as two parts of four vertices each joined into one mesh.
func twoQuads() ([]math3d.Vec3, [][3]uint32, []uint32) {
	pos := []math3d.Vec3{{X: 0}, {X: 1}, {X: 1, Y: 1}, {Y: 1}, {X: 2}, {X: 3}, {X: 3, Y: 1}, {X: 2, Y: 1}}
	tris := [][3]uint32{{0, 1, 2}, {0, 2, 3}, {4, 5, 6}, {4, 6, 7}}
	node := []uint32{0, 1, 2, 3, 4, 5, 6, 7}
	return pos, tris, node
}

func TestGraphMatchesEdgesPerPartAndByPosition(t *testing.T) {
	pos, tris, node := twoQuads()
	g := NewGraph(pos, tris, node)
	// Vertex indices apply to every part: edge 0-1 is found on both quads.
	edges, found := g.MatchEdges([]Edge{{Index: [2]int{0, 1}}}, []int{0, 4})
	if !found[0] || len(edges) != 2 || !edges[Key(0, 1)] || !edges[Key(4, 5)] {
		t.Fatalf("index edge 0-1 = %v %v, want it on both parts", edges, found)
	}
	// Opposite corners join along the shortest chain of mesh edges: the diagonal.
	edges, found = g.MatchEdges([]Edge{{ByPos: true, Pos: [2][3]float64{{0, 0, 0}, {1, 1, 0}}}}, nil)
	if !found[0] || len(edges) != 1 || !edges[Key(0, 2)] {
		t.Fatalf("position edge = %v %v, want the quad's diagonal", edges, found)
	}
	// Separate parts have no path between them.
	if _, found = g.MatchEdges([]Edge{{ByPos: true, Pos: [2][3]float64{{1, 0, 0}, {2, 0, 0}}}}, nil); found[0] {
		t.Fatal("an edge between unconnected parts was found")
	}
	verts, vfound := g.MatchVertices([]Vertex{{Index: 2}, {ByPos: true, Pos: [3]float64{3, 1, 0}}, {Index: 9}}, []int{0, 4})
	if !vfound[0] || !vfound[1] || vfound[2] || !verts[2] || !verts[6] || len(verts) != 2 {
		t.Fatalf("vertices = %v %v", verts, vfound)
	}
	groupEdges := g.GroupEdges(g.GroupNodes([]float64{1, 1, 0.2, 0.6}))
	if len(groupEdges) != 2 || !groupEdges[Key(0, 1)] || !groupEdges[Key(0, 3)] {
		t.Fatalf("group edges = %v, want 0-1 and 0-3", groupEdges)
	}
}

func TestTallyReportsUnmatchedEntries(t *testing.T) {
	tally := NewTally([]string{"Spine"}, []EdgeList{{File: "e.txt", Edges: make([]Edge, 2)}}, nil)
	tally.Group(0)
	tally.Edges(0, []bool{true, false})
	if err := tally.Err(); err == nil || err.Error() != "edges file e.txt: edge 2 matches no connected pair of vertices of a part" {
		t.Fatalf("err = %v", err)
	}
	tally.Edges(0, []bool{false, true})
	if err := tally.Err(); err != nil {
		t.Fatal(err)
	}
}
