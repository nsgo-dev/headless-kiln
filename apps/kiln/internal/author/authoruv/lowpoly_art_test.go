package authoruv

import (
	"bytes"
	"context"
	"math"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// makeLowPolyTestSphere builds a watertight closed UV sphere centered at (0, cy, 0) with radius r.
func makeLowPolyTestSphere(r, cy float64, segU, segV int) render3d.Mesh {
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	// Top pole.
	pos = append(pos, math3d.Vec3{X: 0, Y: float32(cy + r), Z: 0})
	nrm = append(nrm, math3d.Vec3{Y: 1})
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0})

	// Intermediate rings.
	for iv := 1; iv < segV; iv++ {
		v := float64(iv) / float64(segV)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for iu := 0; iu < segU; iu++ {
			u := float64(iu) / float64(segU)
			theta := u * 2 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			pos = append(pos, math3d.Vec3{
				X: float32(r * nx),
				Y: float32(cy + r*ny),
				Z: float32(r * nz),
			})
			nrm = append(nrm, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	// Bottom pole.
	botIdx := uint32(len(pos))
	pos = append(pos, math3d.Vec3{X: 0, Y: float32(cy - r), Z: 0})
	nrm = append(nrm, math3d.Vec3{Y: -1})
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 1})

	// Top cap.
	for iu := 0; iu < segU; iu++ {
		next := (iu + 1) % segU
		idx = append(idx, 0, uint32(1+next), uint32(1+iu))
	}
	// Middle quads.
	for iv := 0; iv < segV-2; iv++ {
		r0 := 1 + iv*segU
		r1 := 1 + (iv+1)*segU
		for iu := 0; iu < segU; iu++ {
			next := (iu + 1) % segU
			a := uint32(r0 + iu)
			b := uint32(r0 + next)
			c := uint32(r1 + iu)
			d := uint32(r1 + next)
			idx = append(idx, a, b, d, a, d, c)
		}
	}
	// Bottom cap.
	lastRing := 1 + (segV-2)*segU
	for iu := 0; iu < segU; iu++ {
		next := (iu + 1) % segU
		idx = append(idx, uint32(lastRing+iu), uint32(lastRing+next), botIdx)
	}

	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

// makeLowPolyGroundedCylinder builds a closed cylinder resting on y=0 with height h.
func makeLowPolyGroundedCylinder(r, h float64, segR, segY int) render3d.Mesh {
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var idx []uint32

	// Rings from y=0 to y=h.
	for iy := 0; iy <= segY; iy++ {
		y := h * float64(iy) / float64(segY)
		for ir := 0; ir < segR; ir++ {
			ang := 2 * math.Pi * float64(ir) / float64(segR)
			nx, nz := math.Cos(ang), math.Sin(ang)
			pos = append(pos, math3d.Vec3{X: float32(r * nx), Y: float32(y), Z: float32(r * nz)})
			nrm = append(nrm, math3d.Vec3{X: float32(nx), Y: 0, Z: float32(nz)})
		}
	}
	for iy := 0; iy < segY; iy++ {
		r0 := iy * segR
		r1 := (iy + 1) * segR
		for ir := 0; ir < segR; ir++ {
			next := (ir + 1) % segR
			a := uint32(r0 + ir)
			b := uint32(r0 + next)
			c := uint32(r1 + ir)
			d := uint32(r1 + next)
			idx = append(idx, a, b, d, a, d, c)
		}
	}
	// Bottom center at y=0.
	botCenter := uint32(len(pos))
	pos = append(pos, math3d.Vec3{X: 0, Y: 0, Z: 0})
	nrm = append(nrm, math3d.Vec3{Y: -1})
	for ir := 0; ir < segR; ir++ {
		next := (ir + 1) % segR
		idx = append(idx, botCenter, uint32(next), uint32(ir))
	}
	// Top center at y=h.
	topCenter := uint32(len(pos))
	pos = append(pos, math3d.Vec3{X: 0, Y: float32(h), Z: 0})
	nrm = append(nrm, math3d.Vec3{Y: 1})
	topRing := segY * segR
	for ir := 0; ir < segR; ir++ {
		next := (ir + 1) % segR
		idx = append(idx, topCenter, uint32(topRing+ir), uint32(topRing+next))
	}

	return render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx}
}

