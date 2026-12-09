package meshrepair

import (
	"math"
	"testing"
)

// cubeFaces are the six outward quads of the unit cube, by corner index (bit 0 x, bit 1 y, bit 2 z).
var cubeFaces = [6][4]int{
	{0, 2, 3, 1}, // -z
	{4, 5, 7, 6}, // +z
	{0, 1, 5, 4}, // -y
	{2, 6, 7, 3}, // +y
	{0, 4, 6, 2}, // -x
	{1, 3, 7, 5}, // +x
}

func corner(i int) [3]float64 {
	return [3]float64{float64(i & 1), float64(i >> 1 & 1), float64(i >> 2 & 1)}
}

// soupCube writes the cube's faces except skip as a triangle soup, three new vertices per triangle as an STL file stores them.
func soupCube(skip ...int) ([][3]float64, [][3]int32) {
	var verts [][3]float64
	var tris [][3]int32
	for fi, f := range cubeFaces {
		if contains(skip, fi) {
			continue
		}
		for _, t := range [][3]int{{f[0], f[1], f[2]}, {f[0], f[2], f[3]}} {
			n := int32(len(verts))
			for _, c := range t {
				verts = append(verts, corner(c))
			}
			tris = append(tris, [3]int32{n, n + 1, n + 2})
		}
	}
	return verts, tris
}

func contains(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func volume(r Result) float64 {
	v := 0.0
	for _, t := range r.Tris {
		v += signedVolume(r.Verts[t.V[0]], r.Verts[t.V[1]], r.Verts[t.V[2]])
	}
	return v
}

func TestRepairClosesOpenBox(t *testing.T) {
	verts, tris := soupCube(3)
	// Flip one wall, nudge a vertex inside the tolerance, and add a duplicate and a degenerate triangle.
	tris[0][1], tris[0][2] = tris[0][2], tris[0][1]
	tris[1][1], tris[1][2] = tris[1][2], tris[1][1]
	verts[3][0] += 1e-7
	tris = append(tris, tris[4], [3]int32{0, 0, 1})
	r := Repair(verts, tris, 1e-5)
	if !r.Closed() {
		t.Fatalf("repaired box is open: %+v", r.Report)
	}
	if r.HolesFilled != 1 || r.FillTriangles != 2 || r.DuplicateTriangles != 1 || r.DegenerateTriangles != 1 || r.FlippedTriangles != 2 || r.WeldedVertices != 1 {
		t.Errorf("report = %+v", r.Report)
	}
	if v := volume(r); math.Abs(v-1) > 1e-6 {
		t.Errorf("volume = %v, want 1", v)
	}
}

func TestRepairTurnsInsideOutBoxOutward(t *testing.T) {
	verts, tris := soupCube()
	for i := range tris {
		tris[i][1], tris[i][2] = tris[i][2], tris[i][1]
	}
	r := Repair(verts, tris, 0)
	if !r.Closed() || r.FlippedTriangles != 12 || math.Abs(volume(r)-1) > 1e-9 {
		t.Errorf("report = %+v, volume %v", r.Report, volume(r))
	}
}

func TestRepairFansNonPlanarHole(t *testing.T) {
	verts, tris := soupCube(1, 5)
	r := Repair(verts, tris, 0)
	if !r.Closed() || r.HolesFilled != 1 || r.FillTriangles != 6 || volume(r) <= 0 {
		t.Errorf("report = %+v, volume %v", r.Report, volume(r))
	}
}

func TestRepairLeavesSheetAndNonManifoldEdges(t *testing.T) {
	sheet := [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}}
	r := Repair(sheet, [][3]int32{{0, 1, 2}, {0, 2, 3}}, 0)
	if r.HolesFilled != 0 || r.BoundaryEdges != 4 {
		t.Errorf("sheet report = %+v", r.Report)
	}
	fins := [][3]float64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}}
	r = Repair(fins, [][3]int32{{0, 1, 2}, {1, 0, 3}, {0, 1, 4}}, 0)
	if r.Closed() || r.NonManifoldEdges != 1 {
		t.Errorf("fin report = %+v", r.Report)
	}
}
