package authoruv

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeTestBuiltQuads builds a single-object Built scene containing one indexed mesh
// made of independent quads (4 vertices, 2 triangles per quad). Each quad forms its
// own UV island because its vertex indices are disjoint from other quads.
func makeTestBuiltQuads(name string, quads [][4][2]float32, worldSizes []float32) *scenemodel.Built {
	var (
		positions []math3d.Vec3
		normals   []math3d.Vec3
		uvs       []math3d.Vec2
		indices   []uint32
	)
	for qi, q := range quads {
		sz := float32(1.0)
		if qi < len(worldSizes) && worldSizes[qi] > 0 {
			sz = worldSizes[qi]
		}
		base := uint32(len(positions))
		z := float32(qi) * 2.0
		positions = append(positions,
			math3d.Vec3{X: 0, Y: 0, Z: z},
			math3d.Vec3{X: sz, Y: 0, Z: z},
			math3d.Vec3{X: sz, Y: sz, Z: z},
			math3d.Vec3{X: 0, Y: sz, Z: z},
		)
		for range 4 {
			normals = append(normals, math3d.Vec3{X: 0, Y: 0, Z: 1})
		}
		for k := range 4 {
			uvs = append(uvs, math3d.Vec2{X: q[k][0], Y: q[k][1]})
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	node := scene3d.NewNode(name)
	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	return &scenemodel.Built{
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Object: name,
				Node:   node,
				Parts:  []scenemodel.Part{{Mesh: mesh}},
			},
		},
	}
}

