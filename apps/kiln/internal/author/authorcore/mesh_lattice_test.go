package authorcore

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mltcMakeTestPillar builds a 2x2x2 box (X in [-1,1], Y in [0,2], Z in [-1,1])
// with optional intermediate Y rings so smoothstep tests can inspect interior slices.
func mltcMakeTestPillar(yRings int) *scenemodel.Built {
	if yRings < 1 {
		yRings = 1
	}
	var positions []math3d.Vec3
	for r := 0; r <= yRings; r++ {
		y := 2.0 * float32(r) / float32(yRings)
		positions = append(positions,
			math3d.Vec3{X: -1, Y: y, Z: -1},
			math3d.Vec3{X: 1, Y: y, Z: -1},
			math3d.Vec3{X: 1, Y: y, Z: 1},
			math3d.Vec3{X: -1, Y: y, Z: 1},
		)
	}
	var indices []uint32
	for r := 0; r < yRings; r++ {
		b := uint32(r * 4)
		t := uint32((r + 1) * 4)
		for side := uint32(0); side < 4; side++ {
			next := (side + 1) % 4
			indices = append(indices,
				b+side, b+next, t+next,
				b+side, t+next, t+side,
			)
		}
	}
	// Bottom cap (ring 0) and top cap (ring yRings).
	top := uint32(yRings * 4)
	indices = append(indices,
		0, 3, 2, 0, 2, 1,
		top+0, top+1, top+2, top+0, top+2, top+3,
	)

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("pillar")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pillar": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "pillar",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "clay",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.65, Z: 0.6, W: 1},
							Roughness: 0.8,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshLatticePresets(t *testing.T) {
	t.Run("cartoon-lean", func(t *testing.T) {
		b := mltcMakeTestPillar(1)
		opts := DefaultMeshLatticeOptions()
		opts.Preset = "cartoon-lean"
		rep, err := LatticeMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("cartoon-lean failed: %v", err)
		}
		if rep.Preset != "cartoon-lean" || rep.MaxDisplacement <= 0 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		// Bottom ring: indices 0..3; top ring: indices 4..7.
		bottomWidthX := float64(pos[1].X - pos[0].X)
		topWidthX := float64(pos[5].X - pos[4].X)
		topCenterX := 0.5 * float64(pos[4].X+pos[5].X)
		topCenterZ := 0.5 * float64(pos[4].Z+pos[6].Z)
		if bottomWidthX >= 2.0-1e-4 {
			t.Fatalf("expected pinched base width < 2.0, got %v", bottomWidthX)
		}
		if topWidthX <= 2.0+1e-4 {
			t.Fatalf("expected flared top width > 2.0, got %v", topWidthX)
		}
		if topCenterX <= 0.1 || topCenterZ <= 0.05 {
			t.Fatalf("expected positive X/Z top lean, got center=(%v, %v)", topCenterX, topCenterZ)
		}
	})

	t.Run("keystone", func(t *testing.T) {
		b := mltcMakeTestPillar(1)
		opts := DefaultMeshLatticeOptions()
		opts.Preset = "keystone"
		rep, err := LatticeMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("keystone failed: %v", err)
		}
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		bottomWidthX := float64(pos[1].X - pos[0].X)
		topWidthX := float64(pos[5].X - pos[4].X)
		if math.Abs(bottomWidthX-1.5) > 1e-4 {
			t.Fatalf("expected bottom width 1.5 (0.75x), got %v", bottomWidthX)
		}
		if math.Abs(topWidthX-2.6) > 1e-4 {
			t.Fatalf("expected top width 2.6 (1.30x), got %v", topWidthX)
		}
		if math.Abs(rep.BoundsMin[2]-(-1.0)) > 1e-5 || math.Abs(rep.BoundsMax[2]-1.0) > 1e-5 {
			t.Fatalf("expected Z bounds [-1, 1], got [%v, %v]", rep.BoundsMin[2], rep.BoundsMax[2])
		}
	})

	t.Run("wedge", func(t *testing.T) {
		b := mltcMakeTestPillar(1)
		opts := DefaultMeshLatticeOptions()
		opts.Preset = "wedge"
		if _, err := LatticeMeshBuilt(b, opts); err != nil {
			t.Fatalf("wedge failed: %v", err)
		}
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		// Top ring: 4=(-1,y,-1) back, 5=(1,y,-1) back, 6=(1,y,1) front, 7=(-1,y,1) front.
		backTopY := float64(pos[4].Y)
		frontTopY := float64(pos[6].Y)
		if math.Abs(backTopY-2.0) > 1e-4 {
			t.Fatalf("expected back top Y = 2.0, got %v", backTopY)
		}
		if math.Abs(frontTopY-0.5) > 1e-4 {
			t.Fatalf("expected front top Y = 0.5, got %v", frontTopY)
		}
		if math.Abs(float64(pos[0].Y)) > 1e-5 || math.Abs(float64(pos[2].Y)) > 1e-5 {
			t.Fatalf("expected flat bottom at Y=0, got back=%v front=%v", pos[0].Y, pos[2].Y)
		}
	})

	t.Run("squash-stretch", func(t *testing.T) {
		b := mltcMakeTestPillar(1)
		opts := DefaultMeshLatticeOptions()
		opts.Preset = "squash-stretch"
		rep, err := LatticeMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("squash-stretch failed: %v", err)
		}
		dx := rep.BoundsMax[0] - rep.BoundsMin[0]
		dy := rep.BoundsMax[1] - rep.BoundsMin[1]
		dz := rep.BoundsMax[2] - rep.BoundsMin[2]
		if math.Abs(dy-1.4) > 1e-4 {
			t.Fatalf("expected squashed height 1.4, got %v", dy)
		}
		if dx <= 2.0 || dz <= 2.0 {
			t.Fatalf("expected expanded XZ > 2.0, got dx=%v dz=%v", dx, dz)
		}
		vol := dx * dy * dz
		if math.Abs(vol-8.0) > 1e-3 {
			t.Fatalf("expected volume preserved near 8.0, got %v", vol)
		}
	})

	t.Run("perspective", func(t *testing.T) {
		b := mltcMakeTestPillar(1)
		opts := DefaultMeshLatticeOptions()
		opts.Preset = "perspective"
		if _, err := LatticeMeshBuilt(b, opts); err != nil {
			t.Fatalf("perspective failed: %v", err)
		}
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		backWidthX := float64(pos[5].X - pos[4].X)
		frontWidthX := float64(pos[6].X - pos[7].X)
		backTopY := float64(pos[4].Y)
		frontTopY := float64(pos[6].Y)
		if math.Abs(backWidthX-1.3) > 1e-4 || math.Abs(frontWidthX-2.0) > 1e-4 {
			t.Fatalf("expected backWidthX=1.3, frontWidthX=2.0; got %v, %v", backWidthX, frontWidthX)
		}
		if math.Abs(backTopY-1.4) > 1e-4 || math.Abs(frontTopY-2.0) > 1e-4 {
			t.Fatalf("expected backTopY=1.4, frontTopY=2.0; got %v, %v", backTopY, frontTopY)
		}
	})
}

