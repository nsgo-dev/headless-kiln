package authorseamrepair

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mwavBuildGridScene(nx, nz int, sizeX, sizeZ float64) *scenemodel.Built {
	cols := nx + 1
	rows := nz + 1
	positions := make([]math3d.Vec3, 0, cols*rows)
	normals := make([]math3d.Vec3, 0, cols*rows)
	uvs := make([]math3d.Vec2, 0, cols*rows)

	for iz := range rows {
		fz := float64(iz) / float64(nz)
		z := (fz - 0.5) * sizeZ
		for ix := range cols {
			fx := float64(ix) / float64(nx)
			x := (fx - 0.5) * sizeX
			positions = append(positions, math3d.Vec3{X: float32(x), Y: 0, Z: float32(z)})
			normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			uvs = append(uvs, math3d.Vec2{X: float32(fx), Y: float32(fz)})
		}
	}

	indices := make([]uint32, 0, nx*nz*6)
	for iz := range nz {
		for ix := range nx {
			i0 := uint32(iz*cols + ix)
			i1 := i0 + 1
			i2 := i0 + uint32(cols)
			i3 := i2 + 1
			indices = append(indices, i0, i2, i1, i1, i2, i3)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("water_grid")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"water_grid": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "water_grid",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "water",
							BaseColor: math3d.Vec4{X: 0.1, Y: 0.4, Z: 0.7, W: 1},
							Roughness: 0.2,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
}

func TestMeshWaveModModes(t *testing.T) {
	t.Run("radial", func(t *testing.T) {
		b := mwavBuildGridScene(16, 16, 4.0, 4.0)
		opts := DefaultMeshWaveOptions()
		opts.Mode = "radial"
		opts.Axis = "y"
		opts.Amplitude = 0.25
		opts.Wavelength = 2.0

		rep, err := WaveMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("WaveMeshBuilt radial: %v", err)
		}
		if rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != 17*17 {
			t.Fatalf("unexpected counts: %+v", rep)
		}
		if rep.Mode != "radial" || rep.Axis != "y" {
			t.Fatalf("unexpected mode/axis: %+v", rep)
		}
		// Center vertex (ix=8, iz=8) has r=0 -> cos(0)=1 -> y = 0.25.
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		centerIdx := 8*17 + 8
		if math.Abs(float64(pos[centerIdx].Y)-0.25) > 1e-5 {
			t.Fatalf("center vertex y=%v, want 0.25", pos[centerIdx].Y)
		}
		// Ring at r=1.0 (half wavelength) -> cos(pi)=-1 -> y = -0.25.
		ringIdx := 8*17 + 12 // x = 1.0, z = 0.0
		if math.Abs(float64(pos[ringIdx].Y)-(-0.25)) > 1e-5 {
			t.Fatalf("half-wavelength ring y=%v, want -0.25", pos[ringIdx].Y)
		}
		// Symmetric points at (+1, 0) and (0, +1) must match.
		ringZIdx := 12*17 + 8 // x = 0.0, z = 1.0
		if math.Abs(float64(pos[ringIdx].Y-pos[ringZIdx].Y)) > 1e-6 {
			t.Fatalf("radial symmetry broken: (%v vs %v)", pos[ringIdx].Y, pos[ringZIdx].Y)
		}
		// Normals should remain unit length and tilted on slopes.
		normals := b.Drawables[0].Parts[0].Mesh.Normals
		if len(normals) != len(pos) {
			t.Fatalf("normals count %d != positions %d", len(normals), len(pos))
		}
		tilted := false
		for i, n := range normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(l-1.0) > 1e-3 {
				t.Fatalf("normal[%d] not unit length: %v (len=%v)", i, n, l)
			}
			if math.Abs(float64(n.X)) > 0.05 || math.Abs(float64(n.Z)) > 0.05 {
				tilted = true
			}
		}
		if !tilted {
			t.Fatalf("expected recomputed normals to tilt along wave slopes")
		}
	})

	t.Run("linear", func(t *testing.T) {
		b := mwavBuildGridScene(16, 8, 4.0, 4.0)
		opts := DefaultMeshWaveOptions()
		opts.Mode = "linear"
		opts.Axis = "y"
		opts.WaveAxis = "x"
		opts.Amplitude = 0.3
		opts.Wavelength = 4.0

		rep, err := WaveMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("WaveMeshBuilt linear: %v", err)
		}
		if rep.Mode != "linear" || rep.WaveAxis != "x" {
			t.Fatalf("unexpected report: %+v", rep)
		}
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		// At x = +1.0 (quarter wavelength), sin(pi/2) = 1 -> y = 0.3 for all z rows.
		cols := 17
		for iz := range 9 {
			y := float64(pos[iz*cols+12].Y)
			if math.Abs(y-0.3) > 1e-5 {
				t.Fatalf("row %d at x=1.0: y=%v, want 0.3", iz, y)
			}
		}
		// At x = -1.0, sin(-pi/2) = -1 -> y = -0.3.
		if math.Abs(float64(pos[4*cols+4].Y)-(-0.3)) > 1e-5 {
			t.Fatalf("at x=-1.0: y=%v, want -0.3", pos[4*cols+4].Y)
		}
	})

	t.Run("crossed", func(t *testing.T) {
		b := mwavBuildGridScene(16, 16, 4.0, 4.0)
		opts := DefaultMeshWaveOptions()
		opts.Mode = "crossed"
		opts.Axis = "y"
		opts.Amplitude = 0.4
		opts.Wavelength = 4.0

		rep, err := WaveMeshBuilt(b, opts)
		if err != nil {
			t.Fatalf("WaveMeshBuilt crossed: %v", err)
		}
		if rep.Mode != "crossed" {
			t.Fatalf("unexpected mode: %+v", rep)
		}
		pos := b.Drawables[0].Parts[0].Mesh.Positions
		// At (x=1, z=1): 0.5*(sin(pi/2)+sin(pi/2)) = 1.0 -> y = 0.4.
		peakIdx := 12*17 + 12
		if math.Abs(float64(pos[peakIdx].Y)-0.4) > 1e-5 {
			t.Fatalf("crossed peak y=%v, want 0.4", pos[peakIdx].Y)
		}
		// At (x=1, z=-1): 0.5*(sin(pi/2)+sin(-pi/2)) = 0.0 -> y = 0.0.
		cancelIdx := 4*17 + 12
		if math.Abs(float64(pos[cancelIdx].Y)) > 1e-5 {
			t.Fatalf("crossed cancellation y=%v, want 0", pos[cancelIdx].Y)
		}
		if rep.MaxDisplacement > 0.4+1e-4 {
			t.Fatalf("crossed MaxDisplacement=%v exceeds amplitude 0.4", rep.MaxDisplacement)
		}
	})
}

