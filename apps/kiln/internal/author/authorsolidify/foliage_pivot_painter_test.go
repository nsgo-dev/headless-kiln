package authorsolidify

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func ppAppendBox(m *render3d.Mesh, lo, hi [3]float32) {
	base := uint32(len(m.Positions))
	for i := range 8 {
		p := math3d.Vec3{X: lo[0], Y: lo[1], Z: lo[2]}
		if i&1 != 0 {
			p.X = hi[0]
		}
		if i&2 != 0 {
			p.Y = hi[1]
		}
		if i&4 != 0 {
			p.Z = hi[2]
		}
		m.Positions = append(m.Positions, p)
	}
	for _, f := range [][4]uint32{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
		m.Indices = append(m.Indices, base+f[0], base+f[1], base+f[2], base+f[0], base+f[2], base+f[3])
	}
}

func ppAppendLeaf(m *render3d.Mesh, x, y float32) {
	base := uint32(len(m.Positions))
	m.Positions = append(m.Positions,
		math3d.Vec3{X: x, Y: y, Z: -0.05}, math3d.Vec3{X: x, Y: y, Z: 0.05},
		math3d.Vec3{X: x, Y: y + 0.4, Z: 0.05}, math3d.Vec3{X: x, Y: y + 0.4, Z: -0.05})
	m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
}

// makePivotPainterTree builds a trunk, two branches flush on its sides and two leaves standing on each branch, split over two parts.
func makePivotPainterTree() *scenemodel.Built {
	var wood, leaves render3d.Mesh
	ppAppendBox(&wood, [3]float32{-0.1, 0, -0.1}, [3]float32{0.1, 4, 0.1})
	ppAppendBox(&wood, [3]float32{0.1, 2.9, -0.05}, [3]float32{1.6, 3.1, 0.05})
	ppAppendBox(&wood, [3]float32{-1.6, 1.9, -0.05}, [3]float32{-0.1, 2.1, 0.05})
	ppAppendLeaf(&leaves, 0.6, 3.1)
	ppAppendLeaf(&leaves, 1.4, 3.1)
	ppAppendLeaf(&leaves, -0.6, 2.1)
	ppAppendLeaf(&leaves, -1.4, 2.1)
	node := scene3d.NewNode("tree")
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{
			Object: "tree",
			Node:   node,
			Parts:  []scenemodel.Part{{Mesh: wood}, {Mesh: leaves}},
		}},
		Objects: map[string]*scene3d.Node{"tree": node},
	}
}