func makeBuiltForLowPoly(m render3d.Mesh, baseColor math3d.Vec4) *scenemodel.Built {
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("subject")
	_ = root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"subject": node},
		Drawables: []*scenemodel.Drawable{{
			Object: "subject",
			Node:   node,
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "mat", BaseColor: baseColor, Roughness: 0.4},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
}

func TestStylizedLowPolyDecimateDenseSphereAndFlatNormals(t *testing.T) {
	sphere := makeLowPolyTestSphere(1.0, 1.0, 24, 16)
	origTris := len(sphere.Indices) / 3
	if origTris < 600 {
		t.Fatalf("expected dense sphere (>=600 tris), got %d", origTris)
	}

	outMesh, vc, rep, err := StylizedLowPolyMesh(sphere, math3d.Vec4{X: 0.4, Y: 0.6, Z: 0.3, W: 1}, LowPolyOptions{
		TargetTriangles: 140,
		FlatShade:       true,
		FlatShadeSet:    true,
		ColorVar:        0.08,
		ColorVarSet:     true,
		Seed:            42,
		SeedSet:         true,
	})
	if err != nil {
		t.Fatalf("StylizedLowPolyMesh: %v", err)
	}

	if rep.BeforeTriangles != origTris {
		t.Fatalf("beforeTriangles=%d, want %d", rep.BeforeTriangles, origTris)
	}
	if rep.AfterTriangles > 160 || rep.AfterTriangles < 60 {
		t.Fatalf("afterTriangles=%d, expected near target 140", rep.AfterTriangles)
	}
	if rep.ReductionPercent <= 70 {
		t.Fatalf("expected >70%% reduction, got %.2f%%", rep.ReductionPercent)
	}
	if !rep.FlatShaded {
		t.Fatal("expected FlatShaded=true")
	}

	// Flat-shaded mesh must have 3 unique vertices per triangle.
	numTris := len(outMesh.Indices) / 3
	if len(outMesh.Positions) != numTris*3 {
		t.Fatalf("flat-shaded vertex count=%d, want %d (3*tris)", len(outMesh.Positions), numTris*3)
	}
	if len(outMesh.Normals) != len(outMesh.Positions) {
		t.Fatalf("normals count=%d, want %d", len(outMesh.Normals), len(outMesh.Positions))
	}
	if len(vc) != len(outMesh.Positions) {
		t.Fatalf("vertex colors count=%d, want %d", len(vc), len(outMesh.Positions))
	}

	// Every triangle's 3 vertices must carry the exact geometric face normal and identical face color.
	for ti := range numTris {
		i0, i1, i2 := outMesh.Indices[ti*3], outMesh.Indices[ti*3+1], outMesh.Indices[ti*3+2]
		wantN := exactFaceNormal(outMesh.Positions[i0], outMesh.Positions[i1], outMesh.Positions[i2])
		for _, vi := range [3]uint32{i0, i1, i2} {
			gotN := outMesh.Normals[vi]
			dot := float64(gotN.X*wantN.X + gotN.Y*wantN.Y + gotN.Z*wantN.Z)
			if dot < 0.9999 {
				t.Fatalf("tri %d vert %d normal %v does not match geometric face normal %v (dot=%v)", ti, vi, gotN, wantN, dot)
			}
		}
		if vc[i0] != vc[i1] || vc[i1] != vc[i2] {
			t.Fatalf("tri %d vertices should share uniform face color, got %v %v %v", ti, vc[i0], vc[i1], vc[i2])
		}
	}

	if rep.DistinctColors < 5 {
		t.Fatalf("expected per-face color variation (>5 distinct colors), got %d", rep.DistinctColors)
	}
}