func TestMeshWaveModPhasePeriodicity(t *testing.T) {
	for _, mode := range []string{"radial", "linear", "crossed"} {
		t.Run(mode, func(t *testing.T) {
			b0 := mwavBuildGridScene(10, 10, 4.0, 4.0)
			b1 := mwavBuildGridScene(10, 10, 4.0, 4.0)

			opts0 := DefaultMeshWaveOptions()
			opts0.Mode = mode
			opts0.Amplitude = 0.2
			opts0.Wavelength = 1.5
			opts0.Phase = 0.0

			opts1 := opts0
			opts1.Phase = 1.0

			if _, err := WaveMeshBuilt(b0, opts0); err != nil {
				t.Fatalf("phase 0: %v", err)
			}
			if _, err := WaveMeshBuilt(b1, opts1); err != nil {
				t.Fatalf("phase 1: %v", err)
			}

			p0 := b0.Drawables[0].Parts[0].Mesh.Positions
			p1 := b1.Drawables[0].Parts[0].Mesh.Positions
			for i := range p0 {
				if p0[i] != p1[i] {
					t.Fatalf("mode %s vert %d differs between phase 0 and 1: %v vs %v", mode, i, p0[i], p1[i])
				}
			}
		})
	}
}

func TestMeshWaveModFalloff(t *testing.T) {
	bNoFalloff := mwavBuildGridScene(16, 16, 4.0, 4.0)
	bFalloff := mwavBuildGridScene(16, 16, 4.0, 4.0)

	optsNo := DefaultMeshWaveOptions()
	optsNo.Mode = "radial"
	optsNo.Amplitude = 0.25
	optsNo.Wavelength = 1.0
	optsNo.Falloff = 0.0

	optsYes := optsNo
	optsYes.Falloff = 1.2

	if _, err := WaveMeshBuilt(bNoFalloff, optsNo); err != nil {
		t.Fatalf("no falloff: %v", err)
	}
	if _, err := WaveMeshBuilt(bFalloff, optsYes); err != nil {
		t.Fatalf("with falloff: %v", err)
	}

	pNo := bNoFalloff.Drawables[0].Parts[0].Mesh.Positions
	pYes := bFalloff.Drawables[0].Parts[0].Mesh.Positions

	// Center (r=0) should be unaffected by falloff.
	centerIdx := 8*17 + 8
	if math.Abs(float64(pNo[centerIdx].Y-pYes[centerIdx].Y)) > 1e-6 {
		t.Fatalf("center affected by falloff: %v vs %v", pNo[centerIdx].Y, pYes[centerIdx].Y)
	}

	// Mid-distance vertex (r=0.5 < 1.2) should be strictly attenuated.
	midIdx := 8*17 + 10 // x = 0.5, z = 0
	if math.Abs(float64(pYes[midIdx].Y)) >= math.Abs(float64(pNo[midIdx].Y)) {
		t.Fatalf("expected attenuation at r=0.5: falloff=%v vs no-falloff=%v", pYes[midIdx].Y, pNo[midIdx].Y)
	}

	// Distant corner vertex (r = sqrt(8) > 1.2) must have zero displacement.
	cornerIdx := 0
	if pYes[cornerIdx].Y != 0 {
		t.Fatalf("expected zero displacement beyond falloff radius, got y=%v", pYes[cornerIdx].Y)
	}
}

