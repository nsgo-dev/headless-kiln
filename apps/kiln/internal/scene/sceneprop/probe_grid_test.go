package sceneprop

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeBoxPart(center, size [3]float32, mat scenemodel.Material, id uint32) scenemodel.Part {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cx, cy, cz := center[0], center[1], center[2]
	// 6 faces, 4 verts each, outward-facing CCW winding.
	type face struct {
		n [3]float32
		v [4][3]float32
	}
	faces := []face{
		{n: [3]float32{1, 0, 0}, v: [4][3]float32{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: [3]float32{-1, 0, 0}, v: [4][3]float32{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{n: [3]float32{0, 1, 0}, v: [4][3]float32{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: [3]float32{0, -1, 0}, v: [4][3]float32{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		{n: [3]float32{0, 0, 1}, v: [4][3]float32{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: [3]float32{0, 0, -1}, v: [4][3]float32{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}
	var pos, nrm []math3d.Vec3
	var idx []uint32
	for _, f := range faces {
		base := uint32(len(pos))
		for _, v := range f.v {
			pos = append(pos, math3d.Vec3{X: cx + v[0], Y: cy + v[1], Z: cz + v[2]})
			nrm = append(nrm, math3d.Vec3{X: f.n[0], Y: f.n[1], Z: f.n[2]})
		}
		idx = append(idx, base, base+1, base+2, base, base+2, base+3)
	}
	return scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: pos,
			Normals:   nrm,
			Indices:   idx,
		},
		MeshID:     id,
		MaterialID: id,
		Material:   mat,
	}
}

func makeQuadPart(y, halfSize float32, mat scenemodel.Material, id uint32) scenemodel.Part {
	// Upward-facing (+Y) single-sided floor quad at height y.
	pos := []math3d.Vec3{
		{X: -halfSize, Y: y, Z: halfSize},
		{X: halfSize, Y: y, Z: halfSize},
		{X: halfSize, Y: y, Z: -halfSize},
		{X: -halfSize, Y: y, Z: -halfSize},
	}
	nrm := []math3d.Vec3{
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
	}
	idx := []uint32{0, 1, 2, 0, 2, 3}
	return scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: pos,
			Normals:   nrm,
			Indices:   idx,
		},
		MeshID:     id,
		MaterialID: id,
		Material:   mat,
	}
}

func wrapPartsAsScene(parts []scenemodel.Part, env scenemodel.Environment) *sceneclothedit1.Scene {
	root := scene3d.NewNode("world")
	obj := scene3d.NewNode("level")
	_ = root.AddChild(obj)
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Layers:  map[string]*scene3d.Node{"world": root},
			Objects: map[string]*scene3d.Node{"level": obj},
		},
		Drawables: []*scenemodel.Drawable{{
			Node:   obj,
			Object: "level",
			Parts:  parts,
		}},
		Environment: env,
		Meshes:      len(parts),
		Materials:   len(parts),
	}
	return &sceneclothedit1.Scene{Path: "test.scene.yaml", Built: built}
}

func TestProbeGridUniformSkySH9(t *testing.T) {
	// Empty scene with explicit bounds and uniform sky radiance C = (0.4, 0.6, 0.8).
	env := scenemodel.Environment{
		Present:  true,
		SkyKind:  sceneformat.SkyColor,
		SkyColor: math3d.Vec3{X: 0.4, Y: 0.6, Z: 0.8},
	}
	sc := wrapPartsAsScene(nil, env)
	opts := scenepyramid.ProbeGridOptions{
		Min:         [3]float64{-1, 0, -1},
		Max:         [3]float64{1, 2, 1},
		HasMin:      true,
		HasMax:      true,
		Grid:        [3]int{1, 1, 1},
		PruneInside: true,
		Samples:     256,
		Bounces:     1,
	}
	pg, err := BuildProbeGrid(sc, opts)
	if err != nil {
		t.Fatalf("BuildProbeGrid: %v", err)
	}
	if len(pg.Probes) != 1 {
		t.Fatalf("expected 1 probe, got %d", len(pg.Probes))
	}
	pr := pg.Probes[0]
	if pr.SkyVisibility != 1.0 {
		t.Fatalf("expected skyVisibility=1.0, got %v", pr.SkyVisibility)
	}
	// Uniform radiance C integrates to E(n) = pi * C in every direction.
	for _, dir := range [][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, -1}, {-0.577, -0.577, 0.577}} {
		irr := scenepyramid.EvaluateProbeSH9(pr.SH9, dir)
		want := [3]float64{0.4 * math.Pi, 0.6 * math.Pi, 0.8 * math.Pi}
		for c := range 3 {
			if math.Abs(float64(irr[c])-want[c]) > 0.05 {
				t.Errorf("dir %v channel %d: got %.4f, want %.4f", dir, c, irr[c], want[c])
			}
		}
	}
}

func TestProbeGridSolidInteriorPruning(t *testing.T) {
	// A 4x4x4 solid pillar centered at (0, 2, 0) inside a [-6, 6] x [0, 4] x [-6, 6] volume.
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.8}
	sc := wrapPartsAsScene([]scenemodel.Part{
		makeBoxPart([3]float32{0, 2, 0}, [3]float32{4, 4, 4}, mat, 1),
	}, scenemodel.Environment{})

	baseOpts := scenepyramid.ProbeGridOptions{
		Min:     [3]float64{-6, 0, -6},
		Max:     [3]float64{6, 4, 6},
		HasMin:  true,
		HasMax:  true,
		Grid:    [3]int{3, 1, 3}, // centers at x,z in {-4, 0, 4}, y = 2 -> (0, 2, 0) is dead center inside the box!
		Samples: 32,
		Bounces: 1,
	}

	optsPrune := baseOpts
	optsPrune.PruneInside = true
	pruned, err := BuildProbeGrid(sc, optsPrune)
	if err != nil {
		t.Fatalf("BuildProbeGrid prune: %v", err)
	}
	if pruned.Stats.PrunedInside != 1 {
		t.Fatalf("expected exactly 1 probe pruned inside solid box, got %d (baked=%d)", pruned.Stats.PrunedInside, len(pruned.Probes))
	}
	if len(pruned.Probes) != 8 {
		t.Fatalf("expected 8 surviving probes, got %d", len(pruned.Probes))
	}
	for _, p := range pruned.Probes {
		if math.Abs(p.Pos[0]) < 1.9 && math.Abs(p.Pos[2]) < 1.9 {
			t.Errorf("probe at %v should have been pruned inside solid box", p.Pos)
		}
	}

	optsNoPrune := baseOpts
	optsNoPrune.PruneInside = false
	unpruned, err := BuildProbeGrid(sc, optsNoPrune)
	if err != nil {
		t.Fatalf("BuildProbeGrid no prune: %v", err)
	}
	if len(unpruned.Probes) != 9 || unpruned.Stats.PrunedInside != 0 {
		t.Fatalf("expected 9 probes with PruneInside=false, got %d (pruned=%d)", len(unpruned.Probes), unpruned.Stats.PrunedInside)
	}
}

func TestProbeGridBeneathTerrainPruning(t *testing.T) {
	// Single-sided floor at y=0, volume spanning y in [-2, 2] with ny=2 -> probes at y=-1 (beneath) and y=+1 (above).
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.4, Y: 0.6, Z: 0.3, W: 1}, Roughness: 0.9}
	sc := wrapPartsAsScene([]scenemodel.Part{
		makeQuadPart(0, 10, mat, 1),
	}, scenemodel.Environment{})

	pg, err := BuildProbeGrid(sc, scenepyramid.ProbeGridOptions{
		Min:         [3]float64{-2, -2, -2},
		Max:         [3]float64{2, 2, 2},
		HasMin:      true,
		HasMax:      true,
		Grid:        [3]int{2, 2, 2},
		PruneInside: true,
		Samples:     32,
		Bounces:     1,
	})
	if err != nil {
		t.Fatalf("BuildProbeGrid: %v", err)
	}
	if pg.Stats.PrunedInside != 4 {
		t.Fatalf("expected 4 probes pruned beneath terrain, got %d", pg.Stats.PrunedInside)
	}
	if len(pg.Probes) != 4 {
		t.Fatalf("expected 4 probes above terrain, got %d", len(pg.Probes))
	}
	for _, p := range pg.Probes {
		if p.Pos[1] <= 0 {
			t.Errorf("probe at %v should have been pruned beneath terrain", p.Pos)
		}
	}
}

