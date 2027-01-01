package authormeshislands

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func cutCorner(t *testing.T, base, cutter *sceneclothedit1.Scene) *sceneclothedit1.Scene {
	t.Helper()
	res, rep, err := ApplyMeshBoolean(base, cutter, MeshBooleanOptions{
		Op: MeshBooleanDifference, Offset: [3]float64{1, 1, 1}, AutoUV: true, RecalcNormals: true, RepairInputs: true, Name: "cut",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Watertight || math.Abs(rep.ResultVolume-7) > 1e-3 {
		t.Fatalf("watertight %v with volume %v, want a closed 7", rep.Watertight, rep.ResultVolume)
	}
	return res
}

// TestMeshBooleanKeepsPolygons cuts a corner off a cube of quads: three faces are untouched, three lose a corner and become L-shaped hexagons, and the notch has three quads.
func TestMeshBooleanKeepsPolygons(t *testing.T) {
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	res := cutCorner(t, makeTestBoxScene(t, "base", "a", 2, 2, 2, white), makeTestBoxScene(t, "cutter", "b", 2, 2, 2, white))
	var got []int
	for _, d := range res.Built.Drawables {
		for i := range d.Parts {
			meshfaces.Each(&d.Parts[i].Mesh, func(corners []uint32) { got = append(got, len(corners)) })
		}
	}
	slices.Sort(got)
	if want := []int{4, 4, 4, 4, 4, 4, 6, 6, 6}; !slices.Equal(got, want) {
		t.Fatalf("faces of %v corners, want %v", got, want)
	}
}

// TestMeshBooleanWithoutPolygonsListsNone cuts the same corner off triangles, whose result must not claim polygons.
func TestMeshBooleanWithoutPolygonsListsNone(t *testing.T) {
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	base, cutter := makeTestBoxScene(t, "base", "a", 2, 2, 2, white), makeTestBoxScene(t, "cutter", "b", 2, 2, 2, white)
	for _, sc := range []*sceneclothedit1.Scene{base, cutter} {
		for _, d := range sc.Built.Drawables {
			for i := range d.Parts {
				d.Parts[i].Mesh.Faces = nil
			}
		}
	}
	for _, d := range cutCorner(t, base, cutter).Built.Drawables {
		for i := range d.Parts {
			if n := meshfaces.Read(&d.Parts[i].Mesh).Polygons; n > 0 {
				t.Errorf("part %d lists %d polygons of a mesh of triangles", i, n)
			}
		}
	}
}

// TestMeshBooleanKeepsVertexColors paints the base from black at x = -1 to red at x = 1: what is left of it must still follow the ramp, also at the corners the cut made.
func TestMeshBooleanKeepsVertexColors(t *testing.T) {
	white := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	base := makeTestBoxScene(t, "base", "a", 2, 2, 2, white)
	for _, d := range base.Built.Drawables {
		for i := range d.Parts {
			m := &d.Parts[i].Mesh
			for _, p := range m.Positions {
				d.Parts[i].VertexColors = append(d.Parts[i].VertexColors, math3d.Vec4{X: (p.X + 1) / 2, W: 1})
			}
		}
	}
	res := cutCorner(t, base, makeTestBoxScene(t, "cutter", "b", 2, 2, 2, white))
	checked := 0
	for _, d := range res.Built.Drawables {
		for _, p := range d.Parts {
			if res.MaterialNames[p.MaterialID] == "b" {
				continue
			}
			if len(p.VertexColors) != len(p.Mesh.Positions) {
				t.Fatalf("%d colours for %d vertices", len(p.VertexColors), len(p.Mesh.Positions))
			}
			for v, c := range p.VertexColors {
				if c.Y > 0 {
					continue
				}
				checked++
				if x := p.Mesh.Positions[v].X; math.Abs(float64(c.X-(x+1)/2)) > 1e-3 {
					t.Errorf("vertex at x = %v has red %v, want %v", x, c.X, (x+1)/2)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no vertex of the base kept its colour")
	}
}
