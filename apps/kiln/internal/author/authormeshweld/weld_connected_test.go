package authormeshweld

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// weldTouchingCubes builds two indexed unit cubes, [0,1]^3 and [1,2]x[0,1]^2, whose shared face has four coincident corners but no edge between the shells.
func weldTouchingCubes() render3d.Mesh {
	var m render3d.Mesh
	quads := [6][4]int{{4, 5, 6, 7}, {1, 0, 3, 2}, {5, 1, 2, 6}, {0, 4, 7, 3}, {7, 6, 2, 3}, {0, 1, 5, 4}}
	for _, ox := range []float32{0, 1} {
		base := uint32(len(m.Positions))
		for _, c := range [8][3]float32{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}, {0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}} {
			m.Positions = append(m.Positions, math3d.Vec3{X: c[0] + ox, Y: c[1], Z: c[2]})
		}
		for _, q := range quads {
			a, b, c, d := base+uint32(q[0]), base+uint32(q[1]), base+uint32(q[2]), base+uint32(q[3])
			m.Indices = append(m.Indices, a, b, c, a, c, d)
		}
	}
	return m
}

// weldShortEdgeQuad is a unit quad with a sliver triangle whose edge 2-4 is 5e-5 long, plus a loose triangle whose corner 5 sits 5e-5 from corner 0 with no edge to it.
func weldShortEdgeQuad() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 1.00005, Y: 1},
			{X: -0.00005, Y: 0}, {X: -1, Y: 0}, {X: -1, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3, 1, 4, 2, 5, 7, 6},
	}
}

func TestWeldConnectedKeepsTouchingShellsApart(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want int
	}{{"", 12}, {WeldModeAll, 12}, {WeldModeConnected, 16}} {
		b := mwldWrapBuilt(weldTouchingCubes())
		opts := DefaultWeldOptions()
		opts.Mode = tc.mode
		rep, err := WeldMeshBuilt(b, opts)
		if err != nil {
			t.Fatal(err)
		}
		if rep.VerticesAfter != tc.want || rep.TrianglesAfter != 24 {
			t.Errorf("weld mode %q: verts %d tris %d, want %d and 24", tc.mode, rep.VerticesAfter, rep.TrianglesAfter, tc.want)
		}

		mb := mwldWrapBuilt(weldTouchingCubes())
		mopts := DefaultMeshWeldOptions()
		mopts.Mode = tc.mode
		mrep, err := MeshWeldBuilt(mb, mopts)
		if err != nil {
			t.Fatal(err)
		}
		if mrep.VerticesAfter != tc.want || mrep.TrianglesAfter != 24 {
			t.Errorf("meshweld mode %q: verts %d tris %d, want %d and 24", tc.mode, mrep.VerticesAfter, mrep.TrianglesAfter, tc.want)
		}
	}
}

func TestWeldConnectedCollapsesShortEdges(t *testing.T) {
	b := mwldWrapBuilt(weldShortEdgeQuad())
	opts := DefaultWeldOptions()
	opts.Mode = WeldModeConnected
	rep, err := WeldMeshBuilt(b, opts)
	if err != nil {
		t.Fatal(err)
	}
	// Corner 4 joins corner 2 and the sliver collapses; corner 5 has no edge to corner 0 and stays.
	if rep.VerticesAfter != 7 || rep.TrianglesAfter != 3 || rep.DegeneratesRemoved != 1 || rep.Mode != WeldModeConnected {
		t.Fatalf("weld connected: %+v", rep)
	}
	m := b.Drawables[0].Parts[0].Mesh
	if got := m.Positions[2].X; got < 1.00002 || got > 1.00003 {
		t.Errorf("merged corner x = %v, want the midpoint 1.000025", got)
	}

	mb := mwldWrapBuilt(weldShortEdgeQuad())
	mopts := DefaultMeshWeldOptions()
	mopts.Distance = 1e-4
	mopts.Mode = WeldModeConnected
	mrep, err := MeshWeldBuilt(mb, mopts)
	if err != nil {
		t.Fatal(err)
	}
	if mrep.VerticesAfter != 7 || mrep.TrianglesAfter != 3 || mrep.Mode != WeldModeConnected {
		t.Fatalf("meshweld connected: %+v", mrep)
	}

	// All mode also fuses corner 5 into corner 0.
	ab := mwldWrapBuilt(weldShortEdgeQuad())
	arep, err := WeldMeshBuilt(ab, DefaultWeldOptions())
	if err != nil {
		t.Fatal(err)
	}
	if arep.VerticesAfter != 6 || arep.Mode != "" {
		t.Fatalf("weld all: %+v", arep)
	}
}

func TestWeldConnectedDeterministicAndValidated(t *testing.T) {
	run := func() render3d.Mesh {
		m := weldTouchingCubes()
		m.Positions = append(m.Positions, weldShortEdgeQuad().Positions...)
		for _, i := range weldShortEdgeQuad().Indices {
			m.Indices = append(m.Indices, i+16)
		}
		b := mwldWrapBuilt(m)
		opts := DefaultWeldOptions()
		opts.Mode = WeldModeConnected
		if _, err := WeldMeshBuilt(b, opts); err != nil {
			t.Fatal(err)
		}
		return b.Drawables[0].Parts[0].Mesh
	}
	a, b := run(), run()
	if !slices.Equal(a.Positions, b.Positions) || !slices.Equal(a.Indices, b.Indices) {
		t.Fatal("connected weld is not deterministic")
	}

	opts := DefaultWeldOptions()
	opts.Mode = "loose"
	if _, err := WeldMeshBuilt(mwldWrapBuilt(weldTouchingCubes()), opts); err == nil {
		t.Error("weld accepted mode loose")
	}
	mopts := DefaultMeshWeldOptions()
	mopts.Mode = "loose"
	if _, err := MeshWeldBuilt(mwldWrapBuilt(weldTouchingCubes()), mopts); err == nil {
		t.Error("meshweld accepted mode loose")
	}
}