func TestProbeGridFloorSnapping(t *testing.T) {
	// Two-story level: ground floor at y=0 and upper floor at y=4.
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.8}
	sc := wrapPartsAsScene([]scenemodel.Part{
		makeQuadPart(0, 5, mat, 1),
		makeQuadPart(4, 5, mat, 2),
	}, scenemodel.Environment{})

	pg, err := BuildProbeGrid(sc, scenepyramid.ProbeGridOptions{
		Grid:        [3]int{2, 1, 2},
		PruneInside: true,
		FloorOffset: 1.5,
		Samples:     32,
		Bounces:     1,
	})
	if err != nil {
		t.Fatalf("BuildProbeGrid floor snap: %v", err)
	}
	// 2x2 columns * 2 stories = 8 probes at y=1.5 and y=5.5.
	if len(pg.Probes) != 8 {
		t.Fatalf("expected 8 floor-snapped probes across 2 stories, got %d", len(pg.Probes))
	}
	lowCount, highCount := 0, 0
	for _, p := range pg.Probes {
		switch {
		case math.Abs(p.Pos[1]-1.5) < 1e-3:
			lowCount++
		case math.Abs(p.Pos[1]-5.5) < 1e-3:
			highCount++
		default:
			t.Errorf("unexpected snapped height %v", p.Pos[1])
		}
	}
	if lowCount != 4 || highCount != 4 {
		t.Fatalf("expected 4 probes at y=1.5 and 4 at y=5.5, got low=%d high=%d", lowCount, highCount)
	}
}

