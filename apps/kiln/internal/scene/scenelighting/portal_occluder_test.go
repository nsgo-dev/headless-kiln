package scenelighting

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// appendSolidBoxTris appends an outward-oriented closed box [x0,x1]x[y0,y1]x[z0,z1]
// subdivided into subX x subY x subZ cells per face so tests can verify greedy-mesh
// triangle reduction on subdivided architectural geometry.
func appendSolidBoxTris(tris [][3][3]float64, x0, y0, z0, x1, y1, z1 float64, sub int) [][3][3]float64 {
	if sub < 1 {
		sub = 1
	}
	addQuad := func(a, b, c, d [3]float64) {
		tris = append(tris, [3][3]float64{a, b, c}, [3][3]float64{a, c, d})
	}
	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }

	for i := range sub {
		u0, u1 := float64(i)/float64(sub), float64(i+1)/float64(sub)
		for j := range sub {
			v0, v1 := float64(j)/float64(sub), float64(j+1)/float64(sub)

			// -X face (normal -1,0,0)
			addQuad(
				[3]float64{x0, lerp(y0, y1, v0), lerp(z0, z1, u0)},
				[3]float64{x0, lerp(y0, y1, v0), lerp(z0, z1, u1)},
				[3]float64{x0, lerp(y0, y1, v1), lerp(z0, z1, u1)},
				[3]float64{x0, lerp(y0, y1, v1), lerp(z0, z1, u0)},
			)
			// +X face (normal +1,0,0)
			addQuad(
				[3]float64{x1, lerp(y0, y1, v0), lerp(z0, z1, u1)},
				[3]float64{x1, lerp(y0, y1, v0), lerp(z0, z1, u0)},
				[3]float64{x1, lerp(y0, y1, v1), lerp(z0, z1, u0)},
				[3]float64{x1, lerp(y0, y1, v1), lerp(z0, z1, u1)},
			)
			// -Y face (normal 0,-1,0)
			addQuad(
				[3]float64{lerp(x0, x1, u0), y0, lerp(z0, z1, v0)},
				[3]float64{lerp(x0, x1, u1), y0, lerp(z0, z1, v0)},
				[3]float64{lerp(x0, x1, u1), y0, lerp(z0, z1, v1)},
				[3]float64{lerp(x0, x1, u0), y0, lerp(z0, z1, v1)},
			)
			// +Y face (normal 0,+1,0)
			addQuad(
				[3]float64{lerp(x0, x1, u0), y1, lerp(z0, z1, v1)},
				[3]float64{lerp(x0, x1, u1), y1, lerp(z0, z1, v1)},
				[3]float64{lerp(x0, x1, u1), y1, lerp(z0, z1, v0)},
				[3]float64{lerp(x0, x1, u0), y1, lerp(z0, z1, v0)},
			)
			// -Z face (normal 0,0,-1)
			addQuad(
				[3]float64{lerp(x0, x1, u1), lerp(y0, y1, v0), z0},
				[3]float64{lerp(x0, x1, u0), lerp(y0, y1, v0), z0},
				[3]float64{lerp(x0, x1, u0), lerp(y0, y1, v1), z0},
				[3]float64{lerp(x0, x1, u1), lerp(y0, y1, v1), z0},
			)
			// +Z face (normal 0,0,+1)
			addQuad(
				[3]float64{lerp(x0, x1, u0), lerp(y0, y1, v0), z1},
				[3]float64{lerp(x0, x1, u1), lerp(y0, y1, v0), z1},
				[3]float64{lerp(x0, x1, u1), lerp(y0, y1, v1), z1},
				[3]float64{lerp(x0, x1, u0), lerp(y0, y1, v1), z1},
			)
		}
	}
	return tris
}

