package mediatexdelight

import (
	"bytes"
	"math"
	"slices"
	"testing"
)

// makeFloorAndWallLevel builds a 10x10m flat floor at y=0 ([-5,5] x [-5,5]) with a vertical
// wall running across z=0 from x=-5..5, y=0..4, and a raised walkable platform at x=[2,5], z=[2,5], y=2.
func makeFloorAndWallLevel() []MinimapTriangle {
	quad := func(a, b, c, d [3]float64) []MinimapTriangle {
		return []MinimapTriangle{
			{A: a, B: b, C: c},
			{A: a, B: c, C: d},
		}
	}
	var tris []MinimapTriangle
	// Main flat floor at y=0.
	tris = append(tris, quad(
		[3]float64{-5, 0, -5},
		[3]float64{-5, 0, 5},
		[3]float64{5, 0, 5},
		[3]float64{5, 0, -5},
	)...)
	// Thin vertical wall at z=0, y=0..4.
	tris = append(tris, quad(
		[3]float64{-5, 0, 0},
		[3]float64{5, 0, 0},
		[3]float64{5, 4, 0},
		[3]float64{-5, 4, 0},
	)...)
	// Raised platform at y=2 over [2,5]x[2,5].
	tris = append(tris, quad(
		[3]float64{2, 2, 2},
		[3]float64{2, 2, 5},
		[3]float64{5, 2, 5},
		[3]float64{5, 2, 2},
	)...)
	return tris
}

// makeSlopedTerrain builds a 10x10m grid with a gentle ramp (y = 0..5 across x = 0..10, slope ~26.6 deg)
// and a steep cliff on one strip (slope ~76 deg).
func makeSlopedTerrain(includeCliff bool) []MinimapTriangle {
	var tris []MinimapTriangle
	const n = 20
	elev := func(x, z float64) float64 {
		if includeCliff && x >= 8.0 {
			// Steep cliff: rises 4m over 1m (~76 deg).
			return 4.0 + (x-8.0)*4.0
		}
		return 0.5*x + 0.1*math.Sin(z)
	}
	for iz := 0; iz < n; iz++ {
		z0 := float64(iz) * 10.0 / float64(n)
		z1 := float64(iz+1) * 10.0 / float64(n)
		for ix := 0; ix < n; ix++ {
			x0 := float64(ix) * 10.0 / float64(n)
			x1 := float64(ix+1) * 10.0 / float64(n)
			v00 := [3]float64{x0, elev(x0, z0), z0}
			v01 := [3]float64{x0, elev(x0, z1), z1}
			v11 := [3]float64{x1, elev(x1, z1), z1}
			v10 := [3]float64{x1, elev(x1, z0), z0}
			tris = append(tris,
				MinimapTriangle{A: v00, B: v01, C: v11},
				MinimapTriangle{A: v00, B: v11, C: v10},
			)
		}
	}
	return tris
}