func TestMeshLatticeCustomTopScaleX(t *testing.T) {
	b := mltcMakeTestPillar(1)
	opts := DefaultMeshLatticeOptions()
	opts.TopScaleX = 2.0
	rep, err := LatticeMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("custom top-scale-x failed: %v", err)
	}
	pos := b.Drawables[0].Parts[0].Mesh.Positions
	bottomWidthX := float64(pos[1].X - pos[0].X)
	topWidthX := float64(pos[5].X - pos[4].X)
	if math.Abs(bottomWidthX-2.0) > 1e-5 {
		t.Fatalf("expected bottom width fixed at 2.0, got %v", bottomWidthX)
	}
	if math.Abs(topWidthX-4.0) > 1e-5 {
		t.Fatalf("expected top width doubled to 4.0, got %v", topWidthX)
	}
	if math.Abs(rep.MaxDisplacement-1.0) > 1e-5 {
		t.Fatalf("expected maxDisplacement 1.0, got %v", rep.MaxDisplacement)
	}
}

func TestMeshLatticeStrengthZeroIdentity(t *testing.T) {
	for _, smooth := range []bool{false, true} {
		b := mltcMakeTestPillar(4)
		orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
		opts := DefaultMeshLatticeOptions()
		opts.Preset = "cartoon-lean"
		opts.Strength = 0
		opts.Smooth = smooth
		rep, err := LatticeMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("strength=0 smooth=%t failed: %v", smooth, err)
		}
		if rep.MaxDisplacement != 0 {
			t.Fatalf("smooth=%t: expected MaxDisplacement=0, got %v", smooth, rep.MaxDisplacement)
		}
		got := b.Drawables[0].Parts[0].Mesh.Positions
		for i := range orig {
			if got[i] != orig[i] {
				t.Fatalf("smooth=%t vert %d changed: %v -> %v", smooth, i, orig[i], got[i])
			}
		}
	}
}

