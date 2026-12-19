package sceneboids

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeSlopedRampScene(name string, angleDeg, size float64) (*sceneclothedit1.Scene, [3]float64) {
	rad := angleDeg * math.Pi / 180
	c := math.Cos(rad)
	s := math.Sin(rad)
	h := size * 0.5
	// Ramp tilted around Z: rises along +X, normal = (-sin(angle), cos(angle), 0).
	verts := []math3d.Vec3{
		{X: float32(-h * c), Y: float32(-h * s), Z: float32(-h)},
		{X: float32(-h * c), Y: float32(-h * s), Z: float32(h)},
		{X: float32(h * c), Y: float32(h * s), Z: float32(h)},
		{X: float32(h * c), Y: float32(h * s), Z: float32(-h)},
	}
	m := render3d.Mesh{
		Positions: verts,
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode(name)
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{
		Node:   n,
		Object: name,
		Parts: []scenemodel.Part{{
			Mesh:       m,
			MeshID:     1,
			MaterialID: 1,
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.4, Y: 0.5, Z: 0.4, W: 1}},
		}},
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	normal := [3]float64{-s, c, 0}
	return &sceneclothedit1.Scene{Path: name + ".glb", Built: built}, normal
}

func TestSettlePropsFlatFloorAndEarlySleep(t *testing.T) {
	crate := makeUnitBoxScene("crate", math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.3, W: 1})
	res, stats, err := SettleProps(nil, []*sceneclothedit1.Scene{crate}, SettleOptions{
		Count:          1,
		DropHeight:     1.5,
		DropHeightSet:  true,
		Spread:         0,
		SpreadSet:      true,
		Seed:           1,
		Steps:          120,
		RandomRotation: false,
		RandomRotSet:   true,
	})
	if err != nil {
		t.Fatalf("SettleProps: %v", err)
	}
	if len(res) != 1 {
		t.Fatalf("expected 1 settled prop, got %d", len(res))
	}
	if !res[0].Settled || stats.SettledCount != 1 {
		t.Fatalf("expected prop to settle, got %+v stats=%+v", res[0], stats)
	}
	if !stats.EarlySleep || stats.StepsRun >= 120 {
		t.Fatalf("expected early sleep before 120 steps, got stats=%+v", stats)
	}
	// Unit box has bottom at local y=0, so resting flat on Y=0 gives nodePos.y ≈ 0.
	if math.Abs(res[0].Pos[1]) > 0.02 {
		t.Fatalf("expected crate bottom on Y=0, got pos=%v", res[0].Pos)
	}
}