func TestBakeMinimapAllStylesAndDeterminism(t *testing.T) {
	tris := makeFloorAndWallLevel()
	styles := []string{
		MinimapStyleTactical,
		MinimapStyleTopo,
		MinimapStyleRadar,
		MinimapStyleHeight,
	}
	hashes := make(map[string][]byte, len(styles))

	for _, style := range styles {
		opts := MinimapOptions{
			Size:            128,
			Padding:         0.05,
			Style:           style,
			MaxSlopeDeg:     45,
			ContourInterval: 0.5,
		}
		res1, err := BakeMinimap(tris, opts)
		if err != nil {
			t.Fatalf("BakeMinimap(%s) failed: %v", style, err)
		}
		res2, err := BakeMinimap(tris, opts)
		if err != nil {
			t.Fatalf("BakeMinimap(%s) second run failed: %v", style, err)
		}

		if res1.Image.Bounds().Dx() != 128 || res1.Image.Bounds().Dy() != 128 {
			t.Fatalf("%s image size = %v, want 128x128", style, res1.Image.Bounds())
		}
		if res1.WalkableMask.Bounds().Dx() != 128 || res1.WalkableMask.Bounds().Dy() != 128 {
			t.Fatalf("%s mask size = %v, want 128x128", style, res1.WalkableMask.Bounds())
		}
		if !bytes.Equal(res1.Image.Pix, res2.Image.Pix) {
			t.Fatalf("%s output is not deterministic", style)
		}
		if !bytes.Equal(res1.WalkableMask.Pix, res2.WalkableMask.Pix) {
			t.Fatalf("%s walkable mask is not deterministic", style)
		}
		if res1.Meta != res2.Meta {
			t.Fatalf("%s meta is not deterministic: %+v vs %+v", style, res1.Meta, res2.Meta)
		}
		hashes[style] = append([]byte(nil), res1.Image.Pix...)
	}

	// Ensure all 4 styles produce visually distinct outputs.
	for i := 0; i < len(styles); i++ {
		for j := i + 1; j < len(styles); j++ {
			if bytes.Equal(hashes[styles[i]], hashes[styles[j]]) {
				t.Fatalf("styles %q and %q produced identical pixels", styles[i], styles[j])
			}
		}
	}

	// Verify height style is pure grayscale (R == G == B, A == 255).
	heightRes, err := BakeMinimap(makeSlopedTerrain(false), MinimapOptions{
		Size:        64,
		Padding:     0.05,
		Style:       MinimapStyleHeight,
		MaxSlopeDeg: 45,
	})
	if err != nil {
		t.Fatalf("height style failed: %v", err)
	}
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			c := heightRes.Image.RGBAAt(x, y)
			if c.R != c.G || c.G != c.B || c.A != 255 {
				t.Fatalf("height pixel (%d,%d) not opaque grayscale: %+v", x, y, c)
			}
		}
	}
	// Monotonic elevation check along X across the sloped ramp.
	pxLow, pyMid := heightRes.Meta.ProjectWorldToPixel(1.0, 5.0)
	pxHigh, _ := heightRes.Meta.ProjectWorldToPixel(9.0, 5.0)
	vLow := heightRes.Image.RGBAAt(int(pxLow), int(pyMid)).R
	vHigh := heightRes.Image.RGBAAt(int(pxHigh), int(pyMid)).R
	if vHigh <= vLow+50 {
		t.Fatalf("expected heightmap brightness to rise along ramp: low=%d high=%d", vLow, vHigh)
	}
}

func TestBakeMinimapCoordinateProjectionAccuracy(t *testing.T) {
	// Rectangular level: X in [10, 30] (span 20), Z in [-5, 5] (span 10).
	// Dominant span is 20m; with padding 0.10, usableFrac = 0.80 -> worldExtent = 25m.
	// At size=250, metersPerPixel = 0.1m exactly!
	tris := []MinimapTriangle{
		{A: [3]float64{10, 0, -5}, B: [3]float64{10, 0, 5}, C: [3]float64{30, 0, 5}},
		{A: [3]float64{10, 0, -5}, B: [3]float64{30, 0, 5}, C: [3]float64{30, 0, -5}},
	}
	res, err := BakeMinimap(tris, MinimapOptions{
		Size:        250,
		Padding:     0.10,
		Style:       MinimapStyleTactical,
		MaxSlopeDeg: 45,
	})
	if err != nil {
		t.Fatalf("BakeMinimap failed: %v", err)
	}

	meta := res.Meta
	if math.Abs(meta.MetersPerPixel-0.1) > 1e-12 {
		t.Fatalf("MetersPerPixel = %.12f, want 0.1", meta.MetersPerPixel)
	}
	if meta.WorldMin != ([3]float64{10, 0, -5}) || meta.WorldMax != ([3]float64{30, 0, 5}) {
		t.Fatalf("unexpected bounds: min=%v max=%v", meta.WorldMin, meta.WorldMax)
	}

	// Center (20, 0) must project to exact image center (125, 125).
	cx, cy := meta.ProjectWorldToPixel(20, 0)
	if math.Abs(cx-125) > 1e-9 || math.Abs(cy-125) > 1e-9 {
		t.Fatalf("center projection = (%.6f, %.6f), want (125, 125)", cx, cy)
	}

	// Left/right bounds must project to exact padding margins (25 and 225).
	lx, _ := meta.ProjectWorldToPixel(10, 0)
	rx, _ := meta.ProjectWorldToPixel(30, 0)
	if math.Abs(lx-25) > 1e-9 || math.Abs(rx-225) > 1e-9 {
		t.Fatalf("X edge projections = (%.6f, %.6f), want (25, 225)", lx, rx)
	}

	// Round-trip world -> pixel -> world must be exact.
	testPts := [][2]float64{{10, -5}, {30, 5}, {20, 0}, {13.7, 2.4}, {27.25, -4.1}}
	for _, pt := range testPts {
		px, py := meta.ProjectWorldToPixel(pt[0], pt[1])
		wx, wz := meta.ProjectPixelToWorld(px, py)
		if math.Abs(wx-pt[0]) > 1e-11 || math.Abs(wz-pt[1]) > 1e-11 {
			t.Fatalf("round-trip failed for %v -> (%.4f,%.4f) -> (%.12f,%.12f)", pt, px, py, wx, wz)
		}
	}

	// Interior projected point must be walkable in mask; outside point must be void (0).
	ix, iy := meta.ProjectWorldToPixel(20, 0)
	if res.WalkableMask.GrayAt(int(ix), int(iy)).Y != 255 {
		t.Fatalf("expected center floor pixel (%d,%d) to be walkable", int(ix), int(iy))
	}
	ox, oy := meta.ProjectWorldToPixel(20, 8.0) // outside Z=[-5,5]
	if res.WalkableMask.GrayAt(int(ox), int(oy)).Y != 0 {
		t.Fatalf("expected outside pixel (%d,%d) to be void", int(ox), int(oy))
	}
}

