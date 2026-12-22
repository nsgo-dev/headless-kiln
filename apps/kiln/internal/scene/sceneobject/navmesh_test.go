package sceneobject

import (
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenenavmesh"
)

// navQuadTris returns two CCW (upward +Y) triangles covering [x0,x1] x [z0,z1] at height y.
func navQuadTris(x0, z0, x1, z1, y float64) [][3][3]float64 {
	// Viewed from +Y (X right, Z down): (x0,z0) -> (x0,z1) -> (x1,z1) -> (x1,z0) is CCW (+Y normal).
	p00 := [3]float64{x0, y, z0}
	p01 := [3]float64{x0, y, z1}
	p11 := [3]float64{x1, y, z1}
	p10 := [3]float64{x1, y, z0}
	return [][3][3]float64{
		{p00, p01, p11},
		{p00, p11, p10},
	}
}

// navWallTris returns two vertical triangles along X from x0 to x1 at z, from y0 to y1.
func navWallTris(x0, x1, z, y0, y1 float64) [][3][3]float64 {
	p00 := [3]float64{x0, y0, z}
	p10 := [3]float64{x1, y0, z}
	p11 := [3]float64{x1, y1, z}
	p01 := [3]float64{x0, y1, z}
	return [][3][3]float64{
		{p00, p10, p11},
		{p00, p11, p01},
	}
}

func TestNavMeshSlopeAndMerge(t *testing.T) {
	var tris [][3][3]float64
	// 2x2 flat floor grid at y=0 (8 triangles, total area 4.0 m^2).
	for ix := range 2 {
		for iz := range 2 {
			tris = append(tris, navQuadTris(float64(ix), float64(iz), float64(ix+1), float64(iz+1), 0)...)
		}
	}
	// Vertical wall along z=0 (slope 90 deg -> rejected).
	tris = append(tris, navWallTris(0, 2, 0, 0, 3)...)

	// Walkable ramp attached at x=2..4, rising from y=0 to y=1 (~26.6 deg <= 45 deg).
	r0 := [3]float64{2, 0, 0}
	r1 := [3]float64{2, 0, 2}
	r2 := [3]float64{4, 1, 2}
	r3 := [3]float64{4, 1, 0}
	tris = append(tris,
		[3][3]float64{r0, r1, r2},
		[3][3]float64{r0, r2, r3},
	)

	// Steep ramp at x=6..7, rising from y=0 to y=3 (~71.6 deg > 45 deg -> rejected).
	s0 := [3]float64{6, 0, 0}
	s1 := [3]float64{6, 0, 2}
	s2 := [3]float64{7, 3, 2}
	s3 := [3]float64{7, 3, 0}
	tris = append(tris,
		[3][3]float64{s0, s1, s2},
		[3][3]float64{s0, s2, s3},
	)

	nm, err := BuildNavMeshTriangles(tris, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatalf("BuildNavMeshTriangles: %v", err)
	}
	// Expected walkable area: 4.0 (floor) + 2*sqrt(5) (ramp) ~= 8.472136
	wantArea := 4.0 + 2.0*math.Sqrt(5.0)
	if math.Abs(nm.TotalArea-wantArea) > 1e-4 {
		t.Fatalf("TotalArea = %.6f, want %.6f", nm.TotalArea, wantArea)
	}
	if len(nm.Regions) != 1 {
		t.Fatalf("Regions = %d, want 1", len(nm.Regions))
	}
	if nm.Stats.SlopeWalkable != 10 {
		t.Fatalf("SlopeWalkable = %d, want 10", nm.Stats.SlopeWalkable)
	}
	// Merging should reduce the 10 triangles into fewer convex polygons.
	if len(nm.Polys) >= 10 {
		t.Fatalf("expected convex polygon merging to reduce 10 tris, got %d polys", len(nm.Polys))
	}

	// Path from floor corner to top of walkable ramp must succeed.
	path := nm.FindPath([3]float64{0.2, 0, 0.2}, [3]float64{3.8, 0.9, 1.8})
	if !path.Found {
		t.Fatalf("expected path from floor to ramp, got Found=false")
	}
	if len(path.PolyIDs) == 0 || path.Length <= 0 {
		t.Fatalf("invalid path: %+v", path)
	}
}

