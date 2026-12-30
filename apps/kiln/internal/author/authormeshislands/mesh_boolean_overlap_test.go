package authormeshislands

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func overlapBox(t *testing.T, x, y, z float64, c cadcore.Vec3) *cadcore.PolyMesh {
	t.Helper()
	m, err := cadcore.Box(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	m.Transform(cadcore.Mat4Translate(c))
	return m
}

func TestPartsOverlap(t *testing.T) {
	parts := []*cadcore.PolyMesh{
		overlapBox(t, 1, 1, 1, cadcore.Vec3{}),
		overlapBox(t, 1, 1, 1, cadcore.Vec3{X: 1}),               // shares a face with the first
		overlapBox(t, 1, 1, 1, cadcore.Vec3{X: 1.5, Y: 0.25}),    // reaches into the second
		overlapBox(t, 0.2, 0.2, 0.2, cadcore.Vec3{X: 0.1}),       // lies inside the first
		overlapBox(t, 1, 1, 1, cadcore.Vec3{Y: 1 - 1e-6}),        // reaches into the first by a rounding error
		overlapBox(t, 0.1, 5, 0.1, cadcore.Vec3{X: 5}),           // crosses the next with no corner of either inside the other
		overlapBox(t, 5, 0.1, 0.1, cadcore.Vec3{X: 5}),           // crosses the one before
		overlapBox(t, 1, 1, 1, cadcore.Vec3{X: 1, Y: 1, Z: 2.5}), // on its own
	}
	want := [][2]int{{0, 3}, {1, 2}, {5, 6}}
	if got := partsOverlap(parts, booleanTouchDepth*8); !slices.Equal(got, want) {
		t.Errorf("overlapping pairs %v, want %v", got, want)
	}
}

// TestPartFillingNotchTouches has a part that fills a notch of another exactly only touch it, although the notch's edges and its innermost corner have more of the other around them than not.
func TestPartFillingNotchTouches(t *testing.T) {
	block, depth := overlapBox(t, 2, 2, 2, cadcore.Vec3{}), booleanTouchDepth*4
	for corner := range 8 {
		c := cadcore.Vec3{X: 0.5, Y: 0.5, Z: 0.5}
		if corner&1 != 0 {
			c.X = -c.X
		}
		if corner&2 != 0 {
			c.Y = -c.Y
		}
		if corner&4 != 0 {
			c.Z = -c.Z
		}
		fill := overlapBox(t, 1, 1, 1, c)
		notched, err := cadcore.Boolean(block, fill, cadcore.BoolSubtract)
		if err != nil {
			t.Fatal(err)
		}
		if got := partsOverlap([]*cadcore.PolyMesh{notched, fill}, depth); len(got) != 0 {
			t.Errorf("a box in the notch at %v: overlapping pairs %v, want none", c, got)
		}
		fill.Transform(cadcore.Mat4Translate(c.Scale(-0.01)))
		if got := partsOverlap([]*cadcore.PolyMesh{notched, fill}, depth); len(got) != 1 {
			t.Errorf("a box pushed through the notch at %v: overlapping pairs %v, want one", c, got)
		}
	}
}

// TestUniteOverlapping joins parts whose union would meet itself along an edge into solids side by side, and leaves nothing shared.
func TestUniteOverlapping(t *testing.T) {
	parts := []*cadcore.PolyMesh{
		overlapBox(t, 1, 1, 1, cadcore.Vec3{X: 0.5, Y: 0.5, Z: 0.5}),
		overlapBox(t, 1, 1, 1, cadcore.Vec3{X: 1.5, Y: 1.5, Z: 0.5}),
		overlapBox(t, 2, 2, 1, cadcore.Vec3{X: 1, Y: 1}),
	}
	depth := booleanTouchDepth * 4
	done, left := uniteOverlapping(parts, partsOverlap(parts, depth), depth)
	var volume float64
	for _, m := range done {
		topo := m.CheckTopology()
		if !topo.Watertight {
			t.Errorf("a solid is not closed: %+v", topo)
		}
		volume += topo.Volume
	}
	if left != 0 || math.Abs(volume-5) > 1e-9 || len(partsOverlap(done, depth)) != 0 {
		t.Errorf("%d solids of %v m3 with %d pairs left, want 5 m3 and none", len(done), volume, left)
	}
}

// TestBooleanReportsOverlapLeft has a boolean between parts that cannot be joined say so. No kernel can join boxes that each lack a side the other does not reach.
func TestBooleanReportsOverlapLeft(t *testing.T) {
	open := func(m *cadcore.PolyMesh, side float64) *cadcore.PolyMesh {
		m.Faces = slices.DeleteFunc(m.Faces, func(f cadcore.Face) bool {
			return !slices.ContainsFunc(f.Verts, func(v int) bool { return m.Verts[v].X != side })
		})
		return m
	}
	base := []*cadcore.PolyMesh{open(overlapBox(t, 2, 2, 2, cadcore.Vec3{}), -1), open(overlapBox(t, 2, 2, 2, cadcore.Vec3{X: 1, Y: 1, Z: 1}), 2)}
	cutter := []*cadcore.PolyMesh{overlapBox(t, 0.5, 0.5, 0.5, cadcore.Vec3{X: 9})}
	_, parts, _, overlaps, err := booleanShells(base, cutter, nil, MeshBooleanDifference, true)
	if err != nil || parts != 2 || overlaps != 1 {
		t.Fatalf("%d parts with %d overlaps, %v; want 2 with 1", parts, overlaps, err)
	}
	ds := BooleanWarnings(MeshBooleanReport{PartsOverlap: overlaps}, "base.glb")
	if len(ds) != 1 || ds[0].Code != diag.CodeBooleanPartsOverlap || ds[0].File != "base.glb" {
		t.Errorf("warnings %+v, want one of %s", ds, diag.CodeBooleanPartsOverlap)
	}
}