func TestBakeMinimapWalkableMaskSeparatesFloorFromWallsAndCliffs(t *testing.T) {
	// Case 1: flat floor + vertical wall at z=0.
	res, err := BakeMinimap(makeFloorAndWallLevel(), MinimapOptions{
		Size:        128,
		Padding:     0.05,
		Style:       MinimapStyleTactical,
		MaxSlopeDeg: 45,
	})
	if err != nil {
		t.Fatalf("BakeMinimap failed: %v", err)
	}

	// Open floor point (-2, -2) must be walkable (255).
	fx, fy := res.Meta.ProjectWorldToPixel(-2, -2)
	if v := res.WalkableMask.GrayAt(int(fx), int(fy)).Y; v != 255 {
		t.Fatalf("floor pixel (%d,%d) mask = %d, want 255", int(fx), int(fy), v)
	}
	// Vertical wall point (0, 0) must be impassable (0).
	wx, wy := res.Meta.ProjectWorldToPixel(0, 0)
	if v := res.WalkableMask.GrayAt(int(wx), int(wy)).Y; v != 0 {
		t.Fatalf("vertical wall pixel (%d,%d) mask = %d, want 0", int(wx), int(wy), v)
	}
	if res.Meta.WalkablePercent <= 50 || res.Meta.WalkablePercent >= 100 {
		t.Fatalf("WalkablePercent = %.2f, expected between 50 and 100 with vertical wall", res.Meta.WalkablePercent)
	}

	// Case 2: sloped terrain with a 76-degree cliff on x >= 8.
	cliffRes, err := BakeMinimap(makeSlopedTerrain(true), MinimapOptions{
		Size:        128,
		Padding:     0.05,
		Style:       MinimapStyleTactical,
		MaxSlopeDeg: 45,
	})
	if err != nil {
		t.Fatalf("BakeMinimap cliff terrain failed: %v", err)
	}
	gx, gy := cliffRes.Meta.ProjectWorldToPixel(3.0, 5.0) // ~26.6 deg gentle slope
	if v := cliffRes.WalkableMask.GrayAt(int(gx), int(gy)).Y; v != 255 {
		t.Fatalf("gentle slope pixel mask = %d, want 255", v)
	}
	cx, cy := cliffRes.Meta.ProjectWorldToPixel(9.0, 5.0) // ~76 deg steep cliff
	if v := cliffRes.WalkableMask.GrayAt(int(cx), int(cy)).Y; v != 0 {
		t.Fatalf("steep cliff pixel mask = %d, want 0", v)
	}
}