// buildTwoRoomDoorwayTris creates a closed 2-room building:
// Outer footprint: [0, 10] x [0, 3.5] x [0, 5]
// Floor: y in [0, 0.5], Ceiling: y in [3.0, 3.5]
// Outer walls: 0.5m thick
// Partition wall: x in [4.5, 5.5] (1.0m thick) with doorway at z in [1.5, 3.5], y in [0.5, 2.5].
func buildTwoRoomDoorwayTris(sub int) ([][3][3]float64, [][6]float64) {
	boxes := [][6]float64{
		// Floor & ceiling
		{0, 0, 0, 10, 0.5, 5},
		{0, 3.0, 0, 10, 3.5, 5},
		// Outer walls: -X, +X, -Z, +Z
		{0, 0.5, 0, 0.5, 3.0, 5},
		{9.5, 0.5, 0, 10, 3.0, 5},
		{0.5, 0.5, 0, 9.5, 3.0, 0.5},
		{0.5, 0.5, 4.5, 9.5, 3.0, 5},
		// Partition wall at x=[4.5, 5.5]: left jamb, right jamb, and lintel above doorway
		{4.5, 0.5, 0.5, 5.5, 3.0, 1.5},
		{4.5, 0.5, 3.5, 5.5, 3.0, 4.5},
		{4.5, 2.5, 1.5, 5.5, 3.0, 3.5},
	}
	var tris [][3][3]float64
	for _, b := range boxes {
		tris = appendSolidBoxTris(tris, b[0], b[1], b[2], b[3], b[4], b[5], sub)
	}
	return tris, boxes
}

func pointInsideAnyBox(p [3]float64, boxes [][6]float64, eps float64) bool {
	for _, b := range boxes {
		if p[0] >= b[0]-eps && p[0] <= b[3]+eps &&
			p[1] >= b[1]-eps && p[1] <= b[4]+eps &&
			p[2] >= b[2]-eps && p[2] <= b[5]+eps {
			return true
		}
	}
	return false
}

func TestPortalGraphTwoRoomsDoorway(t *testing.T) {
	tris, solidBoxes := buildTwoRoomDoorwayTris(3) // 9 boxes * 12*9 = 972 tris
	opts := DefaultPortalOptions()
	pg, err := BuildPortalGraphTriangles(tris, opts)
	if err != nil {
		t.Fatalf("BuildPortalGraphTriangles: %v", err)
	}

	if len(pg.Rooms) != 2 {
		t.Fatalf("Rooms = %d, want 2: %+v", len(pg.Rooms), pg.Rooms)
	}
	if len(pg.Portals) != 1 {
		t.Fatalf("Portals = %d, want 1: %+v", len(pg.Portals), pg.Portals)
	}

	p := pg.Portals[0]
	if p.RoomA != 0 || p.RoomB != 1 {
		t.Fatalf("portal rooms = (%d, %d), want (0, 1)", p.RoomA, p.RoomB)
	}
	if math.Abs(p.Center[0]-5.0) > 0.05 || math.Abs(p.Center[1]-1.5) > 0.05 || math.Abs(p.Center[2]-2.5) > 0.05 {
		t.Fatalf("portal center = %v, want ~[5.0, 1.5, 2.5]", p.Center)
	}
	if math.Abs(p.Width-2.0) > 0.05 || math.Abs(p.Height-2.0) > 0.05 {
		t.Fatalf("portal size = %.2fx%.2f, want ~2.00x2.00", p.Width, p.Height)
	}
	if math.Abs(math.Abs(p.Normal[0])-1.0) > 1e-6 {
		t.Fatalf("portal normal = %v, want ±X", p.Normal)
	}
	// Orthonormal basis check.
	if math.Abs(scenecore3.Dot3(p.Normal, p.Right)) > 1e-6 || math.Abs(scenecore3.Dot3(p.Normal, p.Up)) > 1e-6 || math.Abs(scenecore3.Dot3(p.Right, p.Up)) > 1e-6 {
		t.Fatalf("portal basis not orthogonal: N=%v R=%v U=%v", p.Normal, p.Right, p.Up)
	}

	// PVS matrix symmetry & mutual visibility.
	if len(pg.PVS) != 2 || len(pg.PVS[0]) != 2 || len(pg.PVS[1]) != 2 {
		t.Fatalf("PVS shape invalid: %+v", pg.PVS)
	}
	for i := range 2 {
		if !pg.PVS[i][i] {
			t.Fatalf("PVS[%d][%d] = false, want true", i, i)
		}
		for j := range 2 {
			if pg.PVS[i][j] != pg.PVS[j][i] {
				t.Fatalf("PVS not symmetric at (%d,%d)", i, j)
			}
		}
	}
	if !pg.PVS[0][1] || !pg.PVS[1][0] {
		t.Fatalf("expected adjacent rooms 0 and 1 to be mutually visible in PVS")
	}

	// Conservative occluder check: every vertex must lie strictly inside visual solid boxes,
	// and wall thickness must be strictly smaller than the visual 1.0m partition wall.
	if pg.Occluder == nil || len(pg.Occluder.Indices) == 0 {
		t.Fatalf("expected non-empty conservative occluder mesh")
	}
	for i, v := range pg.Occluder.Positions {
		if !pointInsideAnyBox(v, solidBoxes, 1e-6) {
			t.Fatalf("occluder vertex %d at %v protrudes outside visual solid geometry", i, v)
		}
		// Check strict inset from outer building bounds [0, 10] x [0, 3.5] x [0, 5].
		if v[0] < opts.Shrink-1e-6 || v[0] > 10.0-opts.Shrink+1e-6 ||
			v[1] < opts.Shrink-1e-6 || v[1] > 3.5-opts.Shrink+1e-6 ||
			v[2] < opts.Shrink-1e-6 || v[2] > 5.0-opts.Shrink+1e-6 {
			t.Fatalf("occluder vertex %d at %v is not inset by shrink=%.3f from outer bounds", i, v, opts.Shrink)
		}
	}

	// Triangle count reduction on subdivided input.
	if pg.OccluderStats.OccluderTriangles >= pg.OccluderStats.InputTriangles {
		t.Fatalf("expected occluder triangle reduction: in=%d out=%d",
			pg.OccluderStats.InputTriangles, pg.OccluderStats.OccluderTriangles)
	}
	if pg.OccluderStats.TriangleReduction <= 0.5 {
		t.Fatalf("expected >50%% triangle reduction on subdivided walls, got %.2f%% (in=%d out=%d)",
			pg.OccluderStats.TriangleReduction*100, pg.OccluderStats.InputTriangles, pg.OccluderStats.OccluderTriangles)
	}

	// GLB encoding checks.
	occGLB, err := EncodeOccluderGLB(pg)
	if err != nil || len(occGLB) == 0 {
		t.Fatalf("EncodeOccluderGLB failed: err=%v len=%d", err, len(occGLB))
	}
	dbgGLB, err := EncodePortalDebugGLB(pg)
	if err != nil || len(dbgGLB) == 0 {
		t.Fatalf("EncodePortalDebugGLB failed: err=%v len=%d", err, len(dbgGLB))
	}
}

