package authoredgemark

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// grid is a flat cols x rows grid of unit quads in the XY plane starting at x0.
func grid(x0 float32, cols, rows int) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: x0 + float32(c), Y: float32(r)})
			m.UVs = append(m.UVs, math3d.Vec2{X: x0 + float32(c), Y: float32(r)})
		}
	}
	stride := uint32(cols + 1)
	for r := range rows {
		for c := range cols {
			i0 := uint32(r)*stride + uint32(c)
			m.Indices = append(m.Indices, i0, i0+1, i0+stride+1, i0, i0+stride+1, i0+stride)
		}
	}
	return m
}

// twoPartPlane is one drawable of two 2x2 grids meeting along x = 0, drawing materials left and right, moved by offset.
func twoPartPlane(left, right uint32, offset math3d.Vec3) *scenemodel.Built {
	node := scene3d.NewNode("plane")
	node.SetPosition(offset)
	d := &scenemodel.Drawable{Object: "plane", Node: node, Parts: []scenemodel.Part{
		{Mesh: grid(-2, 2, 2), MaterialID: left},
		{Mesh: grid(0, 2, 2), MaterialID: right},
	}}
	return &scenemodel.Built{Objects: map[string]*scene3d.Node{"plane": node}, Drawables: []*scenemodel.Drawable{d}}
}

func ptr[T any](v T) *T { return &v }

func mustSelect(t *testing.T, list string) Selection {
	t.Helper()
	sel, err := ParseSelection(list, nil)
	if err != nil {
		t.Fatal(err)
	}
	return sel
}