func TestProbeGridOneBounceColorBleedAndShadows(t *testing.T) {
	// Red wall at x=+3, blue wall at x=-3, black sky, directional sun shining from overhead-angled so both walls are lit.
	redMat := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 0.05, Z: 0.05, W: 1}, Roughness: 0.9}
	blueMat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.05, Y: 0.1, Z: 1, W: 1}, Roughness: 0.9}
	darkEnv := scenemodel.Environment{
		Present:  true,
		SkyKind:  sceneformat.SkyColor,
		SkyColor: math3d.Vec3{X: 0, Y: 0, Z: 0},
	}

	// Build two scenes: one open to the directional lights, one with a roof occluder blocking the red wall's light.
	redWall := makeBoxPart([3]float32{3, 2, 0}, [3]float32{0.4, 6, 8}, redMat, 1)
	blueWall := makeBoxPart([3]float32{-3, 2, 0}, [3]float32{0.4, 6, 8}, blueMat, 2)

	scLit := wrapPartsAsScene([]scenemodel.Part{redWall, blueWall}, darkEnv)
	opts := scenepyramid.ProbeGridOptions{
		Min:         [3]float64{0, 2, 0},
		Max:         [3]float64{0, 2, 0},
		HasMin:      true,
		HasMax:      true,
		Grid:        [3]int{1, 1, 1},
		PruneInside: true,
		Samples:     256,
		Bounces:     1,
		ExtraDirectionalLights: []scenepyramid.ProbeDirectionalLight{
			// Light shining toward +X hits the inner (-X) face of the red wall.
			{Direction: [3]float64{1, -0.2, 0}, Color: [3]float64{1, 1, 1}, Intensity: 6.0},
			// Light shining toward -X hits the inner (+X) face of the blue wall.
			{Direction: [3]float64{-1, -0.2, 0}, Color: [3]float64{1, 1, 1}, Intensity: 6.0},
		},
	}

	pgLit, err := BuildProbeGrid(scLit, opts)
	if err != nil {
		t.Fatalf("BuildProbeGrid lit: %v", err)
	}
	if len(pgLit.Probes) != 1 {
		t.Fatalf("expected 1 probe, got %d", len(pgLit.Probes))
	}
	sh := pgLit.Probes[0].SH9

	// Facing +X (toward red wall) should be predominantly red; facing -X (toward blue wall) predominantly blue.
	posX := scenepyramid.EvaluateProbeSH9(sh, [3]float64{1, 0, 0})
	negX := scenepyramid.EvaluateProbeSH9(sh, [3]float64{-1, 0, 0})
	if posX[0] <= posX[2]*2.0 || posX[0] < 0.2 {
		t.Errorf("expected strong red bounce from +X wall, got RGB=%v", posX)
	}
	if negX[2] <= negX[0]*2.0 || negX[2] < 0.2 {
		t.Errorf("expected strong blue bounce from -X wall, got RGB=%v", negX)
	}

	// Now place an opaque blocker between the origin and the red wall's light so shadow rays block the red wall.
	// Since the light illuminating the red wall comes from -X (traveling +X), the blue wall is at x=-3!
	// Wait: a ray from the red wall toward (-1, 0.2, 0) actually passes over or hits the blue wall only if tall enough.
	// Let's test a direct shadow blocker right in front of the red wall (at x=2.0, thin dark slab) for a single light.
	blockerMat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0, Y: 0, Z: 0, W: 1}, Roughness: 1}
	blocker := makeBoxPart([3]float32{2.2, 2, 0}, [3]float32{0.2, 8, 10}, blockerMat, 3)
	scBlocked := wrapPartsAsScene([]scenemodel.Part{redWall, blueWall, blocker}, darkEnv)
	pgBlocked, err := BuildProbeGrid(scBlocked, opts)
	if err != nil {
		t.Fatalf("BuildProbeGrid blocked: %v", err)
	}
	blockedPosX := scenepyramid.EvaluateProbeSH9(pgBlocked.Probes[0].SH9, [3]float64{1, 0, 0})
	if blockedPosX[0] >= posX[0]*0.25 {
		t.Errorf("expected blocker to suppress red bounce: lit=%.4f, blocked=%.4f", posX[0], blockedPosX[0])
	}

	// Verify 0-bounce disables indirect diffuse bounce on non-emissive walls.
	optsZero := opts
	optsZero.Bounces = 0
	pgZero, err := BuildProbeGrid(scLit, optsZero)
	if err != nil {
		t.Fatalf("BuildProbeGrid 0-bounce: %v", err)
	}
	zeroPosX := scenepyramid.EvaluateProbeSH9(pgZero.Probes[0].SH9, [3]float64{1, 0, 0})
	if zeroPosX[0] > 1e-5 || zeroPosX[1] > 1e-5 || zeroPosX[2] > 1e-5 {
		t.Errorf("expected zero irradiance with bounces=0 and black sky, got %v", zeroPosX)
	}
}

