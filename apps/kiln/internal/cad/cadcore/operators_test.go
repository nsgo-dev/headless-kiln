package cadcore

import (
	"math"
	"testing"
)

func TestSemanticSelectors(t *testing.T) {
	box, err := Box(2, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	box.SetDefaultMaterial("steel")

	// Edge selectors on box (12 total edges: 4 top_rim, 4 bottom_rim, 4 vertical).
	if got := len(box.SelectEdges(EdgeSelector{Kind: "all"})); got != 12 {
		t.Fatalf("box all edges = %d, want 12", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "sharp"})); got != 12 {
		t.Fatalf("box sharp edges = %d, want 12", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "vertical"})); got != 4 {
		t.Fatalf("box vertical edges = %d, want 4", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "horizontal"})); got != 8 {
		t.Fatalf("box horizontal edges = %d, want 8", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "top_rim"})); got != 4 {
		t.Fatalf("box top_rim edges = %d, want 4", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "bottom_rim"})); got != 4 {
		t.Fatalf("box bottom_rim edges = %d, want 4", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "outer_rim"})); got != 8 {
		t.Fatalf("box outer_rim edges = %d, want 8", got)
	}
	// Axis + region filter.
	if got := len(box.SelectEdges(EdgeSelector{Kind: "horizontal", Axis: "x"})); got != 4 {
		t.Fatalf("box horizontal axis=x edges = %d, want 4", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{
		Kind: "all",
		Region: RegionFilter{
			HasMin: [3]bool{false, true, false},
			Min:    Vec3{0, 0.25, 0},
		},
	})); got != 4 {
		t.Fatalf("box region y>=0.25 edges = %d, want 4", got)
	}
	// Union selector.
	if got := len(box.SelectEdges(EdgeSelector{
		Union: []EdgeSelector{{Kind: "top_rim"}, {Kind: "vertical"}},
	})); got != 8 {
		t.Fatalf("box union(top_rim, vertical) = %d, want 8", got)
	}

	// Pipe outer_rim must exclude inner cavity edges.
	pipe, err := Pipe(1.0, 0.7, 2.0, 16)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(pipe.SelectEdges(EdgeSelector{Kind: "outer_rim"})); got != 32 {
		t.Fatalf("pipe outer_rim = %d, want 32 (16 top + 16 bottom outer only)", got)
	}

	// Face selectors on box.
	if got := len(box.SelectFaces(FaceSelector{Kind: "all"})); got != 6 {
		t.Fatalf("box all faces = %d, want 6", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "top"})); got != 1 {
		t.Fatalf("box top faces = %d, want 1", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "bottom"})); got != 1 {
		t.Fatalf("box bottom faces = %d, want 1", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "sides"})); got != 4 {
		t.Fatalf("box sides faces = %d, want 4", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "cap"})); got != 2 {
		t.Fatalf("box cap faces = %d, want 2", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "planar"})); got != 6 {
		t.Fatalf("box planar faces = %d, want 6", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "all", Material: "steel"})); got != 6 {
		t.Fatalf("box material=steel faces = %d, want 6", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "all", Material: "brass"})); got != 0 {
		t.Fatalf("box material=brass faces = %d, want 0", got)
	}
}

func TestSpatialAndCraftsmanshipDiagnostics(t *testing.T) {
	base, _ := Box(1, 1, 1)

	// Flush contact (top of base at y=0.5, bottom of topBox at y=0.5).
	flushTop, _ := Box(1, 1, 1)
	flushTop.Translate(Vec3{0, 1.0, 0})
	st, dist := ClassifyPair(base, flushTop, 1e-4, 2e-3)
	if st != ContactTouching || dist > 1e-6 {
		t.Fatalf("flush pair = (%s, %g), want (CONTACT, ~0)", st, dist)
	}

	// Volumetric intersection (overlap by 0.2).
	overlap, _ := Box(1, 1, 1)
	overlap.Translate(Vec3{0, 0.8, 0})
	st, dist = ClassifyPair(base, overlap, 1e-4, 2e-3)
	if st != ContactIntersecting || dist != 0 {
		t.Fatalf("overlapping pair = (%s, %g), want (INTERSECTING, 0)", st, dist)
	}

	// Near gap (1 mm = 0.001 m).
	nearGap, _ := Box(1, 1, 1)
	nearGap.Translate(Vec3{0, 1.001, 0})
	st, dist = ClassifyPair(base, nearGap, 1e-4, 2e-3)
	if st != ContactNearGap || math.Abs(dist-0.001) > 1e-5 {
		t.Fatalf("near-gap pair = (%s, %g), want (NEAR_GAP, 0.001)", st, dist)
	}

	// Disjoint (0.05 m).
	disjoint, _ := Box(1, 1, 1)
	disjoint.Translate(Vec3{0, 1.05, 0})
	st, dist = ClassifyPair(base, disjoint, 1e-4, 2e-3)
	if st != ContactDisjoint || math.Abs(dist-0.05) > 1e-5 {
		t.Fatalf("disjoint pair = (%s, %g), want (DISJOINT, 0.05)", st, dist)
	}

	// 2D Cross-section of a Pipe: 2 loops, exact polygonal annular area.
	pipe, _ := Pipe(1.0, 0.5, 2.0, 32)
	cs, err := CrossSection(pipe, "y", 0.0)
	if err != nil {
		t.Fatalf("CrossSection pipe failed: %v", err)
	}
	if cs.LoopCount != 2 {
		t.Fatalf("pipe cross-section loops = %d, want 2", cs.LoopCount)
	}
	wantPipeArea := pipe.CheckTopology().Volume / 2.0
	if math.Abs(cs.Area-wantPipeArea) > 1e-4 {
		t.Fatalf("pipe cross-section area = %g, want %g", cs.Area, wantPipeArea)
	}
}