func TestSettlePropsDeterministicAndPileSeparation(t *testing.T) {
	rockA := makeUnitBoxScene("rockA", math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})
	rockB := makeUnitBoxScene("rockB", math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.3, W: 1})
	opts := SettleOptions{
		Count:         12,
		DropHeight:    1.5,
		DropHeightSet: true,
		Spread:        1.8,
		SpreadSet:     true,
		ScaleMin:      0.4,
		ScaleMax:      0.8,
		Seed:          42,
		Steps:         120,
	}
	a, statsA, err := SettleProps(nil, []*sceneclothedit1.Scene{rockA, rockB}, opts)
	if err != nil {
		t.Fatalf("first SettleProps: %v", err)
	}
	b, statsB, err := SettleProps(nil, []*sceneclothedit1.Scene{rockA, rockB}, opts)
	if err != nil {
		t.Fatalf("second SettleProps: %v", err)
	}
	if statsA != statsB || len(a) != len(b) || len(a) != 12 {
		t.Fatalf("determinism mismatch: stats %+v vs %+v", statsA, statsB)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("prop %d differed across identical seeds: %+v vs %+v", i, a[i], b[i])
		}
		if a[i].Scale < 0.4 || a[i].Scale > 0.8 {
			t.Fatalf("prop %d scale out of range: %v", i, a[i].Scale)
		}
		// Compute lowest OBB corner in world space; must not sink noticeably below Y=0.
		he := [3]float64{0.5 * a[i].Scale, 0.5 * a[i].Scale, 0.5 * a[i].Scale}
		com := scenecore1.Add3(a[i].Pos, scenescatter.QuatRotateVec(a[i].Quat, [3]float64{0, 0.5 * a[i].Scale, 0}))
		minY := math.Inf(1)
		for sx := -1.0; sx <= 1.0; sx += 2.0 {
			for sy := -1.0; sy <= 1.0; sy += 2.0 {
				for sz := -1.0; sz <= 1.0; sz += 2.0 {
					c := scenecore1.Add3(com, scenescatter.QuatRotateVec(a[i].Quat, [3]float64{sx * he[0], sy * he[1], sz * he[2]}))
					if c[1] < minY {
						minY = c[1]
					}
				}
			}
		}
		if minY < -0.05 {
			t.Fatalf("prop %d sank below Y=0: minCornerY=%.4f pos=%v", i, minY, a[i].Pos)
		}
	}
	if statsA.SettledCount < 10 {
		t.Fatalf("expected almost all props settled, got %d/%d (stats=%+v)", statsA.SettledCount, statsA.Count, statsA)
	}

	opts.Seed = 99
	c, _, err := SettleProps(nil, []*sceneclothedit1.Scene{rockA, rockB}, opts)
	if err != nil {
		t.Fatalf("third SettleProps: %v", err)
	}
	if c[0].Pos == a[0].Pos {
		t.Fatalf("different seeds produced identical first prop position: %v", c[0].Pos)
	}
}

func TestSettlePropsCrateStack(t *testing.T) {
	crate := makeUnitBoxScene("crate", math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.3, W: 1})
	res, stats, err := SettleProps(nil, []*sceneclothedit1.Scene{crate}, SettleOptions{
		Count:          3,
		DropHeight:     0.2,
		DropHeightSet:  true,
		Spread:         0,
		SpreadSet:      true,
		Seed:           1,
		Steps:          120,
		RandomRotation: false,
		RandomRotSet:   true,
	})
	if err != nil {
		t.Fatalf("SettleProps stack: %v", err)
	}
	if stats.SettledCount != 3 {
		t.Fatalf("expected all 3 stacked crates settled, got %+v", stats)
	}
	// Crates should rest near y = 0, 1, 2 (each unit height 1.0).
	for i, sp := range res {
		wantY := float64(i)
		if math.Abs(sp.Pos[1]-wantY) > 0.08 {
			t.Fatalf("crate %d expected y≈%.1f, got %.4f (all=%+v)", i, wantY, sp.Pos[1], res)
		}
	}
}

func TestSettlePropsSlopeAlignment(t *testing.T) {
	ramp, rampNormal := makeSlopedRampScene("ramp", 20, 12)
	crate := makeUnitBoxScene("crate", math3d.Vec4{X: 0.6, Y: 0.5, Z: 0.4, W: 1})

	res, stats, err := SettleProps(ramp, []*sceneclothedit1.Scene{crate}, SettleOptions{
		Count:          1,
		DropHeight:     1.0,
		DropHeightSet:  true,
		Spread:         0,
		SpreadSet:      true,
		Seed:           3,
		Steps:          160,
		Friction:       0.8,
		FrictionSet:    true,
		RandomRotation: false,
		RandomRotSet:   true,
	})
	if err != nil {
		t.Fatalf("SettleProps slope: %v", err)
	}
	if stats.GroundTris != 2 {
		t.Fatalf("expected 2 ground tris, got %d", stats.GroundTris)
	}
	// Check that one of the box's 6 face axes aligns closely with the 20-deg ramp normal.
	axes := obbAxes(res[0].Quat)
	bestDot := 0.0
	for _, ax := range axes {
		d := math.Abs(scenecore3.Dot3(ax, rampNormal))
		if d > bestDot {
			bestDot = d
		}
	}
	if bestDot < 0.96 {
		t.Fatalf("expected crate to align onto 20-deg slope (normal=%v), best face dot=%.4f rotDeg=%v", rampNormal, bestDot, res[0].RotDeg)
	}
	// Verify crate rests on the ramp surface (signed distance from COM to ramp plane ≈ 0.5).
	com := scenecore1.Add3(res[0].Pos, scenescatter.QuatRotateVec(res[0].Quat, [3]float64{0, 0.5, 0}))
	planeDist := scenecore3.Dot3(com, rampNormal)
	if math.Abs(planeDist-0.5) > 0.08 {
		t.Fatalf("expected crate COM 0.5m above ramp plane, got %.4f (pos=%v)", planeDist, res[0].Pos)
	}
}

