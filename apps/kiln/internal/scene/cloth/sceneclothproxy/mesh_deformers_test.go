package sceneclothproxy

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeGridPlaneMesh(nx, nz int, size float32) render3d.Mesh {
	nV := (nx + 1) * (nz + 1)
	pos := make([]math3d.Vec3, 0, nV)
	norms := make([]math3d.Vec3, 0, nV)
	uvs := make([]math3d.Vec2, 0, nV)
	for iz := 0; iz <= nz; iz++ {
		fz := float32(iz)/float32(nz) - 0.5
		for ix := 0; ix <= nx; ix++ {
			fx := float32(ix)/float32(nx) - 0.5
			pos = append(pos, math3d.Vec3{X: fx * size, Y: 0, Z: fz * size})
			norms = append(norms, math3d.Vec3{Y: 1})
			uvs = append(uvs, math3d.Vec2{X: float32(ix) / float32(nx), Y: float32(iz) / float32(nz)})
		}
	}
	idx := make([]uint32, 0, nx*nz*6)
	stride := nx + 1
	for iz := range nz {
		for ix := range nx {
			v00 := uint32(iz*stride + ix)
			v10 := v00 + 1
			v01 := uint32((iz+1)*stride + ix)
			v11 := v01 + 1
			idx = append(idx, v00, v01, v11, v00, v11, v10)
		}
	}
	return render3d.Mesh{Positions: pos, Normals: norms, UVs: uvs, Indices: idx}
}

func TestLatticeFFD(t *testing.T) {
	t.Run("partition-of-unity-bernstein-and-linear", func(t *testing.T) {
		for _, interp := range []scenemesh.LatticeInterp{scenemesh.LatticeInterpBernstein, scenemesh.LatticeInterpLinear} {
			pts := make([][3]float64, 2*3*2)
			for i := range pts {
				pts[i] = [3]float64{0.25, -0.5, 1.0}
			}
			b := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
			orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
			_, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
				Modifiers: scenemesh.MeshModifiersOptions{
					Lattice: &scenemesh.LatticeSpec{
						Dims:   [3]int{2, 3, 2},
						Interp: interp,
						Points: pts,
					},
				},
			})
			if err != nil {
				t.Fatalf("interp=%s: %v", interp, err)
			}
			got := b.Drawables[0].Parts[0].Mesh.Positions
			for i, p := range got {
				want := orig[i].Add(math3d.Vec3{X: 0.25, Y: -0.5, Z: 1.0})
				if p.Sub(want).Len() > 1e-5 {
					t.Fatalf("interp=%s vert %d: got %v, want %v", interp, i, p, want)
				}
			}
		}
	})

	t.Run("sparse-offsets-and-yaml-file", func(t *testing.T) {
		dir := t.TempDir()
		yamlPath := filepath.Join(dir, "lattice.yaml")
		content := `dims: [2, 2, 2]
interp: bernstein
offsets:
  - {i: 0, j: 1, k: 0, delta: [0, 0.5, 0]}
  - {i: 1, j: 1, k: 0, delta: [0, 0.5, 0]}
  - {i: 0, j: 1, k: 1, delta: [0, 0.5, 0]}
  - {i: 1, j: 1, k: 1, delta: [0, 0.5, 0]}
`
		if err := os.WriteFile(yamlPath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		b := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
		_, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
			Modifiers: scenemesh.MeshModifiersOptions{LatticePath: yamlPath},
		})
		if err != nil {
			t.Fatalf("ApplyMeshModifiers -lattice: %v", err)
		}
		wb, ok := scenemesh.RestWorldBounds(b)
		if !ok {
			t.Fatal("missing bounds")
		}
		if math.Abs(float64(wb.Min.Y)-(-0.5)) > 1e-4 || math.Abs(float64(wb.Max.Y)-1.0) > 1e-4 {
			t.Fatalf("bounds Y = [%v, %v], want [-0.5, 1.0]", wb.Min.Y, wb.Max.Y)
		}
	})

	t.Run("linear-grid-midpoint-exact", func(t *testing.T) {
		// 3x3x3 linear lattice lifting the center point (1,1,1) by +0.4 in Y.
		plane := makeGridPlaneMesh(4, 4, 2.0)
		b := wrapSinglePartBuilt(plane, nil, nil)
		_, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
			Modifiers: scenemesh.MeshModifiersOptions{
				Lattice: &scenemesh.LatticeSpec{
					Dims:   [3]int{3, 3, 3},
					Interp: scenemesh.LatticeInterpLinear,
					Offsets: []scenemesh.LatticeOffset{
						{I: 1, J: 1, K: 1, Delta: [3]float64{0, 0.4, 0}},
					},
				},
			},
		})
		if err != nil {
			t.Fatalf("linear lattice: %v", err)
		}
		// Center vertex (ix=2, iz=2) is at (0,0,0) -> normalized (0.5, 0.5, 0.5) -> grid (1,1,1).
		centerIdx := 2*5 + 2
		centerPos := b.Drawables[0].Parts[0].Mesh.Positions[centerIdx]
		if math.Abs(float64(centerPos.Y)-0.4) > 1e-5 {
			t.Fatalf("center vertex Y = %v, want 0.4", centerPos.Y)
		}
		// Corner vertex (ix=0, iz=0) should stay at Y = 0.
		if math.Abs(float64(b.Drawables[0].Parts[0].Mesh.Positions[0].Y)) > 1e-5 {
			t.Fatalf("corner vertex Y = %v, want 0", b.Drawables[0].Parts[0].Mesh.Positions[0].Y)
		}
	})

	t.Run("yaml-validation-errors", func(t *testing.T) {
		bad := []string{
			"dims: [1, 2, 2]\n",
			"dims: [2, 2, 2]\ninterp: cubic\n",
			"dims: [2, 2, 2]\npoints: [[0,0,0]]\n",
			"dims: [2, 2, 2]\noffsets:\n  - {i: 2, j: 0, k: 0, delta: [0,1,0]}\n",
			"dims: [2, 2, 2]\nunknown_key: 1\n",
		}
		for i, y := range bad {
			if _, err := scenemesh.ParseLatticeYAML([]byte(y)); err == nil {
				t.Fatalf("case %d: expected error for invalid lattice YAML:\n%s", i, y)
			}
		}
	})
}