func TestMarkMaterialBoundaryInWorldSpace(t *testing.T) {
	b := twoPartPlane(0, 1, math3d.Vec3{Z: 3})
	rep, marks, err := MarkBuilt(b, mustSelect(t, "material"), Values{Sharp: ptr(true)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []edgemarks.Edge{
		{A: [3]float64{0, 0, 3}, B: [3]float64{0, 1, 3}, Mark: edgemarks.Mark{Sharp: true}},
		{A: [3]float64{0, 1, 3}, B: [3]float64{0, 2, 3}, Mark: edgemarks.Mark{Sharp: true}},
	}
	if rep.SelectedEdges != 2 || rep.SharpEdges != 2 || !slices.Equal(marks, want) {
		t.Fatalf("material boundary = %+v %+v, want %+v", rep, marks, want)
	}
	if _, _, err := MarkBuilt(twoPartPlane(0, 0, math3d.Vec3{}), mustSelect(t, "material"), Values{Sharp: ptr(true)}, nil); err == nil {
		t.Fatal("a material boundary on a one-material plane picked an edge")
	}
}

func TestMarkVertexGroupAndSeamBoundaries(t *testing.T) {
	b := twoPartPlane(0, 0, math3d.Vec3{})
	// The right part's vertices with x >= 1 form the group, so its boundary is the line x = 1.
	right := &b.Drawables[0].Parts[1]
	data := make([]float32, len(right.Mesh.Positions))
	for v, p := range right.Mesh.Positions {
		if p.X >= 1 {
			data[v] = 1
		}
	}
	right.Mesh.Custom = map[string]render3d.VertexAttribute{"_PANEL": {Format: render3d.VertexAttributeFloat, Components: 1, Data: data}}
	rep, marks, err := MarkBuilt(b, mustSelect(t, "vgroup:_PANEL"), Values{BevelWeight: ptr(0.5)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SelectedEdges != 2 || rep.BevelEdges != 2 {
		t.Fatalf("vertex group boundary = %+v", rep)
	}
	for _, e := range marks {
		if e.A[0] != 1 || e.B[0] != 1 || e.BevelWeight != 0.5 {
			t.Fatalf("vertex group boundary marked %+v, want edges on x = 1", e)
		}
	}
	if _, _, err := MarkBuilt(b, mustSelect(t, "vgroup:_MISSING"), Values{Crease: ptr(1.0)}, nil); err == nil {
		t.Fatal("a missing vertex group was accepted")
	}

	// The two parts' UVs differ along x = 0 only if they are offset there.
	for v := range right.Mesh.UVs {
		right.Mesh.UVs[v].Y += 5
	}
	rep, _, err = MarkBuilt(b, mustSelect(t, "seam"), Values{Crease: ptr(1.0)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SelectedEdges != 2 || rep.CreaseEdges != 2 {
		t.Fatalf("UV seam = %+v", rep)
	}
}

func TestMarkAngleRangeKeepsAndClearsMarks(t *testing.T) {
	cube := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5},
			{X: -0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5},
		},
		Indices: []uint32{4, 5, 6, 4, 6, 7, 1, 0, 3, 1, 3, 2, 5, 1, 2, 5, 2, 6, 0, 4, 7, 0, 7, 3, 7, 6, 2, 7, 2, 3, 0, 1, 5, 0, 5, 4},
	}
	node := scene3d.NewNode("cube")
	b := &scenemodel.Built{Objects: map[string]*scene3d.Node{"cube": node}, Drawables: []*scenemodel.Drawable{{Object: "cube", Node: node, Parts: []scenemodel.Part{{Mesh: cube}}}}}

	rep, marks, err := MarkBuilt(b, mustSelect(t, "angle:80-100"), Values{Crease: ptr(1.0), Sharp: ptr(true)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SelectedEdges != 12 || len(marks) != 12 {
		t.Fatalf("box edges = %+v, %d marks; want 12", rep, len(marks))
	}
	// The face diagonals are flat.
	if rep, _, _ := MarkBuilt(b, mustSelect(t, "angle:0-10"), Values{Sharp: ptr(true)}, nil); rep.SelectedEdges != 6 {
		t.Fatalf("flat diagonals = %d, want 6", rep.SelectedEdges)
	}
	// Clearing sharp on every box edge keeps the creases.
	rep, cleared, err := MarkBuilt(b, mustSelect(t, "angle:45"), Values{Sharp: ptr(false)}, marks)
	if err != nil {
		t.Fatal(err)
	}
	if rep.SharpEdges != 0 || rep.CreaseEdges != 12 || len(cleared) != 12 {
		t.Fatalf("after clearing sharp: %+v, %d marks", rep, len(cleared))
	}
	// A crease of 0 then drops the edges altogether.
	if _, none, err := MarkBuilt(b, mustSelect(t, "angle:45"), Values{Crease: ptr(0.0)}, cleared); err != nil || len(none) != 0 {
		t.Fatalf("after clearing creases: %d marks, %v", len(none), err)
	}
}

func TestMarkKeepsHiddenPartMarks(t *testing.T) {
	b := twoPartPlane(0, 1, math3d.Vec3{})
	hidden := scene3d.NewNode("hidden")
	hidden.Visible = false
	b.Objects["hidden"] = hidden
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{Object: "hidden", Node: hidden, Parts: []scenemodel.Part{{Mesh: grid(10, 1, 1)}}})
	kept := edgemarks.Edge{A: [3]float64{10, 0, 0}, B: [3]float64{11, 0, 0}, Mark: edgemarks.Mark{Crease: 1}}
	_, marks, err := MarkBuilt(b, mustSelect(t, "material"), Values{Sharp: ptr(true)}, []edgemarks.Edge{kept})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(marks, kept) {
		t.Fatalf("the hidden part's mark was dropped: %v", marks)
	}
}

func TestParseSelection(t *testing.T) {
	sel, err := ParseSelection(" material , seam, vgroup:Spine, angle:30, angle:10-20 ", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !sel.Sources.Material || !sel.Sources.Keep || !slices.Equal(sel.Sources.VGroups, []string{"Spine"}) || !slices.Equal(sel.Angles, [][2]float64{{30, 180}, {10, 20}}) {
		t.Fatalf("parsed %+v", sel)
	}
	for _, bad := range []string{"", "uv", "angle:", "angle:20-10", "angle:-5", "angle:200", "vgroup:", "edges:"} {
		if _, err := ParseSelection(bad, nil); err == nil {
			t.Errorf("ParseSelection(%q) was accepted", bad)
		}
	}
}