func TestBakeMinimapTopoContours(t *testing.T) {
	terrain := makeSlopedTerrain(false)

	fine, err := BakeMinimap(terrain, MinimapOptions{
		Size:            128,
		Padding:         0.05,
		Style:           MinimapStyleTopo,
		MaxSlopeDeg:     45,
		ContourInterval: 0.5,
	})
	if err != nil {
		t.Fatalf("fine topo failed: %v", err)
	}
	coarse, err := BakeMinimap(terrain, MinimapOptions{
		Size:            128,
		Padding:         0.05,
		Style:           MinimapStyleTopo,
		MaxSlopeDeg:     45,
		ContourInterval: 2.0,
	})
	if err != nil {
		t.Fatalf("coarse topo failed: %v", err)
	}
	autoRes, err := BakeMinimap(terrain, MinimapOptions{
		Size:            128,
		Padding:         0.05,
		Style:           MinimapStyleTopo,
		MaxSlopeDeg:     45,
		ContourInterval: 0,
	})
	if err != nil {
		t.Fatalf("auto topo failed: %v", err)
	}

	if fine.ContourCount == 0 || coarse.ContourCount == 0 || autoRes.ContourCount == 0 {
		t.Fatalf("expected non-zero contours on sloped terrain: fine=%d coarse=%d auto=%d",
			fine.ContourCount, coarse.ContourCount, autoRes.ContourCount)
	}
	if fine.ContourCount <= coarse.ContourCount {
		t.Fatalf("expected finer contour interval to draw more contour pixels: fine=%d <= coarse=%d",
			fine.ContourCount, coarse.ContourCount)
	}

	// Flat plane should produce 0 contour crossings.
	flat := []MinimapTriangle{
		{A: [3]float64{0, 1, 0}, B: [3]float64{0, 1, 4}, C: [3]float64{4, 1, 4}},
		{A: [3]float64{0, 1, 0}, B: [3]float64{4, 1, 4}, C: [3]float64{4, 1, 0}},
	}
	flatRes, err := BakeMinimap(flat, MinimapOptions{
		Size:            64,
		Padding:         0.05,
		Style:           MinimapStyleTopo,
		MaxSlopeDeg:     45,
		ContourInterval: 0.5,
	})
	if err != nil {
		t.Fatalf("flat topo failed: %v", err)
	}
	if flatRes.ContourCount != 0 {
		t.Fatalf("expected 0 contours on flat plane, got %d", flatRes.ContourCount)
	}
}

func TestBakeMinimapRadarGlowAndValidation(t *testing.T) {
	res, err := BakeMinimap(makeFloorAndWallLevel(), MinimapOptions{
		Size:        128,
		Padding:     0.05,
		Style:       MinimapStyleRadar,
		MaxSlopeDeg: 45,
	})
	if err != nil {
		t.Fatalf("radar failed: %v", err)
	}
	// Radar should have bright cyan edge pixels (B > 180, G > 160).
	cyanPixels := 0
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			c := res.Image.RGBAAt(x, y)
			if c.B > 180 && c.G > 160 && c.R < 150 {
				cyanPixels++
			}
		}
	}
	if cyanPixels == 0 {
		t.Fatalf("expected glowing cyan walkable edge pixels in radar style, got 0")
	}

	// Validation errors.
	if _, err := BakeMinimap(nil, MinimapOptions{}); err == nil {
		t.Fatal("expected error for empty triangles")
	}
	if _, err := BakeMinimap([]MinimapTriangle{{A: [3]float64{0, 0, 0}, B: [3]float64{0, 0, 0}, C: [3]float64{1, 0, 0}}}, MinimapOptions{}); err == nil {
		t.Fatal("expected error for all-degenerate triangles")
	}
	if _, err := BakeMinimap(makeFloorAndWallLevel(), MinimapOptions{Size: 8}); err == nil {
		t.Fatal("expected error for size below minimum")
	}
	if _, err := BakeMinimap(makeFloorAndWallLevel(), MinimapOptions{Size: 64, Style: "neon"}); err == nil {
		t.Fatal("expected error for unknown style")
	}
	if _, err := BakeMinimap(makeFloorAndWallLevel(), MinimapOptions{Size: 64, Padding: 0.5}); err == nil {
		t.Fatal("expected error for padding > 0.45")
	}
	if _, err := BakeMinimap(makeFloorAndWallLevel(), MinimapOptions{Size: 64, MaxSlopeDeg: 90}); err == nil {
		t.Fatal("expected error for maxSlope >= 90")
	}
}