func TestDetectUVOverlaps(t *testing.T) {
	// Case 1: Two overlapping quads.
	overlapping := makeTestBuiltQuads("overlap", [][4][2]float32{
		{{0.1, 0.1}, {0.6, 0.1}, {0.6, 0.6}, {0.1, 0.6}},
		{{0.4, 0.4}, {0.9, 0.4}, {0.9, 0.9}, {0.4, 0.9}},
	}, nil)
	rep, err := DetectBuiltUVOverlaps(overlapping, "", 0)
	if err != nil {
		t.Fatalf("DetectBuiltUVOverlaps(overlapping): %v", err)
	}
	if rep.Islands != 2 {
		t.Fatalf("islands = %d, want 2", rep.Islands)
	}
	if rep.OverlappingTriangles == 0 || len(rep.OverlappingPairs) != 1 {
		t.Fatalf("expected overlapping pair, got %+v", rep)
	}
	if rep.OverlappingPairs[0].IslandA != 0 || rep.OverlappingPairs[0].IslandB != 1 {
		t.Errorf("unexpected pair: %+v", rep.OverlappingPairs[0])
	}

	// Case 2: Identically stacked quads (like a default cube's 6 faces mapped to [0,1]^2).
	stacked := makeTestBuiltQuads("stacked", [][4][2]float32{
		{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
	}, nil)
	repStacked, err := DetectBuiltUVOverlaps(stacked, "", 0)
	if err != nil {
		t.Fatalf("DetectBuiltUVOverlaps(stacked): %v", err)
	}
	if repStacked.Islands != 2 || repStacked.OverlappingTriangles == 0 {
		t.Fatalf("stacked quads should be 2 overlapping islands, got %+v", repStacked)
	}

	// Case 3: Non-overlapping quads (including edge-touching).
	touching := makeTestBuiltQuads("touching", [][4][2]float32{
		{{0.1, 0.1}, {0.5, 0.1}, {0.5, 0.5}, {0.1, 0.5}},
		{{0.5, 0.1}, {0.9, 0.1}, {0.9, 0.5}, {0.5, 0.5}},
	}, nil)
	repTouch, err := DetectBuiltUVOverlaps(touching, "", 0)
	if err != nil {
		t.Fatalf("DetectBuiltUVOverlaps(touching): %v", err)
	}
	if repTouch.Islands != 2 || repTouch.OverlappingTriangles != 0 || len(repTouch.OverlappingPairs) != 0 {
		t.Fatalf("edge-touching islands should report 0 overlaps, got %+v", repTouch)
	}
}

func TestFixUVOverlapsReducesToZeroAndPreservesDensity(t *testing.T) {
	// Two stacked quads with different world sizes (1m vs 2m).
	b := makeTestBuiltQuads("props", [][4][2]float32{
		{{0.0, 0.0}, {1.0, 0.0}, {1.0, 1.0}, {0.0, 1.0}},
		{{0.0, 0.0}, {1.0, 0.0}, {1.0, 1.0}, {0.0, 1.0}},
		{{0.2, 0.2}, {0.8, 0.2}, {0.8, 0.8}, {0.2, 0.8}},
	}, []float32{1.0, 2.0, 1.0})

	rep, err := FixBuiltUVOverlaps(b, "", UVOverlapFixOptions{
		Size:   1024,
		Margin: 8,
	})
	if err != nil {
		t.Fatalf("FixBuiltUVOverlaps: %v", err)
	}
	if !rep.Fixed {
		t.Fatalf("expected Fixed=true, got %+v", rep)
	}
	if rep.OverlapsBefore == 0 {
		t.Fatalf("expected OverlapsBefore > 0, got %+v", rep)
	}
	if rep.OverlapsAfter != 0 || len(rep.PairsAfter) != 0 {
		t.Fatalf("expected 0 overlaps after fix, got %+v", rep)
	}

	// Re-check overlap detection independently.
	det, err := DetectBuiltUVOverlaps(b, "", 0)
	if err != nil {
		t.Fatalf("DetectBuiltUVOverlaps after fix: %v", err)
	}
	if det.OverlappingTriangles != 0 {
		t.Fatalf("expected 0 overlaps on re-detection, got %+v", det)
	}

	// Verify margin audit passes at 8px (allowing small float32 rounding tolerance).
	mRep, err := AuditBuiltUVMargins(b, "", UVMarginAuditOptions{
		TexSize:     1024,
		MinGutterPx: 7.5,
	})
	if err != nil {
		t.Fatalf("AuditBuiltUVMargins after fix: %v", err)
	}
	if !mRep.Passed {
		t.Fatalf("expected margin audit to pass after fix with margin 8, got %+v", mRep)
	}

	// Verify relative texel density: quad 1 (2m x 2m) should have ~4x UV area of quad 0 (1m x 1m).
	islands, err := extractBuiltUVIslands(b, "", 0)
	if err != nil {
		t.Fatalf("extractBuiltUVIslands: %v", err)
	}
	ratio := islands[1].uvArea / islands[0].uvArea
	if math.Abs(ratio-4.0) > 0.15 {
		t.Errorf("UV area ratio of 2m quad to 1m quad = %.3f, want ~4.0", ratio)
	}

	// Second call should be a no-op.
	rep2, err := FixBuiltUVOverlaps(b, "", UVOverlapFixOptions{Size: 1024, Margin: 8})
	if err != nil {
		t.Fatalf("second FixBuiltUVOverlaps: %v", err)
	}
	if rep2.Fixed || rep2.OverlapsBefore != 0 || rep2.OverlapsAfter != 0 {
		t.Errorf("second fix should be no-op, got %+v", rep2)
	}
}

func TestAlignBuiltUVIslands45DegreeRectangle(t *testing.T) {
	// Build a 45-degree rotated rectangle centered at (0.5, 0.5) with width 0.4, height 0.1.
	cx, cy := 0.5, 0.5
	hw, hh := 0.2, 0.05
	angle := math.Pi / 4.0 // 45 degrees
	cosA, sinA := math.Cos(angle), math.Sin(angle)
	corners := [4][2]float64{
		{-hw, -hh},
		{hw, -hh},
		{hw, hh},
		{-hw, hh},
	}
	var quad [4][2]float32
	for i, c := range corners {
		u := cx + cosA*c[0] - sinA*c[1]
		v := cy + sinA*c[0] + cosA*c[1]
		quad[i] = [2]float32{float32(u), float32(v)}
	}
	b := makeTestBuiltQuads("diag", [][4][2]float32{quad}, nil)

	rep, err := AlignBuiltUVIslands(b, "", UVAlignOptions{})
	if err != nil {
		t.Fatalf("AlignBuiltUVIslands: %v", err)
	}
	if rep.Islands != 1 || rep.AlignedIslands != 1 || len(rep.Details) != 1 {
		t.Fatalf("unexpected align report: %+v", rep)
	}
	d := rep.Details[0]
	if math.Abs(math.Abs(d.AngleDeg)-45.0) > 0.1 {
		t.Errorf("expected ~45 deg alignment rotation, got %.4f deg", d.AngleDeg)
	}
	if !(d.BBoxAreaAfter < d.BBoxAreaBefore*0.5) {
		t.Errorf("expected bbox area to shrink sharply after aligning 45-deg rect: before=%.4f after=%.4f", d.BBoxAreaBefore, d.BBoxAreaAfter)
	}

	// Verify resulting UVs are axis-aligned and centered at (0.5, 0.5).
	uvs := b.Drawables[0].Parts[0].Mesh.UVs
	minU, maxU := float64(uvs[0].X), float64(uvs[0].X)
	minV, maxV := float64(uvs[0].Y), float64(uvs[0].Y)
	var sumU, sumV float64
	for _, uv := range uvs {
		u, v := float64(uv.X), float64(uv.Y)
		minU, maxU = min(minU, u), max(maxU, u)
		minV, maxV = min(minV, v), max(maxV, v)
		sumU += u
		sumV += v
	}
	w := maxU - minU
	h := maxV - minV
	longSide, shortSide := max(w, h), min(w, h)
	if math.Abs(longSide-0.4) > 1e-4 || math.Abs(shortSide-0.1) > 1e-4 {
		t.Errorf("aligned bbox dims = (%.5f, %.5f), want (0.4, 0.1)", longSide, shortSide)
	}
	if math.Abs(sumU/4-0.5) > 1e-4 || math.Abs(sumV/4-0.5) > 1e-4 {
		t.Errorf("centroid drifted to (%.5f, %.5f), want (0.5, 0.5)", sumU/4, sumV/4)
	}

	// Second alignment should be a no-op (already axis-aligned).
	rep2, err := AlignBuiltUVIslands(b, "", UVAlignOptions{})
	if err != nil {
		t.Fatalf("second AlignBuiltUVIslands: %v", err)
	}
	if rep2.AlignedIslands != 0 {
		t.Errorf("already aligned island should not rotate again, got %+v", rep2)
	}
}

func TestAuditBuiltUVMargins(t *testing.T) {
	// Case 1: Two islands separated by 2px at 1024px (2/1024 = 0.001953125), failing min-gutter-px=4.
	gap2px := float32(2.0 / 1024.0)
	tight := makeTestBuiltQuads("tight", [][4][2]float32{
		{{0.05, 0.05}, {0.40, 0.05}, {0.40, 0.40}, {0.05, 0.40}},
		{{0.40 + gap2px, 0.05}, {0.80, 0.05}, {0.80, 0.40}, {0.40 + gap2px, 0.40}},
	}, nil)
	repTight, err := AuditBuiltUVMargins(tight, "", UVMarginAuditOptions{
		TexSize:     1024,
		MinGutterPx: 4,
	})
	if err != nil {
		t.Fatalf("AuditBuiltUVMargins(tight): %v", err)
	}
	if repTight.Passed {
		t.Fatalf("expected tight gutter to fail audit, got %+v", repTight)
	}
	if len(repTight.IslandViolations) != 1 || len(repTight.BorderViolations) != 0 {
		t.Fatalf("expected 1 island violation and 0 border violations, got %+v", repTight)
	}
	if math.Abs(repTight.IslandViolations[0].DistancePx-2.0) > 0.05 {
		t.Errorf("island gutter = %.4f px, want ~2.0 px", repTight.IslandViolations[0].DistancePx)
	}

	// Case 2: Border violation (island 1px from U=0 border).
	border1px := float32(1.0 / 1024.0)
	nearBorder := makeTestBuiltQuads("border", [][4][2]float32{
		{{border1px, 0.1}, {0.4, 0.1}, {0.4, 0.4}, {border1px, 0.4}},
	}, nil)
	repBorder, err := AuditBuiltUVMargins(nearBorder, "", UVMarginAuditOptions{
		TexSize:     1024,
		MinGutterPx: 4,
	})
	if err != nil {
		t.Fatalf("AuditBuiltUVMargins(nearBorder): %v", err)
	}
	if repBorder.Passed || len(repBorder.BorderViolations) != 1 {
		t.Fatalf("expected border violation, got %+v", repBorder)
	}
	if math.Abs(repBorder.BorderViolations[0].DistancePx-1.0) > 0.05 {
		t.Errorf("border gutter = %.4f px, want ~1.0 px", repBorder.BorderViolations[0].DistancePx)
	}

	// Case 3: Adequately padded islands (50+ px gutters everywhere).
	padded := makeTestBuiltQuads("padded", [][4][2]float32{
		{{0.05, 0.05}, {0.40, 0.05}, {0.40, 0.40}, {0.05, 0.40}},
		{{0.50, 0.05}, {0.90, 0.05}, {0.90, 0.40}, {0.50, 0.40}},
	}, nil)
	repPadded, err := AuditBuiltUVMargins(padded, "", UVMarginAuditOptions{
		TexSize:     1024,
		MinGutterPx: 4,
	})
	if err != nil {
		t.Fatalf("AuditBuiltUVMargins(padded): %v", err)
	}
	if !repPadded.Passed || len(repPadded.IslandViolations) != 0 || len(repPadded.BorderViolations) != 0 {
		t.Fatalf("expected padded islands to pass audit, got %+v", repPadded)
	}
	if repPadded.MinObservedPx < 50 {
		t.Errorf("expected MinObservedPx >= 50, got %.2f", repPadded.MinObservedPx)
	}
}

func TestUVToolsDeterminism(t *testing.T) {
	makeScene := func() *scenemodel.Built {
		return makeTestBuiltQuads("det", [][4][2]float32{
			{{0.1, 0.1}, {0.7, 0.1}, {0.7, 0.7}, {0.1, 0.7}},
			{{0.3, 0.3}, {0.9, 0.3}, {0.9, 0.9}, {0.3, 0.9}},
			{{0.2, 0.2}, {0.6, 0.4}, {0.4, 0.8}, {0.0, 0.6}},
		}, []float32{1.0, 1.5, 0.8})
	}
	b1 := makeScene()
	b2 := makeScene()
	r1, err := FixBuiltUVOverlaps(b1, "", UVOverlapFixOptions{Size: 1024, Margin: 4})
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	r2, err := FixBuiltUVOverlaps(b2, "", UVOverlapFixOptions{Size: 1024, Margin: 4})
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if r1.OverlapsBefore != r2.OverlapsBefore || r1.OverlapsAfter != r2.OverlapsAfter {
		t.Fatalf("reports differ: %+v vs %+v", r1, r2)
	}
	uv1 := b1.Drawables[0].Parts[0].Mesh.UVs
	uv2 := b2.Drawables[0].Parts[0].Mesh.UVs
	for i := range uv1 {
		if uv1[i] != uv2[i] {
			t.Fatalf("UV[%d] non-deterministic: %v vs %v", i, uv1[i], uv2[i])
		}
	}
}