func TestCastDeformer(t *testing.T) {
	t.Run("sphere-auto-and-explicit-radius", func(t *testing.T) {
		b := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
		_, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
			SubdivideLevels: 1,
			Modifiers: scenemesh.MeshModifiersOptions{
				CastShape:  scenemesh.CastSphere,
				CastFactor: 1.0,
			},
		})
		if err != nil {
			t.Fatalf("cast sphere: %v", err)
		}
		for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
			r := p.Len()
			if math.Abs(float64(r)-0.5) > 1e-4 {
				t.Fatalf("vert %d: radius=%v, want 0.5", i, r)
			}
		}

		// Explicit radius = 1.25.
		b2 := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
		_, err = scenemeshops.ApplyMeshModifiers(b2, scenemesh.MeshProcessOptions{
			Modifiers: scenemesh.MeshModifiersOptions{
				CastShape:  scenemesh.CastSphere,
				CastFactor: 1.0,
				CastRadius: 1.25,
			},
		})
		if err != nil {
			t.Fatalf("cast sphere explicit radius: %v", err)
		}
		for i, p := range b2.Drawables[0].Parts[0].Mesh.Positions {
			if math.Abs(float64(p.Len())-1.25) > 1e-4 {
				t.Fatalf("vert %d: radius=%v, want 1.25", i, p.Len())
			}
		}
	})

	t.Run("cylinder-preserves-y", func(t *testing.T) {
		b := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
		origY := make([]float32, len(b.Drawables[0].Parts[0].Mesh.Positions))
		for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
			origY[i] = p.Y
		}
		_, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
			Modifiers: scenemesh.MeshModifiersOptions{
				CastShape:  scenemesh.CastCylinder,
				CastFactor: 1.0,
				CastRadius: 0.8,
			},
		})
		if err != nil {
			t.Fatalf("cast cylinder: %v", err)
		}
		for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
			rXZ := math.Hypot(float64(p.X), float64(p.Z))
			if math.Abs(rXZ-0.8) > 1e-4 {
				t.Fatalf("vert %d: rXZ=%v, want 0.8", i, rXZ)
			}
			if math.Abs(float64(p.Y-origY[i])) > 1e-5 {
				t.Fatalf("vert %d: Y changed from %v to %v", i, origY[i], p.Y)
			}
		}
	})

	t.Run("cuboid-from-sphere", func(t *testing.T) {
		// First cast to sphere, then cast back to cuboid of radius 0.6.
		b := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
		_, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
			SubdivideLevels: 1,
			Modifiers: scenemesh.MeshModifiersOptions{
				CastShape:  scenemesh.CastSphere,
				CastFactor: 1.0,
				CastRadius: 1.0,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
			Modifiers: scenemesh.MeshModifiersOptions{
				CastShape:  scenemesh.CastCuboid,
				CastFactor: 1.0,
				CastRadius: 0.6,
			},
		})
		if err != nil {
			t.Fatalf("cast cuboid: %v", err)
		}
		for i, p := range b.Drawables[0].Parts[0].Mesh.Positions {
			m := max(math.Abs(float64(p.X)), max(math.Abs(float64(p.Y)), math.Abs(float64(p.Z))))
			if math.Abs(m-0.6) > 1e-4 {
				t.Fatalf("vert %d: Linf=%v, want 0.6", i, m)
			}
		}
	})
}

