package scene

import (
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func flatPlaneMesh(size float64) ([][3]float64, [][3]int32) {
	h := size * 0.5
	verts := [][3]float64{
		{-h, 0, -h},
		{-h, 0, h},
		{h, 0, h},
		{h, 0, -h},
	}
	tris := [][3]int32{
		{0, 1, 2},
		{0, 2, 3},
	}
	return verts, tris
}

func TestScatterPointsDeterministic(t *testing.T) {
	verts, tris := flatPlaneMesh(10)
	opts := ScatterOptions{
		Count:      40,
		MinDist:    0.6,
		Seed:       42,
		ScaleMin:   0.8,
		ScaleMax:   1.3,
		YawRandom:  true,
		TiltMaxDeg: 10,
	}
	a, statsA, err := ScatterPoints(verts, tris, opts)
	if err != nil {
		t.Fatalf("first scatter: %v", err)
	}
	b, statsB, err := ScatterPoints(verts, tris, opts)
	if err != nil {
		t.Fatalf("second scatter: %v", err)
	}
	if statsA != statsB || len(a) != len(b) || len(a) != 40 {
		t.Fatalf("mismatch: stats %+v vs %+v, len %d vs %d", statsA, statsB, len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("point %d differed across identical seeds: %+v vs %+v", i, a[i], b[i])
		}
	}

	opts.Seed = 99
	c, _, err := ScatterPoints(verts, tris, opts)
	if err != nil {
		t.Fatalf("third scatter: %v", err)
	}
	if len(c) > 0 && a[0].Pos == c[0].Pos {
		t.Fatalf("different seeds produced identical first point: %+v", a[0].Pos)
	}
}

func TestScatterPointsPoissonMinDist(t *testing.T) {
	verts, tris := flatPlaneMesh(6)
	minDist := 1.0
	pts, stats, err := ScatterPoints(verts, tris, ScatterOptions{
		Count:   200,
		MinDist: minDist,
		Seed:    7,
		Sink:    0.05,
	})
	if err != nil {
		t.Fatalf("scatter: %v", err)
	}
	if len(pts) < 10 {
		t.Fatalf("expected at least 10 points on 6x6 plane with minDist=1, got %d (stats %+v)", len(pts), stats)
	}
	for i := range pts {
		for j := i + 1; j < len(pts); j++ {
			dx := pts[i].Pos[0] - pts[j].Pos[0]
			dy := pts[i].Pos[1] - pts[j].Pos[1]
			dz := pts[i].Pos[2] - pts[j].Pos[2]
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d < minDist-1e-5 {
				t.Fatalf("pair (%d,%d) violated minDist %.3f: got %.6f", i, j, minDist, d)
			}
		}
	}
}

func TestScatterPointsSlopeAndHeightFilters(t *testing.T) {
	// Combine a flat floor (normal +Y, y=0), a 30-degree ramp (y in [0, 5]), and a vertical cliff (normal +X).
	rampRise := 5.0
	rampRun := rampRise / math.Tan(30*math.Pi/180)
	verts := [][3]float64{
		// Flat floor at y=0 (2 tris, normal +Y)
		{0, 0, 0}, {0, 0, 4}, {4, 0, 4}, {4, 0, 0},
		// 30-degree ramp rising from y=0 to y=5 along +X (2 tris, normal (-sin30, cos30, 0))
		{4, 0, 0}, {4, 0, 4}, {4 + rampRun, rampRise, 4}, {4 + rampRun, rampRise, 0},
		// Vertical cliff at x=4+rampRun (normal (+1, 0, 0))
		{4 + rampRun, 0, 0}, {4 + rampRun, 0, 4}, {4 + rampRun, 8, 4}, {4 + rampRun, 8, 0},
	}
	tris := [][3]int32{
		{0, 1, 2}, {0, 2, 3},
		{4, 5, 6}, {4, 6, 7},
		{8, 10, 9}, {8, 11, 10},
	}

	// Slope filter 35 deg + height band [1.5, 3.5] must place points ONLY on the middle of the 30-deg ramp.
	pts, stats, err := ScatterPoints(verts, tris, ScatterOptions{
		Count:        50,
		Seed:         11,
		MaxSlopeDeg:  35,
		MaxSlopeSet:  true,
		HasMinHeight: true,
		MinHeight:    1.5,
		HasMaxHeight: true,
		MaxHeight:    3.5,
	})
	if err != nil {
		t.Fatalf("scatter: %v", err)
	}
	if len(pts) != 50 {
		t.Fatalf("expected 50 points, got %d (stats %+v)", len(pts), stats)
	}
	for i, p := range pts {
		if p.Pos[1] < 1.5-1e-5 || p.Pos[1] > 3.5+1e-5 {
			t.Fatalf("point %d outside height band [1.5,3.5]: y=%v", i, p.Pos[1])
		}
		if p.Normal[1] < math.Cos(35*math.Pi/180)-1e-4 {
			t.Fatalf("point %d violated max slope 35 deg: normal=%v", i, p.Normal)
		}
	}

	// Explicit MaxSlopeDeg == 0 must only accept the flat floor (y == 0).
	flatPts, _, err := ScatterPoints(verts, tris, ScatterOptions{
		Count:       20,
		Seed:        3,
		MaxSlopeDeg: 0,
		MaxSlopeSet: true,
	})
	if err != nil {
		t.Fatalf("flat scatter: %v", err)
	}
	if len(flatPts) != 20 {
		t.Fatalf("expected 20 flat points, got %d", len(flatPts))
	}
	for i, p := range flatPts {
		if math.Abs(p.Pos[1]) > 1e-5 {
			t.Fatalf("flat point %d not on y=0 floor: %v", i, p.Pos)
		}
	}
}

func TestScatterPointsDensityAndAlignment(t *testing.T) {
	// 45-degree sloped square with side 2 -> area = 4 m^2, normal = (0, cos45, sin45).
	c45 := math.Sqrt2 * 0.5
	verts := [][3]float64{
		{0, 0, 0},
		{2, 0, 0},
		{2, 2 * c45, -2 * c45},
		{0, 2 * c45, -2 * c45},
	}
	tris := [][3]int32{{0, 1, 2}, {0, 2, 3}}

	// Density 5 pts/m^2 over 4 m^2 => target 20.
	pts, stats, err := ScatterPoints(verts, tris, ScatterOptions{
		Density:     5,
		Seed:        1,
		NormalAlign: 1.0,
		YawRandom:   false,
		Sink:        0.1,
	})
	if err != nil {
		t.Fatalf("scatter: %v", err)
	}
	if stats.TargetCount != 20 || len(pts) != 20 {
		t.Fatalf("expected 20 points from density 5 on 4 m^2, got target=%d placed=%d (area=%.4f)", stats.TargetCount, len(pts), stats.EligibleArea)
	}
	for i, p := range pts {
		up := quatRotateVec(p.Quat, [3]float64{0, 1, 0})
		dot := up[0]*p.Normal[0] + up[1]*p.Normal[1] + up[2]*p.Normal[2]
		if dot < 0.9999 {
			t.Fatalf("point %d normal alignment failed: up=%v normal=%v dot=%v", i, up, p.Normal, dot)
		}
		// Verify Euler YXZ round-trip matches Quat.
		degToRad := float32(math.Pi / 180)
		qEuler := math3d.QuatFromEuler(float32(p.RotDeg[0])*degToRad, float32(p.RotDeg[1])*degToRad, float32(p.RotDeg[2])*degToRad)
		qDot := math.Abs(float64(qEuler.X)*p.Quat[0] + float64(qEuler.Y)*p.Quat[1] + float64(qEuler.Z)*p.Quat[2] + float64(qEuler.W)*p.Quat[3])
		if qDot < 0.999 {
			t.Fatalf("point %d Euler round-trip mismatch: rotDeg=%v quat=%v dot=%v", i, p.RotDeg, p.Quat, qDot)
		}
	}

	// NormalAlign == 0 keeps up == (0,1,0).
	treePts, _, err := ScatterPoints(verts, tris, ScatterOptions{
		Count:       10,
		Seed:        2,
		NormalAlign: 0,
		YawRandom:   true,
	})
	if err != nil {
		t.Fatalf("tree scatter: %v", err)
	}
	for i, p := range treePts {
		up := quatRotateVec(p.Quat, [3]float64{0, 1, 0})
		if math.Abs(up[1]-1) > 1e-6 {
			t.Fatalf("point %d with NormalAlign=0 tilted from +Y: up=%v", i, up)
		}
	}
}

func TestScatterPointsWeightedInstances(t *testing.T) {
	verts, tris := flatPlaneMesh(10)
	pts, _, err := ScatterPoints(verts, tris, ScatterOptions{
		Count:         300,
		Seed:          123,
		InstanceCount: 3,
		Weights:       []float64{0.7, 0.2, 0.1},
		ScaleMin:      0.5,
		ScaleMax:      2.0,
	})
	if err != nil {
		t.Fatalf("scatter: %v", err)
	}
	counts := [3]int{}
	for _, p := range pts {
		if p.Scale < 0.5 || p.Scale > 2.0 {
			t.Fatalf("scale out of range: %v", p.Scale)
		}
		counts[p.InstanceIndex]++
	}
	if counts[0] <= counts[1] || counts[1] <= counts[2] || counts[2] == 0 {
		t.Fatalf("unexpected weighted distribution for [0.7,0.2,0.1]: %v", counts)
	}
}

func makeUnitBoxScene(name string, color math3d.Vec4) *Scene {
	root := scene3d.NewNode("main")
	boxNode := scene3d.NewNode(name)
	_ = root.AddChild(boxNode)
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 0, Z: -0.5}, {X: 0.5, Y: 1, Z: -0.5}, {X: -0.5, Y: 1, Z: -0.5},
			{X: -0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 0, Z: 0.5}, {X: 0.5, Y: 1, Z: 0.5}, {X: -0.5, Y: 1, Z: 0.5},
		},
		Indices: []uint32{
			0, 2, 1, 0, 3, 2,
			4, 5, 6, 4, 6, 7,
			0, 1, 5, 0, 5, 4,
			2, 3, 7, 2, 7, 6,
			0, 4, 7, 0, 7, 3,
			1, 2, 6, 1, 6, 5,
		},
	}
	d := &scenemodel.Drawable{
		Node:   boxNode,
		Object: name,
		Parts: []scenemodel.Part{{
			Mesh:       m,
			MeshID:     1,
			MaterialID: 1,
			Material:   scenemodel.Material{BaseColor: color},
		}},
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: boxNode},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	return &Scene{Path: name + ".glb", Built: built}
}