func TestPivotPainterHierarchyPivotsAndAxes(t *testing.T) {
	b := makePivotPainterTree()
	rep, err := BakeFoliageWind(b, FoliageWindOptions{PivotPainter: true})
	if err != nil {
		t.Fatal(err)
	}
	pp := rep.PivotPainter
	if pp == nil || len(pp.Elements) != 7 {
		t.Fatalf("pivot painter report = %+v, want 7 elements", pp)
	}
	if pp.Width != 3 || pp.Height != 3 || pp.MaxDepth != 2 {
		t.Fatalf("texture %dx%d depth %d, want 3x3 depth 2", pp.Width, pp.Height, pp.MaxDepth)
	}

	want := []struct {
		parent, depth int
		pivot, axis   [3]float64
		extent        float64
	}{
		{0, 0, [3]float64{0, 0, 0}, [3]float64{0, 1, 0}, 4},
		{0, 1, [3]float64{0.1, 3, 0}, [3]float64{1, 0, 0}, 1.5},
		{0, 1, [3]float64{-0.1, 2, 0}, [3]float64{-1, 0, 0}, 1.5},
		{1, 2, [3]float64{0.6, 3.1, 0}, [3]float64{0, 1, 0}, 0.4},
		{1, 2, [3]float64{1.4, 3.1, 0}, [3]float64{0, 1, 0}, 0.4},
		{2, 2, [3]float64{-0.6, 2.1, 0}, [3]float64{0, 1, 0}, 0.4},
		{2, 2, [3]float64{-1.4, 2.1, 0}, [3]float64{0, 1, 0}, 0.4},
	}
	for i, w := range want {
		el := pp.Elements[i]
		if el.Parent != w.parent || el.Depth != w.depth {
			t.Errorf("element %d parent/depth = %d/%d, want %d/%d", i, el.Parent, el.Depth, w.parent, w.depth)
		}
		for k := range 3 {
			if math.Abs(el.Pivot[k]-w.pivot[k]) > 1e-4 {
				t.Errorf("element %d pivot = %v, want %v", i, el.Pivot, w.pivot)
				break
			}
		}
		dot := el.XAxis[0]*w.axis[0] + el.XAxis[1]*w.axis[1] + el.XAxis[2]*w.axis[2]
		if dot < 0.9999 {
			t.Errorf("element %d X axis = %v, want along %v", i, el.XAxis, w.axis)
		}
		if math.Abs(el.Extent-w.extent) > 1e-4 {
			t.Errorf("element %d extent = %v, want %v", i, el.Extent, w.extent)
		}
	}

	// Every vertex's TEXCOORD_1 decodes to its element: part 0 holds the trunk and branches (8 vertices each), part 1 the leaves (4 each).
	for pi, per := range []int{8, 4} {
		m := b.Drawables[0].Parts[pi].Mesh
		if len(m.UV2s) != len(m.Positions) {
			t.Fatalf("part %d has %d UV2s for %d positions", pi, len(m.UV2s), len(m.Positions))
		}
		for vi, uv := range m.UV2s {
			wantEl := vi / per
			if pi == 1 {
				wantEl += 3
			}
			if got := PivotPainterIndex(uv, pp.Width, pp.Height); got != wantEl {
				t.Errorf("part %d vertex %d UV %v decodes to %d, want %d", pi, vi, uv, got, wantEl)
			}
		}
	}

	// The textures survive a half-float EXR round trip with the parent index intact.
	var buf bytes.Buffer
	if err := mediaexr.EncodeEXR(&buf, pp.PivotPos); err != nil {
		t.Fatal(err)
	}
	img, err := mediaexr.DecodeEXR(&buf)
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range want {
		px := img.At(i%pp.Width, i/pp.Width)
		if got := PivotPainterFloatAsInt(px[3]); got != w.parent {
			t.Errorf("element %d texture parent = %d, want %d", i, got, w.parent)
		}
		for k := range 3 {
			if math.Abs(float64(px[k])-w.pivot[k]) > 2e-3 {
				t.Errorf("element %d texture pivot = %v, want %v", i, px, w.pivot)
				break
			}
		}
		xv := pp.XVector.At(i%pp.Width, i/pp.Width)
		if math.Abs(float64(xv[3])-w.extent) > 1e-4 {
			t.Errorf("element %d texture extent = %v, want %v", i, xv[3], w.extent)
		}
	}

	again, err := BakeFoliageWind(makePivotPainterTree(), FoliageWindOptions{PivotPainter: true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(again.PivotPainter.PivotPos.Pix, pp.PivotPos.Pix) || !slices.Equal(again.PivotPainter.XVector.Pix, pp.XVector.Pix) {
		t.Error("pivot painter textures differ between identical runs")
	}
}

func TestPivotPainterOffLeavesTexcoord1Alone(t *testing.T) {
	b := makePivotPainterTree()
	rep, err := BakeFoliageWind(b, FoliageWindOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.PivotPainter != nil {
		t.Fatal("pivot painter report present without the option")
	}
	for _, p := range b.Drawables[0].Parts {
		if len(p.Mesh.UV2s) != 0 {
			t.Fatal("TEXCOORD_1 written without the option")
		}
	}
	if _, err := BakeFoliageWind(makePivotPainterTree(), FoliageWindOptions{PivotPainter: true, BakePivot: true}); err == nil {
		t.Fatal("pivot painter with bake-pivot accepted")
	}
}

func TestPivotPainterIntAsFloatRoundTrip(t *testing.T) {
	for _, i := range []int{0, 1, 7, 1023, 30719} {
		if got := PivotPainterFloatAsInt(PivotPainterIntAsFloat(i)); got != i {
			t.Errorf("index %d round-trips to %d", i, got)
		}
	}
}