func TestBuildSettledSceneAndExportGLB(t *testing.T) {
	ramp, _ := makeSlopedRampScene("terrain", 10, 10)
	propA := makeUnitBoxScene("rockA", math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})
	propB := makeUnitBoxScene("crateB", math3d.Vec4{X: 0.7, Y: 0.4, Z: 0.2, W: 1})

	settled, _, err := SettleProps(ramp, []*sceneclothedit1.Scene{propA, propB}, SettleOptions{
		Count:         10,
		DropHeight:    1.2,
		DropHeightSet: true,
		Spread:        1.5,
		SpreadSet:     true,
		ScaleMin:      0.3,
		ScaleMax:      0.5,
		Seed:          7,
		Steps:         120,
	})
	if err != nil {
		t.Fatalf("SettleProps: %v", err)
	}

	sc, err := BuildSettledScene("pile", ramp, []*sceneclothedit1.Scene{propA, propB}, settled, true)
	if err != nil {
		t.Fatalf("BuildSettledScene: %v", err)
	}
	if len(sc.Built.Drawables) != 1+len(settled) {
		t.Fatalf("expected %d drawables, got %d", 1+len(settled), len(sc.Built.Drawables))
	}
	if sc.Built.Meshes != 3 {
		t.Fatalf("expected 3 shared meshes (ground + 2 props), got %d", sc.Built.Meshes)
	}

	glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if len(glb) < 100 || report.Meshes != 3 {
		t.Fatalf("unexpected GLB export: bytes=%d report=%+v", len(glb), report)
	}
}

func TestSettlePropsValidationErrors(t *testing.T) {
	crate := makeUnitBoxScene("crate", math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})
	if _, _, err := SettleProps(nil, nil, SettleOptions{}); err == nil {
		t.Fatal("expected error for empty props")
	}
	if _, _, err := SettleProps(nil, []*sceneclothedit1.Scene{crate}, SettleOptions{Count: -1}); err == nil {
		t.Fatal("expected error for negative count")
	}
	if _, _, err := SettleProps(nil, []*sceneclothedit1.Scene{crate}, SettleOptions{DropHeight: -1}); err == nil {
		t.Fatal("expected error for negative drop height")
	}
	if _, _, err := SettleProps(nil, []*sceneclothedit1.Scene{crate}, SettleOptions{Spread: -1}); err == nil {
		t.Fatal("expected error for negative spread")
	}
	if _, _, err := SettleProps(nil, []*sceneclothedit1.Scene{crate}, SettleOptions{ScaleMin: 2, ScaleMax: 1}); err == nil {
		t.Fatal("expected error for scaleMin > scaleMax")
	}
	if _, _, err := SettleProps(nil, []*sceneclothedit1.Scene{crate}, SettleOptions{Restitution: 1.5}); err == nil {
		t.Fatal("expected error for restitution > 1")
	}
	if _, _, err := SettleProps(nil, []*sceneclothedit1.Scene{crate}, SettleOptions{Weights: []float64{1, 2}}); err == nil {
		t.Fatal("expected error for mismatched weights")
	}
}