func TestMeshWaveModPinBorders(t *testing.T) {
	b := mwavBuildGridScene(8, 8, 4.0, 4.0)
	orig := append([]math3d.Vec3(nil), b.Drawables[0].Parts[0].Mesh.Positions...)

	opts := DefaultMeshWaveOptions()
	opts.Mode = "radial"
	opts.Amplitude = 0.3
	opts.Wavelength = 1.5
	opts.PinBorders = true

	rep, err := WaveMeshBuilt(b, opts)
	if err != nil {
		t.Fatalf("WaveMeshBuilt pin-borders: %v", err)
	}

	// 9x9 grid has 9*9 - 7*7 = 32 perimeter vertices.
	if rep.VerticesPinned != 32 {
		t.Fatalf("VerticesPinned = %d, want 32", rep.VerticesPinned)
	}

	pos := b.Drawables[0].Parts[0].Mesh.Positions
	cols := 9
	for iz := range 9 {
		for ix := range 9 {
			idx := iz*cols + ix
			isBorder := ix == 0 || ix == 8 || iz == 0 || iz == 8
			if isBorder {
				if pos[idx] != orig[idx] {
					t.Fatalf("border vertex (%d,%d) moved from %v to %v", ix, iz, orig[idx], pos[idx])
				}
			}
		}
	}
	// Interior center vertex must still displace.
	centerIdx := 4*cols + 4
	if math.Abs(float64(pos[centerIdx].Y)-0.3) > 1e-5 {
		t.Fatalf("interior center vertex y=%v, want 0.3", pos[centerIdx].Y)
	}
}

func TestMeshWaveModDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grid.glb")
	out1 := filepath.Join(dir, "wave1.glb")
	out2 := filepath.Join(dir, "wave2.glb")

	glb, _, err := sceneexportglb.ExportGLB(mwavBuildGridScene(8, 8, 4.0, 4.0), nil)
	if err != nil {
		t.Fatalf("export grid glb: %v", err)
	}
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatalf("write input glb: %v", err)
	}

	opts := DefaultMeshWaveOptions()
	opts.Mode = "crossed"
	opts.Amplitude = 0.2
	opts.Wavelength = 1.5
	opts.Phase = 0.25
	opts.Falloff = 2.5
	opts.PinBorders = true

	rep1, err := WaveMeshGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("WaveMeshGLB run 1: %v", err)
	}
	rep2, err := WaveMeshGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("WaveMeshGLB run 2: %v", err)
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
		t.Fatalf("WaveMeshGLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
	if rep1.MaxDisplacement != rep2.MaxDisplacement || rep1.BoundsMin != rep2.BoundsMin || rep1.BoundsMax != rep2.BoundsMax {
		t.Fatalf("reports differ between identical runs: %+v vs %+v", rep1, rep2)
	}
}

func TestMeshWaveModInvalidOptions(t *testing.T) {
	b := mwavBuildGridScene(4, 4, 2.0, 2.0)

	if _, err := WaveMeshBuilt(nil, DefaultMeshWaveOptions()); err == nil {
		t.Fatalf("expected error for nil built scene")
	}

	cases := []struct {
		name string
		mod  func(*MeshWaveOptions)
	}{
		{"bad mode", func(o *MeshWaveOptions) { o.Mode = "spiral" }},
		{"bad axis", func(o *MeshWaveOptions) { o.Axis = "w" }},
		{"bad wave-axis", func(o *MeshWaveOptions) { o.WaveAxis = "q" }},
		{"parallel wave-axis", func(o *MeshWaveOptions) { o.Mode = "linear"; o.Axis = "y"; o.WaveAxis = "y" }},
		{"zero wavelength", func(o *MeshWaveOptions) { o.Wavelength = 0 }},
		{"negative wavelength", func(o *MeshWaveOptions) { o.Wavelength = -1 }},
		{"nan amplitude", func(o *MeshWaveOptions) { o.Amplitude = math.NaN() }},
		{"inf phase", func(o *MeshWaveOptions) { o.Phase = math.Inf(1) }},
		{"negative falloff", func(o *MeshWaveOptions) { o.Falloff = -0.5 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWaveOptions()
			tc.mod(&opts)
			if _, err := WaveMeshBuilt(b, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := WaveMeshGLB("", "out.glb", DefaultMeshWaveOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := WaveMeshGLB("in.glb", "", DefaultMeshWaveOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