func TestWaveDeformer(t *testing.T) {
	t.Run("radial-and-directional", func(t *testing.T) {
		for _, axis := range []scenemesh.WaveAxis{scenemesh.WaveAxisRadial, scenemesh.WaveAxisX, scenemesh.WaveAxisZ} {
			b := wrapSinglePartBuilt(makeGridPlaneMesh(8, 8, 2.0), nil, nil)
			_, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
				Modifiers: scenemesh.MeshModifiersOptions{
					WaveHeight: 0.2,
					WaveWidth:  1.0,
					WaveAxis:   axis,
				},
			})
			if err != nil {
				t.Fatalf("wave %s: %v", axis, err)
			}
			wb, ok := scenemesh.RestWorldBounds(b)
			if !ok {
				t.Fatal("missing bounds")
			}
			if wb.Max.Y < 0.15 || wb.Min.Y > -0.15 {
				t.Fatalf("wave %s: expected Y range near [-0.2, 0.2], got [%v, %v]", axis, wb.Min.Y, wb.Max.Y)
			}
		}
	})

	t.Run("offset-half-period-inverts-wave", func(t *testing.T) {
		b0 := wrapSinglePartBuilt(makeGridPlaneMesh(6, 6, 2.0), nil, nil)
		b1 := wrapSinglePartBuilt(makeGridPlaneMesh(6, 6, 2.0), nil, nil)
		_, err := scenemeshops.ApplyMeshModifiers(b0, scenemesh.MeshProcessOptions{
			Modifiers: scenemesh.MeshModifiersOptions{
				WaveHeight: 0.25,
				WaveWidth:  1.0,
				WaveAxis:   scenemesh.WaveAxisX,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = scenemeshops.ApplyMeshModifiers(b1, scenemesh.MeshProcessOptions{
			Modifiers: scenemesh.MeshModifiersOptions{
				WaveHeight:   0.25,
				WaveWidth:    1.0,
				WaveSpeed:    1.0,
				WaveSpeedSet: true,
				WaveOffset:   0.5,
				WaveAxis:     scenemesh.WaveAxisX,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		p0 := b0.Drawables[0].Parts[0].Mesh.Positions
		p1 := b1.Drawables[0].Parts[0].Mesh.Positions
		for i := range p0 {
			if math.Abs(float64(p0[i].Y+p1[i].Y)) > 1e-5 {
				t.Fatalf("vert %d: expected inverted Y (%v vs %v)", i, p0[i].Y, p1[i].Y)
			}
		}
	})
}

func TestShearDeformer(t *testing.T) {
	b := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
	orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)
	_, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
		Modifiers: scenemesh.MeshModifiersOptions{
			ShearAxis:   "y",
			ShearDir:    "x",
			ShearAmount: 0.3,
		},
	})
	if err != nil {
		t.Fatalf("shear: %v", err)
	}
	got := b.Drawables[0].Parts[0].Mesh.Positions
	for i, p := range got {
		// Cube Y spans [-0.5, 0.5] (span = 1.0): bottom stays at orig X, top shifts by +0.3.
		wantX := orig[i].X + 0.3*(orig[i].Y+0.5)
		if math.Abs(float64(p.X-wantX)) > 1e-5 || math.Abs(float64(p.Y-orig[i].Y)) > 1e-5 || math.Abs(float64(p.Z-orig[i].Z)) > 1e-5 {
			t.Fatalf("vert %d: got %v, want (%v, %v, %v)", i, p, wantX, orig[i].Y, orig[i].Z)
		}
	}
}

func TestStretchDeformer(t *testing.T) {
	for _, tc := range []struct {
		axis   string
		factor float64
	}{
		{"y", 0.5},
		{"y", -0.5},
		{"x", 1.0},
		{"z", -0.3},
	} {
		b := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
		before, _ := scenemesh.RestWorldBounds(b)
		beforeSz := before.Size()
		beforeVol := float64(beforeSz.X) * float64(beforeSz.Y) * float64(beforeSz.Z)

		_, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{
			Modifiers: scenemesh.MeshModifiersOptions{
				StretchAxis:   tc.axis,
				StretchFactor: tc.factor,
			},
		})
		if err != nil {
			t.Fatalf("stretch %s:%v: %v", tc.axis, tc.factor, err)
		}
		after, _ := scenemesh.RestWorldBounds(b)
		afterSz := after.Size()
		afterVol := float64(afterSz.X) * float64(afterSz.Y) * float64(afterSz.Z)
		if math.Abs(afterVol-beforeVol) > 1e-4 {
			t.Fatalf("stretch %s:%v did not preserve volume: before=%v after=%v", tc.axis, tc.factor, beforeVol, afterVol)
		}
		wantAxis := 1.0 + tc.factor
		var gotAxis float64
		switch tc.axis {
		case "x":
			gotAxis = float64(afterSz.X)
		case "y":
			gotAxis = float64(afterSz.Y)
		case "z":
			gotAxis = float64(afterSz.Z)
		}
		if math.Abs(gotAxis-wantAxis) > 1e-4 {
			t.Fatalf("stretch %s:%v: axis extent=%v, want %v", tc.axis, tc.factor, gotAxis, wantAxis)
		}
	}
}

func TestDeformersPreserveAttributesAndSkin(t *testing.T) {
	cube := makeSharedCubeMesh(0.5)
	nV := len(cube.Positions)
	vc := make([]math3d.Vec4, nV)
	skin := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, nV),
		Weights: make([]math3d.Vec4, nV),
	}
	for i := range nV {
		vc[i] = math3d.Vec4{X: float32(i) / float32(nV), Y: 0.5, Z: 0.25, W: 1}
		skin.Joints[i] = [4]uint16{0, 0, 0, 0}
		skin.Weights[i] = math3d.Vec4{X: 1}
	}
	cube.Tangents = make([]math3d.Vec4, nV)
	for i := range nV {
		cube.Tangents[i] = math3d.Vec4{X: 1, W: 1}
	}

	opts := scenemesh.MeshProcessOptions{
		Modifiers: scenemesh.MeshModifiersOptions{
			CastShape:     scenemesh.CastSphere,
			CastFactor:    0.3,
			WaveHeight:    0.05,
			WaveWidth:     1.0,
			ShearAxis:     "y",
			ShearDir:      "x",
			ShearAmount:   0.2,
			StretchAxis:   "y",
			StretchFactor: 0.25,
		},
	}

	b1 := wrapSinglePartBuilt(cube, append([]math3d.Vec4(nil), vc...), scenemesh.ClonePartSkin(skin))
	b2 := wrapSinglePartBuilt(cube, append([]math3d.Vec4(nil), vc...), scenemesh.ClonePartSkin(skin))
	if _, err := scenemeshops.ApplyMeshModifiers(b1, opts); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if _, err := scenemeshops.ApplyMeshModifiers(b2, opts); err != nil {
		t.Fatalf("run 2: %v", err)
	}

	p1 := b1.Drawables[0].Parts[0]
	p2 := b2.Drawables[0].Parts[0]
	if len(p1.Mesh.UVs) != nV || len(p1.VertexColors) != nV || p1.Skin == nil || len(p1.Skin.Joints) != nV {
		t.Fatalf("attributes lost: uvs=%d vc=%d skin=%v", len(p1.Mesh.UVs), len(p1.VertexColors), p1.Skin != nil)
	}
	if len(p1.Mesh.Tangents) != nV {
		t.Fatalf("tangents not regenerated: got %d, want %d", len(p1.Mesh.Tangents), nV)
	}
	for i := range nV {
		if p1.Mesh.Positions[i] != p2.Mesh.Positions[i] || p1.Mesh.Normals[i] != p2.Mesh.Normals[i] {
			t.Fatalf("non-deterministic output at vertex %d", i)
		}
		if math.Abs(float64(p1.Mesh.Normals[i].Len())-1.0) > 1e-4 {
			t.Fatalf("normal %d not unit length: %v", i, p1.Mesh.Normals[i])
		}
		if p1.Mesh.UVs[i] != cube.UVs[i] || p1.VertexColors[i] != vc[i] {
			t.Fatalf("UV or vertex color modified at vertex %d", i)
		}
	}

	// Verify morph targets are refused cleanly.
	bm := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
	bShape := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
	bShape.Drawables[0].Parts[0].Mesh.Positions[0].Y += 0.1
	if _, err := scenemesh.AddMorphShape(bm, bShape, "smile"); err != nil {
		t.Fatalf("AddMorphShape: %v", err)
	}
	_, err := scenemeshops.ApplyMeshModifiers(bm, scenemesh.MeshProcessOptions{
		Modifiers: scenemesh.MeshModifiersOptions{StretchAxis: "y", StretchFactor: 0.2},
	})
	if _, ok := errors.AsType[*scenemesh.MeshModifierError](err); !ok {
		t.Fatalf("expected *MeshModifierError for morph target refusal, got %v", err)
	}
}