// levelBox returns the top and the four sides of a solid block from the ground to height y.
func levelBox(x0, z0, x1, z1, y float64) []MinimapTriangle {
	a, b, c, d := [3]float64{x0, y, z0}, [3]float64{x0, y, z1}, [3]float64{x1, y, z1}, [3]float64{x1, y, z0}
	tris := []MinimapTriangle{{A: a, B: b, C: c}, {A: a, B: c, C: d}}
	for _, e := range [4][2][3]float64{{a, b}, {b, c}, {c, d}, {d, a}} {
		p, q := e[0], e[1]
		p0, q0 := [3]float64{p[0], 0, p[2]}, [3]float64{q[0], 0, q[2]}
		tris = append(tris, MinimapTriangle{A: p0, B: q0, C: q}, MinimapTriangle{A: p0, B: q, C: p})
	}
	return tris
}

func levelGround(x0, z0, x1, z1, y float64) []MinimapTriangle {
	return []MinimapTriangle{
		{A: [3]float64{x0, y, z0}, B: [3]float64{x0, y, z1}, C: [3]float64{x1, y, z1}},
		{A: [3]float64{x0, y, z0}, B: [3]float64{x1, y, z1}, C: [3]float64{x1, y, z0}},
	}
}

func TestBakeMinimapWalkableLeavesOutRaisedSurfaces(t *testing.T) {
	stairs := append(levelGround(0, 0, 20, 20, 0), levelBox(2, 2, 10, 10, 3)...)
	for i := range 10 {
		// Ten steps of 0.3 m lead from the ground at x=20 to the terrace at x=10.
		stairs = append(stairs, levelBox(10+float64(i), 4, 11+float64(i), 8, 3-0.3*float64(i))...)
	}
	rooms := append(levelGround(1, 1, 7, 7, 0), levelGround(9, 9, 15, 15, 1)...)
	for _, wall := range [][4]float64{{0, 0, 16, 1}, {0, 1, 1, 16}, {7, 1, 16, 7}, {1, 7, 9, 16}, {9, 7, 16, 9}, {15, 9, 16, 16}, {9, 15, 15, 16}} {
		rooms = append(rooms, levelBox(wall[0], wall[1], wall[2], wall[3], 4)...)
	}
	pit := append(levelGround(0, 0, 20, 9, 0), levelGround(0, 11, 20, 20, 0)...)
	pit = append(pit, levelGround(0, 9, 9, 11, 0)...)
	pit = append(pit, levelGround(11, 9, 20, 11, 0)...)
	pit = append(pit, levelGround(9, 9, 11, 11, -2)...)
	// A crate stands in the pit against its wall, higher than a step and lower than the floor around the pit.
	pitCrate := append(slices.Clone(pit), levelGround(9, 9, 10, 10, -1)...)
	// A plateau of 10 by 10 m with slopes of 50 degrees all around, but for half a metre where it falls straight to the ground.
	quad := func(a, b, c, d [3]float64) []MinimapTriangle {
		return []MinimapTriangle{{A: a, B: b, C: c}, {A: a, B: c, C: d}}
	}
	plateau := append(levelGround(0, 0, 20, 20, 0), levelGround(5, 5, 15, 15, 3)...)
	plateau = append(plateau, quad([3]float64{5, 3, 5}, [3]float64{15, 3, 5}, [3]float64{17.5, 0, 2.5}, [3]float64{2.5, 0, 2.5})...)
	plateau = append(plateau, quad([3]float64{5, 3, 15}, [3]float64{5, 3, 5}, [3]float64{2.5, 0, 2.5}, [3]float64{2.5, 0, 17.5})...)
	plateau = append(plateau, quad([3]float64{15, 3, 5}, [3]float64{15, 3, 15}, [3]float64{17.5, 0, 17.5}, [3]float64{17.5, 0, 2.5})...)
	plateau = append(plateau, quad([3]float64{5, 3, 15}, [3]float64{2.5, 0, 17.5}, [3]float64{9.75, 0, 17.5}, [3]float64{9.75, 3, 15})...)
	plateau = append(plateau, quad([3]float64{10.25, 3, 15}, [3]float64{10.25, 0, 17.5}, [3]float64{17.5, 0, 17.5}, [3]float64{15, 3, 15})...)
	// A flat roof of 9 by 9 m and 4 m high behind a parapet of 1 m, and a yard behind walls 3 m high that is a metre above the ground.
	parapet := append(levelGround(0, 0, 30, 20, 0), levelBox(3, 3, 12, 12, 4)...)
	yard := append(levelGround(0, 0, 30, 20, 0), levelBox(3, 3, 12, 12, 1)...)
	for _, wall := range [][4]float64{{2, 2, 13, 3}, {2, 12, 13, 13}, {2, 3, 3, 12}, {12, 3, 13, 12}} {
		parapet = append(parapet, levelBox(wall[0], wall[1], wall[2], wall[3], 5)...)
		yard = append(yard, levelBox(wall[0], wall[1], wall[2], wall[3], 4)...)
	}
	house := append(levelGround(0, 0, 20, 20, 0), levelBox(5, 5, 12, 12, 4)...)
	house = append(house, levelBox(7, 7, 8, 8, 5)...)

	type at struct {
		x, z     float64
		walkable bool
	}
	for _, tc := range []struct {
		name string
		tris []MinimapTriangle
		step float64
		want []at
	}{
		{"rooms at two heights cut into a block", rooms, 0.5, []at{{4, 4, true}, {12, 12, true}, {12, 4, false}, {4, 12, false}, {8, 8, false}}},
		{"a roof with a chimney", house, 0.5, []at{{2, 2, true}, {6, 10, false}, {7.5, 7.5, false}}},
		{"a terrace with stairs", stairs, 0.5, []at{{1, 1, true}, {6, 6, true}, {14.5, 6, true}}},
		{"a terrace with stairs too tall to climb", stairs, 0.2, []at{{1, 1, true}, {6, 6, false}}},
		{"a pit in the floor", pit, 0.5, []at{{4, 4, true}, {10, 10, true}}},
		{"a crate against the wall of a pit", pitCrate, 0.5, []at{{4, 4, true}, {10.5, 10.5, true}, {9.5, 9.5, false}}},
		{"a plateau with slopes around it", plateau, 0.5, []at{{1, 1, true}, {10, 10, true}, {10, 4, false}}},
		{"a roof behind a parapet", parapet, 0.5, []at{{20, 10, true}, {7, 7, false}, {2.5, 7, false}}},
		{"a yard behind walls", yard, 0.5, []at{{20, 10, true}, {7, 7, true}, {2.5, 7, false}}},
		{"every surface", house, 0, []at{{2, 2, true}, {6, 10, true}, {7.5, 7.5, true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := BakeMinimap(tc.tris, MinimapOptions{Size: 256, MaxSlopeDeg: 45, MaxStep: tc.step})
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range tc.want {
				px, py := res.Meta.ProjectWorldToPixel(p.x, p.z)
				if got := res.WalkableMask.GrayAt(int(px), int(py)).Y == 255; got != p.walkable {
					t.Errorf("(%g, %g) walkable = %v, want %v", p.x, p.z, got, p.walkable)
				}
			}
		})
	}

	// The risers of stairs low enough to climb do not cut the way up.
	res, err := BakeMinimap(stairs, MinimapOptions{Size: 256, MaxSlopeDeg: 45, MaxStep: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	from, y := res.Meta.ProjectWorldToPixel(9, 6)
	to, _ := res.Meta.ProjectWorldToPixel(19.9, 6)
	for x := int(from); x < int(to); x++ {
		if res.WalkableMask.GrayAt(x, int(y)).Y == 0 {
			t.Fatalf("pixel (%d, %d) on the stairs is a wall", x, int(y))
		}
	}
	if _, err := BakeMinimap(stairs, MinimapOptions{Size: 64, MaxStep: -1}); err == nil {
		t.Error("a negative max step was accepted")
	}
}