func TestNavMeshHeadroomRaycast(t *testing.T) {
	var tris [][3][3]float64
	// Left floor [0,2]x[0,2] at y=0 (open sky / high ceiling at y=3.0).
	tris = append(tris, navQuadTris(0, 0, 2, 2, 0)...)
	// High ceiling over left floor at y=3.0 (clearance 3.0 >= 1.8).
	tris = append(tris, navQuadTris(0, 0, 2, 2, 3.0)...)

	// Right floor [2,4]x[0,2] at y=0.
	tris = append(tris, navQuadTris(2, 0, 4, 2, 0)...)
	// Low ceiling over right floor at y=1.2 (clearance 1.2 < 1.8 -> must reject right floor).
	tris = append(tris, navQuadTris(2, 0, 4, 2, 1.2)...)

	nm, err := BuildNavMeshTriangles(tris, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatalf("BuildNavMeshTriangles: %v", err)
	}
	if nm.Stats.HeadroomRejected < 2 {
		t.Fatalf("HeadroomRejected = %d, want >= 2", nm.Stats.HeadroomRejected)
	}
	// Right floor (y=0) is blocked by low ceiling at y=1.2, while left floor (y=0), low ceiling top (y=1.2), and high ceiling top (y=3.0) are walkable.
	// Verify no polygon exists at x in [2,4] with y near 0.
	for _, p := range nm.Polys {
		if p.Centroid[0] > 2.1 && math.Abs(p.Centroid[1]) < 0.1 {
			t.Fatalf("polygon under low ceiling survived headroom filter: %+v", p)
		}
	}
}

func TestNavMeshStepsAndDisconnectedRegions(t *testing.T) {
	var tris [][3][3]float64
	// 3-step staircase: each tread is 1m x 2m (area 2.0 m^2), rising by 0.25m per step.
	tris = append(tris, navQuadTris(0, 0, 1, 2, 0.00)...)
	tris = append(tris, navQuadTris(1, 0, 2, 2, 0.25)...)
	tris = append(tris, navQuadTris(2, 0, 3, 2, 0.50)...)

	// Tiny disconnected island (0.2m x 0.2m = 0.04 m^2 < 0.5 m^2 -> pruned).
	tris = append(tris, navQuadTris(10, 10, 10.2, 10.2, 0)...)

	// Separate reachable-size platform (2m x 2m = 4.0 m^2) far away at x=20..22.
	tris = append(tris, navQuadTris(20, 0, 22, 2, 0)...)

	nm, err := BuildNavMeshTriangles(tris, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatalf("BuildNavMeshTriangles: %v", err)
	}
	if nm.Stats.PrunedIslands != 1 {
		t.Fatalf("PrunedIslands = %d, want 1", nm.Stats.PrunedIslands)
	}
	if nm.Stats.StepConnections < 2 {
		t.Fatalf("StepConnections = %d, want >= 2", nm.Stats.StepConnections)
	}
	if len(nm.Regions) != 2 {
		t.Fatalf("Regions = %d, want 2 (staircase + separate platform)", len(nm.Regions))
	}
	// Largest region first: staircase (6.0 m^2) is region 0, platform (4.0 m^2) is region 1.
	if math.Abs(nm.Regions[0].Area-6.0) > 1e-4 || math.Abs(nm.Regions[1].Area-4.0) > 1e-4 {
		t.Fatalf("unexpected region areas: %+v", nm.Regions)
	}

	// Path up the stairs must succeed.
	upPath := nm.FindPath([3]float64{0.5, 0, 1.0}, [3]float64{2.5, 0.5, 1.0})
	if !upPath.Found {
		t.Fatalf("expected path up stairs, got Found=false")
	}

	// Path across the chasm to the disconnected platform must fail.
	gapPath := nm.FindPath([3]float64{0.5, 0, 1.0}, [3]float64{21.0, 0, 1.0})
	if gapPath.Found {
		t.Fatalf("expected no path across disconnected regions, got %+v", gapPath)
	}

	// With MaxStep=0.1, the 0.25m steps disconnect into 3 separate regions (+ platform = 4).
	strictOpts := scenescatter.DefaultNavMeshOptions()
	strictOpts.MaxStep = 0.1
	nmStrict, err := BuildNavMeshTriangles(tris, strictOpts)
	if err != nil {
		t.Fatalf("BuildNavMeshTriangles strict: %v", err)
	}
	if nmStrict.Stats.StepConnections != 0 {
		t.Fatalf("strict StepConnections = %d, want 0", nmStrict.Stats.StepConnections)
	}
	if len(nmStrict.Regions) != 4 {
		t.Fatalf("strict Regions = %d, want 4", len(nmStrict.Regions))
	}
	noStepPath := nmStrict.FindPath([3]float64{0.5, 0, 1.0}, [3]float64{2.5, 0.5, 1.0})
	if noStepPath.Found {
		t.Fatalf("expected no path up stairs when MaxStep < riser height")
	}
}