func TestStylizedLowPolyVerticalGradientAndPaletteTint(t *testing.T) {
	cyl := makeLowPolyGroundedCylinder(0.5, 2.0, 12, 8)
	outMesh, vc, rep, err := StylizedLowPolyMesh(cyl, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, LowPolyOptions{
		Ratio:          1.0,
		RatioSet:       true,
		ColorVar:       0.0,
		ColorVarSet:    true,
		GradientBottom: "#1020a0",
		GradientTop:    "#f06020",
		FlatShade:      true,
		FlatShadeSet:   true,
	})
	if err != nil {
		t.Fatalf("StylizedLowPolyMesh gradient: %v", err)
	}
	if rep.DistinctColors < 2 {
		t.Fatalf("expected gradient to produce multiple distinct colors, got %d", rep.DistinctColors)
	}

	var topR, topB, botR, botB float64
	var topCnt, botCnt int
	numTris := len(outMesh.Indices) / 3
	for ti := range numTris {
		i0, i1, i2 := outMesh.Indices[ti*3], outMesh.Indices[ti*3+1], outMesh.Indices[ti*3+2]
		cy := float64(outMesh.Positions[i0].Y+outMesh.Positions[i1].Y+outMesh.Positions[i2].Y) / 3.0
		c := vc[i0]
		if cy > 1.7 {
			topR += float64(c.X)
			topB += float64(c.Z)
			topCnt++
		} else if cy < 0.3 {
			botR += float64(c.X)
			botB += float64(c.Z)
			botCnt++
		}
	}
	if topCnt == 0 || botCnt == 0 {
		t.Fatalf("expected both top (%d) and bottom (%d) faces", topCnt, botCnt)
	}
	topR /= float64(topCnt)
	topB /= float64(topCnt)
	botR /= float64(botCnt)
	botB /= float64(botCnt)

	if topR <= botR+0.3 {
		t.Fatalf("expected top faces to be much redder than bottom faces: topR=%.3f botR=%.3f", topR, botR)
	}
	if botB <= topB+0.15 {
		t.Fatalf("expected bottom faces to be bluer than top faces: botB=%.3f topB=%.3f", botB, topB)
	}

	// Verify palette tint multiplies face colors cleanly.
	_, vcTinted, _, err := StylizedLowPolyMesh(cyl, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, LowPolyOptions{
		Ratio:        1.0,
		RatioSet:     true,
		ColorVar:     0.0,
		ColorVarSet:  true,
		PaletteTint:  "#00ff00",
		FlatShade:    true,
		FlatShadeSet: true,
	})
	if err != nil {
		t.Fatalf("StylizedLowPolyMesh tint: %v", err)
	}
	for i, c := range vcTinted {
		if c.X > 1e-4 || c.Z > 1e-4 || c.Y < 0.99 {
			t.Fatalf("vert %d expected pure green tint, got %v", i, c)
		}
	}
}

func TestStylizedLowPolyJitterDeterministicAndGrounded(t *testing.T) {
	cylA := makeLowPolyGroundedCylinder(0.6, 2.0, 12, 6)
	cylB := makeLowPolyGroundedCylinder(0.6, 2.0, 12, 6)
	cylOrig := makeLowPolyGroundedCylinder(0.6, 2.0, 12, 6)

	opts := LowPolyOptions{
		Ratio:        1.0,
		RatioSet:     true,
		Jitter:       0.12,
		FlatShade:    false,
		FlatShadeSet: true,
		ColorVar:     0.08,
		ColorVarSet:  true,
		Seed:         123,
		SeedSet:      true,
	}

	outA, vcA, _, err := StylizedLowPolyMesh(cylA, math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, opts)
	if err != nil {
		t.Fatalf("jitter run A: %v", err)
	}
	outB, vcB, _, err := StylizedLowPolyMesh(cylB, math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, opts)
	if err != nil {
		t.Fatalf("jitter run B: %v", err)
	}

	// Determinism: identical inputs and seed produce identical positions and colors.
	if len(outA.Positions) != len(outB.Positions) {
		t.Fatalf("position count mismatch: %d vs %d", len(outA.Positions), len(outB.Positions))
	}
	for i := range outA.Positions {
		if outA.Positions[i] != outB.Positions[i] {
			t.Fatalf("non-deterministic position at %d: %v vs %v", i, outA.Positions[i], outB.Positions[i])
		}
		if vcA[i] != vcB[i] {
			t.Fatalf("non-deterministic color at %d: %v vs %v", i, vcA[i], vcB[i])
		}
	}

	// Ground y=0 vertices must remain pinned; interior vertices (y > 0) must move.
	movedInterior := 0
	pinnedGround := 0
	for i, origP := range cylOrig.Positions {
		gotP := outA.Positions[i]
		dx := float64(gotP.X - origP.X)
		dy := float64(gotP.Y - origP.Y)
		dz := float64(gotP.Z - origP.Z)
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if math.Abs(float64(origP.Y)) <= 1e-4 {
			pinnedGround++
			if dist > 1e-6 {
				t.Fatalf("ground vertex %d at y=0 moved by %g (%v -> %v)", i, dist, origP, gotP)
			}
		} else if dist > 1e-4 {
			movedInterior++
		}
		if gotP.Y < -1e-5 {
			t.Fatalf("vertex %d dipped below ground plane y=0: %v", i, gotP)
		}
	}
	if pinnedGround == 0 {
		t.Fatal("expected at least one grounded y=0 vertex")
	}
	if movedInterior == 0 {
		t.Fatal("expected interior vertices to be displaced by jitter")
	}
}