func TestProbeGridDeterminismAndDebugGLB(t *testing.T) {
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.4, Z: 0.2, W: 1}, Roughness: 0.8}
	sc := wrapPartsAsScene([]scenemodel.Part{
		makeQuadPart(0, 6, mat, 1),
		makeBoxPart([3]float32{0, 1, 0}, [3]float32{2, 2, 2}, mat, 2),
	}, scenemodel.Environment{})

	opts := scenepyramid.ProbeGridOptions{
		Min:         [3]float64{-4, 0, -4},
		Max:         [3]float64{4, 3, 4},
		HasMin:      true,
		HasMax:      true,
		Spacing:     2.0,
		PruneInside: true,
		Samples:     64,
		Bounces:     1,
	}

	g1, err := BuildProbeGrid(sc, opts)
	if err != nil {
		t.Fatalf("BuildProbeGrid #1: %v", err)
	}
	g2, err := BuildProbeGrid(sc, opts)
	if err != nil {
		t.Fatalf("BuildProbeGrid #2: %v", err)
	}
	if !reflect.DeepEqual(g1, g2) {
		t.Fatal("BuildProbeGrid is not deterministic across repeated runs")
	}
	if len(g1.Probes) == 0 {
		t.Fatal("expected non-empty probe grid")
	}

	glb1, err := EncodeProbeGridGLB(g1, 0)
	if err != nil {
		t.Fatalf("EncodeProbeGridGLB #1: %v", err)
	}
	glb2, err := EncodeProbeGridGLB(g1, 0)
	if err != nil {
		t.Fatalf("EncodeProbeGridGLB #2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatal("EncodeProbeGridGLB is not deterministic")
	}
	if len(glb1) < 20 || binary.LittleEndian.Uint32(glb1[0:4]) != 0x46546C67 {
		t.Fatalf("invalid GLB header (len=%d)", len(glb1))
	}
}