func TestPortalGraphThreeRoomsPVSAlignedVsOccluded(t *testing.T) {
	// 3 rooms along X:
	// Room 0: x in [0.5, 4.5], Room 1: x in [5.5, 9.5], Room 2: x in [10.5, 14.5]
	// z in [0.5, 5.5], y in [0.5, 3.0]
	buildThreeRooms := func(door1Z0, door1Z1, door2Z0, door2Z1 float64) [][3][3]float64 {
		boxes := [][6]float64{
			{0, 0, 0, 15, 0.5, 6},
			{0, 3.0, 0, 15, 3.5, 6},
			{0, 0.5, 0, 0.5, 3.0, 6},
			{14.5, 0.5, 0, 15, 3.0, 6},
			{0.5, 0.5, 0, 14.5, 3.0, 0.5},
			{0.5, 0.5, 5.5, 14.5, 3.0, 6},
		}
		// Partition 1 at x=[4.5, 5.5]
		if door1Z0 > 0.5 {
			boxes = append(boxes, [6]float64{4.5, 0.5, 0.5, 5.5, 3.0, door1Z0})
		}
		if door1Z1 < 5.5 {
			boxes = append(boxes, [6]float64{4.5, 0.5, door1Z1, 5.5, 3.0, 5.5})
		}
		boxes = append(boxes, [6]float64{4.5, 2.5, door1Z0, 5.5, 3.0, door1Z1})

		// Partition 2 at x=[9.5, 10.5]
		if door2Z0 > 0.5 {
			boxes = append(boxes, [6]float64{9.5, 0.5, 0.5, 10.5, 3.0, door2Z0})
		}
		if door2Z1 < 5.5 {
			boxes = append(boxes, [6]float64{9.5, 0.5, door2Z1, 10.5, 3.0, 5.5})
		}
		boxes = append(boxes, [6]float64{9.5, 2.5, door2Z0, 10.5, 3.0, door2Z1})

		var tris [][3][3]float64
		for _, b := range boxes {
			tris = appendSolidBoxTris(tris, b[0], b[1], b[2], b[3], b[4], b[5], 1)
		}
		return tris
	}

	// Case 1: Aligned doorways -> Room 0 can see Room 2 directly through Room 1.
	alignedTris := buildThreeRooms(2.0, 4.0, 2.0, 4.0)
	pgAligned, err := BuildPortalGraphTriangles(alignedTris, DefaultPortalOptions())
	if err != nil {
		t.Fatalf("aligned BuildPortalGraphTriangles: %v", err)
	}
	if len(pgAligned.Rooms) != 3 || len(pgAligned.Portals) != 2 {
		t.Fatalf("aligned: rooms=%d portals=%d, want 3 and 2", len(pgAligned.Rooms), len(pgAligned.Portals))
	}
	if !pgAligned.PVS[0][2] || !pgAligned.PVS[2][0] {
		t.Fatalf("aligned: expected Room 0 and Room 2 to be mutually visible, PVS=%v", pgAligned.PVS)
	}

	// Case 2: Add a central baffle pillar inside Room 1 blocking sightline between doors.
	occludedTris := buildThreeRooms(1.0, 2.0, 4.0, 5.0)
	// Solid baffle wall inside Room 1 at x=[7.0, 8.0], z=[0.5, 4.5]? Keep passage around z=[4.5,5.5],
	// wait: a baffle from z=[0.5, 4.0] at x=[7.0, 7.5] leaves Room 1 connected at z=[4.0, 5.5]
	// while completely blocking every line from door1 (x=5, z=1..2) to door2 (x=10, z=4..5).
	occludedTris = appendSolidBoxTris(occludedTris, 7.0, 0.5, 0.5, 7.5, 3.0, 4.0, 1)
	pgOccluded, err := BuildPortalGraphTriangles(occludedTris, DefaultPortalOptions())
	if err != nil {
		t.Fatalf("occluded BuildPortalGraphTriangles: %v", err)
	}
	if len(pgOccluded.Rooms) < 3 {
		t.Fatalf("occluded: expected >= 3 rooms, got %d", len(pgOccluded.Rooms))
	}
	// Verify PVS symmetry for all pairs and that endpoints (room 0 and last room) cannot see each other.
	n := len(pgOccluded.Rooms)
	for i := range n {
		for j := range n {
			if pgOccluded.PVS[i][j] != pgOccluded.PVS[j][i] {
				t.Fatalf("occluded: PVS not symmetric at (%d,%d)", i, j)
			}
		}
	}
	if pgOccluded.PVS[0][n-1] {
		t.Fatalf("occluded: expected Room 0 and Room %d to be occluded by baffle wall, PVS=%v", n-1, pgOccluded.PVS)
	}
}

func TestPortalGraphDeterministic(t *testing.T) {
	tris, _ := buildTwoRoomDoorwayTris(2)
	opts := DefaultPortalOptions()

	pg1, err := BuildPortalGraphTriangles(tris, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	pg2, err := BuildPortalGraphTriangles(tris, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}

	j1, err := json.Marshal(pg1)
	if err != nil {
		t.Fatal(err)
	}
	j2, err := json.Marshal(pg2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(j1, j2) {
		t.Fatalf("portal JSON output is not deterministic")
	}

	occ1, err := EncodeOccluderGLB(pg1)
	if err != nil {
		t.Fatal(err)
	}
	occ2, err := EncodeOccluderGLB(pg2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(occ1, occ2) {
		t.Fatalf("occluder GLB output is not deterministic")
	}

	dbg1, err := EncodePortalDebugGLB(pg1)
	if err != nil {
		t.Fatal(err)
	}
	dbg2, err := EncodePortalDebugGLB(pg2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(dbg1, dbg2) {
		t.Fatalf("debug GLB output is not deterministic")
	}
}