func TestNavMeshDeterminismAndGLBExport(t *testing.T) {
	var tris [][3][3]float64
	tris = append(tris, navQuadTris(0, 0, 2, 2, 0)...)
	tris = append(tris, navQuadTris(2, 0, 4, 2, 0)...)
	tris = append(tris, navQuadTris(10, 0, 12, 2, 0)...)

	nm1, err := BuildNavMeshTriangles(tris, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatalf("BuildNavMeshTriangles #1: %v", err)
	}

	// Reverse triangle order and confirm identical output.
	rev := make([][3][3]float64, len(tris))
	for i := range tris {
		rev[i] = tris[len(tris)-1-i]
	}
	nm2, err := BuildNavMeshTriangles(rev, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatalf("BuildNavMeshTriangles #2: %v", err)
	}
	if len(nm1.Polys) != len(nm2.Polys) || len(nm1.Regions) != len(nm2.Regions) {
		t.Fatalf("non-deterministic counts: (%d,%d) vs (%d,%d)", len(nm1.Polys), len(nm1.Regions), len(nm2.Polys), len(nm2.Regions))
	}
	if math.Abs(nm1.TotalArea-nm2.TotalArea) > 1e-9 {
		t.Fatalf("non-deterministic area: %v vs %v", nm1.TotalArea, nm2.TotalArea)
	}

	// Export visual GLB lifted by 0.02m and verify it reloads cleanly.
	glbBytes, err := scenenavmesh.EncodeNavMeshGLB(nm1, scenescatter.DefaultNavVisualLift)
	if err != nil {
		t.Fatalf("EncodeNavMeshGLB: %v", err)
	}
	if len(glbBytes) < 20 {
		t.Fatalf("exported GLB too small: %d bytes", len(glbBytes))
	}
	memFS := fstest.MapFS{
		"nav.glb": &fstest.MapFile{Data: glbBytes},
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(memFS, "nav.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("LoadModelFS nav.glb: %v (diags=%v)", err, ds)
	}
	meshes := sceneclothedit3.WorldMeshes(sc)
	if len(meshes) == 0 || len(meshes[0].Verts) == 0 {
		t.Fatalf("reloaded nav.glb has no meshes")
	}
	for _, v := range meshes[0].Verts {
		if math.Abs(v[1]-scenescatter.DefaultNavVisualLift) > 1e-4 {
			t.Fatalf("expected navmesh vertex lifted to y=%.4f, got %.6f", scenescatter.DefaultNavVisualLift, v[1])
		}
	}
}

// navBoxTris returns the closed box [x0,x1] x [y0,y1] x [z0,z1] with outward-wound faces.
func navBoxTris(x0, y0, z0, x1, y1, z1 float64) [][3][3]float64 {
	tris := navQuadTris(x0, z0, x1, z1, y1)
	for _, t := range navQuadTris(x0, z0, x1, z1, y0) {
		tris = append(tris, [3][3]float64{t[0], t[2], t[1]})
	}
	tris = append(tris, navWallTris(x0, x1, z0, y0, y1)...)
	tris = append(tris, navWallTris(x0, x1, z1, y0, y1)...)
	for _, x := range []float64{x0, x1} {
		a, b, c, d := [3]float64{x, y0, z0}, [3]float64{x, y0, z1}, [3]float64{x, y1, z1}, [3]float64{x, y1, z0}
		tris = append(tris, [3][3]float64{a, b, c}, [3][3]float64{a, c, d})
	}
	return tris
}

func TestNavMeshHeadroomStepUpLedgesAndLowOverhangs(t *testing.T) {
	var tris [][3][3]float64
	// Floor [0,2] with a 4 cm skirting board along z=0, 14 cm tall: a ledge the agent steps onto, not a ceiling, so the floor keeps its headroom.
	tris = append(tris, navQuadTris(0, 0, 2, 2, 0)...)
	tris = append(tris, navBoxTris(0, 0, 0, 2, 0.14, 0.04)...)
	// Floor [3,5] under a slab from 1.0 m to 1.3 m.
	tris = append(tris, navQuadTris(3, 0, 5, 2, 0)...)
	tris = append(tris, navBoxTris(3, 1.0, 0, 5, 1.3, 2)...)
	// Floor [6,8] under a slab from 0.2 m to 0.35 m: its top is within a step, but its underside is a ceiling 0.2 m up.
	tris = append(tris, navQuadTris(6, 0, 8, 2, 0)...)
	tris = append(tris, navBoxTris(6, 0.2, 0, 8, 0.35, 2)...)

	nm, err := BuildNavMeshTriangles(tris, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatal(err)
	}
	var floorArea [3]float64
	for _, p := range nm.Polys {
		if math.Abs(p.Centroid[1]) < 1e-6 {
			floorArea[int(p.Centroid[0]/3)] += p.Area
		}
	}
	if math.Abs(floorArea[0]-4) > 1e-6 {
		t.Errorf("floor beside the skirting board has %.3f m² walkable, want 4", floorArea[0])
	}
	if floorArea[1] != 0 || floorArea[2] != 0 {
		t.Errorf("floor under low overhangs survived the headroom test: %.3f and %.3f m²", floorArea[1], floorArea[2])
	}
}

func TestNavMeshClimbsGeneratedStairs(t *testing.T) {
	// Stone has closed risers and box newels, metal open risers, tube rails and mid-rails; both have railings on both sides and treads whose nosing hangs over the tread below.
	for _, style := range []string{StairsStyleStone, StairsStyleMetal} {
		t.Run(style, func(t *testing.T) {
			visual, _, st, err := BuildStairs(StairsSpec{Style: style, BottomLanding: 1, TopLanding: 1.2})
			if err != nil {
				t.Fatal(err)
			}
			in, err := NavMeshInputOf(visual)
			if err != nil {
				t.Fatal(err)
			}
			// The floor runs up to the stairs' footprint, as a level's floor does, so the landing's edges meet it.
			end := st.ExitAnchor[2]
			half := st.Width / 2
			tris := in.Tris
			tris = append(tris, navQuadTris(-3, -3, 3, 0, 0)...)
			tris = append(tris, navQuadTris(-3, 0, -half, end, 0)...)
			tris = append(tris, navQuadTris(half, 0, 3, end, 0)...)
			nm, err := BuildNavMeshTriangles(tris, scenescatter.DefaultNavMeshOptions())
			if err != nil {
				t.Fatal(err)
			}
			for i := range st.StepCount {
				y := float64(i+1) * st.RiserHeight
				z := st.BottomLanding + (float64(i)+0.5)*st.TreadDepth
				for _, x := range []float64{-0.6, 0, 0.6} {
					if _, at := nm.Locate([3]float64{x, y + 0.05, z}); math.Abs(at[1]-y) > 1e-3 || math.Abs(at[0]-x) > 1e-6 || math.Abs(at[2]-z) > 1e-6 {
						t.Errorf("tread %d at (%.2f, %.3f, %.3f) is not walkable: nearest %v", i, x, y, z, at)
					}
				}
			}
			start := [3]float64{0, 0, -1.5}
			goal := [3]float64{0, st.Height, end - 0.6}
			p := nm.FindPath(start, goal)
			if !p.Found {
				t.Fatalf("no path from the floor at %v up the stairs to %v", start, goal)
			}
			if last := p.Waypoints[len(p.Waypoints)-1]; math.Abs(last[1]-st.Height) > 1e-3 {
				t.Errorf("path ends at %v, want the top landing at y=%.2f", last, st.Height)
			}
		})
	}
}

func TestNavMeshFloorUnderRugTrim(t *testing.T) {
	rug, _, err := BuildFurniture(FurnitureSpec{Piece: FurniturePieceRug, Seed: 3})
	if err != nil {
		t.Fatal(err)
	}
	in, err := NavMeshInputOf(rug)
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, tr := range in.Tris {
		for _, v := range tr {
			for k := range 3 {
				lo[k], hi[k] = math.Min(lo[k], v[k]), math.Max(hi[k], v[k])
			}
		}
	}
	// A floor of 0.5 m tiles under the rug: the corners of the tiles at z = ±1 lie under the trim along the rug's ends, whose underside sits 14 mm up.
	tris := in.Tris
	for x := -3.0; x < 3; x += 0.5 {
		for z := -3.0; z < 3; z += 0.5 {
			tris = append(tris, navQuadTris(x, z, x+0.5, z+0.5, 0)...)
		}
	}
	nm, err := BuildNavMeshTriangles(tris, scenescatter.DefaultNavMeshOptions())
	if err != nil {
		t.Fatal(err)
	}
	const margin = 0.02
	for x := -2.95; x < 3; x += 0.1 {
		for z := -2.95; z < 3; z += 0.1 {
			if x > lo[0]-margin && x < hi[0]+margin && z > lo[2]-margin && z < hi[2]+margin {
				continue
			}
			if _, at := nm.Locate([3]float64{x, 0, z}); math.Abs(at[1]) > 1e-6 || math.Abs(at[0]-x) > 1e-6 || math.Abs(at[2]-z) > 1e-6 {
				t.Fatalf("floor at (%.2f, %.2f) beside the rug is not walkable: nearest %v", x, z, at)
			}
		}
	}
	// Under the trim the floor has no headroom; the rug's top is walked on instead.
	trim := [3]float64{0, 0, hi[2] - 0.075 - 0.1}
	if _, at := nm.Locate(trim); at[1] < 0.01 {
		t.Errorf("floor under the rug's trim at %v is walkable: nearest %v", trim, at)
	}
	if _, at := nm.Locate([3]float64{0, hi[1], 0}); at[1] < 0.01 || math.Abs(at[0]) > 1e-6 || math.Abs(at[2]) > 1e-6 {
		t.Errorf("rug top is not walkable: nearest %v", at)
	}
}

// TestNavMeshHeightBand keeps one floor of a two-storey level with MinY and MaxY, and draws a styled overlay as one material of the given name and colour lifted by the given height.
func TestNavMeshHeightBand(t *testing.T) {
	var tris [][3][3]float64
	tris = append(tris, navQuadTris(0, 0, 4, 4, 0)...)
	tris = append(tris, navQuadTris(10, 0, 14, 4, 3)...)
	opts := scenescatter.DefaultNavMeshOptions()
	opts.AgentHeight = 0
	lo, hi := 1.0, 5.0
	opts.MinY, opts.MaxY = &lo, &hi
	nm, err := BuildNavMeshTriangles(tris, opts)
	if err != nil {
		t.Fatalf("BuildNavMeshTriangles: %v", err)
	}
	if nm.Stats.HeightExcluded != 2 || len(nm.Regions) != 1 || math.Abs(nm.TotalArea-16) > 1e-6 {
		t.Fatalf("band [1, 5]: %d excluded, %d regions, %.3f m2; want 2, 1 and 16", nm.Stats.HeightExcluded, len(nm.Regions), nm.TotalArea)
	}
	for _, v := range nm.Vertices {
		if v[1] != 3 {
			t.Fatalf("band [1, 5] kept a vertex at y=%v", v[1])
		}
	}
	hi = 0.5
	if _, err := BuildNavMeshTriangles(tris, opts); err == nil {
		t.Fatal("MinY above MaxY was accepted")
	}

	opts.MinY, opts.MaxY = nil, nil
	nm, err = BuildNavMeshTriangles(tris, opts)
	if err != nil || len(nm.Regions) != 2 {
		t.Fatalf("without a band: %v, %d regions", err, len(nm.Regions))
	}
	sc, err := scenenavmesh.BuildNavMeshSceneStyled(nm, 0.1, scenenavmesh.NavMeshStyle{Name: "walk", Color: &[3]float64{1, 0, 0}})
	if err != nil {
		t.Fatalf("BuildNavMeshSceneStyled: %v", err)
	}
	parts := sc.Built.Drawables[0].Parts
	if len(parts) != 1 || parts[0].Material.Name != "walk" || parts[0].Material.BaseColor.X != 1 || parts[0].Material.BaseColor.Y != 0 {
		t.Fatalf("styled overlay: %d parts, material %+v", len(parts), parts[0].Material)
	}
	for _, p := range parts[0].Mesh.Positions {
		if p.Y != 0.1 && math.Abs(float64(p.Y)-3.1) > 1e-6 {
			t.Fatalf("styled overlay vertex at y=%v, want lifted by 0.1", p.Y)
		}
	}
}