func TestStylizedLowPolyGLBRoundTrip(t *testing.T) {
	sphere := makeLowPolyTestSphere(1.0, 1.0, 20, 12)
	built := makeBuiltForLowPoly(sphere, math3d.Vec4{X: 0.8, Y: 0.4, Z: 0.2, W: 1})

	rep, err := StylizedLowPolyBuilt(context.Background(), built, LowPolyOptions{
		TargetTriangles: 120,
		Jitter:          0.03,
		FlatShade:       true,
		FlatShadeSet:    true,
		ColorVar:        0.1,
		ColorVarSet:     true,
		Roughness:       0.88,
		RoughnessSet:    true,
		Seed:            9,
		SeedSet:         true,
	})
	if err != nil {
		t.Fatalf("StylizedLowPolyBuilt: %v", err)
	}

	p := built.Drawables[0].Parts[0]
	if math.Abs(float64(p.Material.Roughness)-0.88) > 1e-4 {
		t.Fatalf("material roughness=%v, want 0.88", p.Material.Roughness)
	}
	if p.Material.BaseColor.X != 1 || p.Material.BaseColor.Y != 1 || p.Material.BaseColor.Z != 1 {
		t.Fatalf("material baseColor=%v, want white RGB after baking into COLOR_0", p.Material.BaseColor)
	}

	glb1, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	if len(glb1) == 0 {
		t.Fatal("ExportGLB produced empty buffer")
	}

	// Second run on fresh built scene must be byte-identical.
	built2 := makeBuiltForLowPoly(makeLowPolyTestSphere(1.0, 1.0, 20, 12), math3d.Vec4{X: 0.8, Y: 0.4, Z: 0.2, W: 1})
	_, err = StylizedLowPolyBuilt(context.Background(), built2, LowPolyOptions{
		TargetTriangles: 120,
		Jitter:          0.03,
		FlatShade:       true,
		FlatShadeSet:    true,
		ColorVar:        0.1,
		ColorVarSet:     true,
		Roughness:       0.88,
		RoughnessSet:    true,
		Seed:            9,
		SeedSet:         true,
	})
	if err != nil {
		t.Fatalf("StylizedLowPolyBuilt 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(built2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected deterministic byte-identical GLB output (%d vs %d bytes)", len(glb1), len(glb2))
	}
	if rep.AfterTriangles == 0 || rep.AfterVertices != rep.AfterTriangles*3 {
		t.Fatalf("unexpected report counts: tris=%d verts=%d", rep.AfterTriangles, rep.AfterVertices)
	}
}

func TestStylizedLowPolyValidation(t *testing.T) {
	if _, err := StylizedLowPolyBuilt(context.Background(), nil, LowPolyOptions{}); err == nil {
		t.Fatal("expected error for nil built scene")
	}
	sphere := makeLowPolyTestSphere(1.0, 1.0, 8, 6)
	cases := []struct {
		name string
		opts LowPolyOptions
	}{
		{"negative target-tris", LowPolyOptions{TargetTriangles: -1}},
		{"bad ratio >1", LowPolyOptions{Ratio: 1.5, RatioSet: true}},
		{"bad ratio <=0", LowPolyOptions{Ratio: 0, RatioSet: true}},
		{"negative jitter", LowPolyOptions{Jitter: -0.1}},
		{"bad color-var", LowPolyOptions{ColorVar: 1.2, ColorVarSet: true}},
		{"bad roughness", LowPolyOptions{Roughness: 1.5, RoughnessSet: true}},
		{"bad palette-tint", LowPolyOptions{PaletteTint: "not-a-color"}},
		{"bad gradient-top", LowPolyOptions{GradientTop: "#zzzzzz"}},
		{"bad gradient-bottom", LowPolyOptions{GradientBottom: "#12"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := makeBuiltForLowPoly(sphere, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
			if _, err := StylizedLowPolyBuilt(context.Background(), b, tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