func TestMeshLatticeSmoothVsLinear(t *testing.T) {
	bLin := mltcMakeTestPillar(4)
	bSmooth := mltcMakeTestPillar(4)

	optsLin := DefaultMeshLatticeOptions()
	optsLin.TopScaleX = 2.0
	optsLin.Smooth = false
	if _, err := LatticeMeshBuilt(bLin, optsLin); err != nil {
		t.Fatalf("linear failed: %v", err)
	}

	optsSmooth := optsLin
	optsSmooth.Smooth = true
	if _, err := LatticeMeshBuilt(bSmooth, optsSmooth); err != nil {
		t.Fatalf("smooth failed: %v", err)
	}

	// Ring 1 is at v = 0.25 (vertex index 5 has original X = +1).
	// Linear: 1 + 0.25 * 1.0 = 1.25.
	// Smoothstep(0.25) = 0.15625 -> 1 + 0.15625 * 1.0 = 1.15625.
	linX := float64(bLin.Drawables[0].Parts[0].Mesh.Positions[5].X)
	smoothX := float64(bSmooth.Drawables[0].Parts[0].Mesh.Positions[5].X)
	if math.Abs(linX-1.25) > 1e-5 {
		t.Fatalf("expected linear ring-1 X = 1.25, got %v", linX)
	}
	if math.Abs(smoothX-1.15625) > 1e-5 {
		t.Fatalf("expected smooth ring-1 X = 1.15625, got %v", smoothX)
	}
	// Top ring (v=1.0, index 17) should match exactly at X = 2.0.
	topLinX := float64(bLin.Drawables[0].Parts[0].Mesh.Positions[17].X)
	topSmoothX := float64(bSmooth.Drawables[0].Parts[0].Mesh.Positions[17].X)
	if math.Abs(topLinX-2.0) > 1e-5 || math.Abs(topSmoothX-2.0) > 1e-5 {
		t.Fatalf("expected top ring X=2.0 for both, got lin=%v smooth=%v", topLinX, topSmoothX)
	}
}

func TestMeshLatticeGLBRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mltcMakeTestPillar(2), nil)
	if err != nil {
		t.Fatalf("export fixture: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	opts := DefaultMeshLatticeOptions()
	opts.Preset = "cartoon-lean"
	opts.Smooth = true
	opts.Strength = 1.2

	rep1, err := LatticeMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	rep2, err := LatticeMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if rep1.PrimitivesProcessed != 1 || rep1.VerticesProcessed == 0 || rep1.MaxDisplacement <= 0 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.BoundsMin != rep2.BoundsMin || rep1.BoundsMax != rep2.BoundsMax || rep1.MaxDisplacement != rep2.MaxDisplacement {
		t.Fatalf("non-deterministic reports: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic GLB output (%d vs %d bytes)", len(b1), len(b2))
	}
	if _, err := gltf.Load(b1, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}

func TestMeshLatticeInvalidOptions(t *testing.T) {
	if _, err := LatticeMeshBuilt(nil, DefaultMeshLatticeOptions()); err == nil {
		t.Fatal("expected error for nil built scene")
	}

	b := mltcMakeTestPillar(1)
	badOpts := []MeshLatticeOptions{
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.Preset = "bogus"; return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.TopScaleX = 0; return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.TopScaleZ = -1; return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.BottomScaleX = math.NaN(); return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.BottomScaleZ = math.Inf(1); return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.FrontScaleY = 0; return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.BackScaleY = -0.5; return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.TopShiftX = math.NaN(); return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.TopShiftZ = math.Inf(-1); return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.Strength = -0.1; return o }(),
		func() MeshLatticeOptions { o := DefaultMeshLatticeOptions(); o.Strength = 2.5; return o }(),
	}
	for i, opts := range badOpts {
		if _, err := LatticeMeshBuilt(b, opts); err == nil {
			t.Fatalf("case %d: expected error for invalid opts %+v", i, opts)
		}
	}

	if _, err := LatticeMeshGLB("", "out.glb", DefaultMeshLatticeOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := LatticeMeshGLB("in.glb", "", DefaultMeshLatticeOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
}