func TestBuildScatteredSceneAndExportGLB(t *testing.T) {
	surf := makeUnitBoxScene("terrain", math3d.Vec4{X: 0.4, Y: 0.6, Z: 0.3, W: 1})
	propA := makeUnitBoxScene("rockA", math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})
	propB := makeUnitBoxScene("rockB", math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.3, W: 1})

	pts, _, err := ScatterPointsFromScene(surf, ScatterOptions{
		Count:         15,
		MinDist:       0.1,
		Seed:          5,
		MaxSlopeDeg:   45,
		MaxSlopeSet:   true,
		NormalAlign:   0.5,
		ScaleMin:      0.1,
		ScaleMax:      0.2,
		YawRandom:     true,
		InstanceCount: 2,
	})
	if err != nil {
		t.Fatalf("ScatterPointsFromScene: %v", err)
	}
	if len(pts) == 0 {
		t.Fatal("expected placed points on terrain top face")
	}

	sc, err := BuildScatteredScene("forest", surf, []*Scene{propA, propB}, pts, true)
	if err != nil {
		t.Fatalf("BuildScatteredScene: %v", err)
	}
	// 1 surface drawable + len(pts) instanced drawables.
	if len(sc.Built.Drawables) != 1+len(pts) {
		t.Fatalf("expected %d drawables, got %d", 1+len(pts), len(sc.Built.Drawables))
	}
	// Only 3 distinct meshes (surface + propA + propB) thanks to MeshID sharing!
	if sc.Built.Meshes != 3 {
		t.Fatalf("expected 3 shared meshes, got %d", sc.Built.Meshes)
	}

	glb, report, err := ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if len(glb) < 100 || report.Meshes != 3 {
		t.Fatalf("unexpected GLB export: bytes=%d report=%+v", len(glb), report)
	}
}
