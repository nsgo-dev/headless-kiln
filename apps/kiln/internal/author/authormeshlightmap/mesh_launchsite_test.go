package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildLaunchsiteAllPresets(t *testing.T) {
	presets := []string{"orbital", "silo", "seaplatform", "massdriver", "retro"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshLaunchsiteOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshLaunchsite(opts)
			if err != nil {
				t.Fatalf("BuildMeshLaunchsite(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 multi-material submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-2 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 2.0 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", preset, rep.BoundsMax)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d (%s) empty", preset, pi, part.Material.Name)
				}
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
				em := part.Material.Emissive
				if em.X > 0 || em.Y > 0 || em.Z > 0 {
					foundEmissive = true
				}
			}
			if !foundEmissive {
				t.Fatalf("%s expected at least one emissive material for beacons/lights/coils", preset)
			}
		})
	}
}

func TestBuildLaunchsiteParameters(t *testing.T) {
	// Swing arms and masts increase geometry.
	base := DefaultMeshLaunchsiteOptions()
	base.Preset = "orbital"
	base.SwingArms = 0
	base.Masts = 0
	_, repBase, err := BuildMeshLaunchsite(base)
	if err != nil {
		t.Fatalf("base orbital: %v", err)
	}

	full := base
	full.SwingArms = 6
	full.Masts = 6
	_, repFull, err := BuildMeshLaunchsite(full)
	if err != nil {
		t.Fatalf("full orbital: %v", err)
	}
	if repFull.Triangles <= repBase.Triangles || repFull.Vertices <= repBase.Vertices {
		t.Fatalf("expected more swing arms and masts to add geometry: base=(%d,%d) full=(%d,%d)",
			repBase.Vertices, repBase.Triangles, repFull.Vertices, repFull.Triangles)
	}

	// Silo doorOpen shifts the sliding armored blast door along +X.
	closedSilo := DefaultMeshLaunchsiteOptions()
	closedSilo.Preset = "silo"
	closedSilo.DoorOpen = 0.0
	_, repClosed, err := BuildMeshLaunchsite(closedSilo)
	if err != nil {
		t.Fatalf("closed silo: %v", err)
	}
	openSilo := closedSilo
	openSilo.DoorOpen = 1.0
	_, repOpen, err := BuildMeshLaunchsite(openSilo)
	if err != nil {
		t.Fatalf("open silo: %v", err)
	}
	if repOpen.BoundsMax[0] <= repClosed.BoundsMax[0]+1.0 {
		t.Fatalf("expected doorOpen=1 to extend blast door along +X: closed=%v open=%v",
			repClosed.BoundsMax[0], repOpen.BoundsMax[0])
	}

	// Higher segments increase triangle count.
	coarse := DefaultMeshLaunchsiteOptions()
	coarse.Preset = "retro"
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshLaunchsite(coarse)
	if err != nil {
		t.Fatalf("coarse retro: %v", err)
	}
	fine := coarse
	fine.Segments = 32
	_, repFine, err := BuildMeshLaunchsite(fine)
	if err != nil {
		t.Fatalf("fine retro: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg32=%d seg10=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildLaunchsiteDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "pad_a.glb")
	outB := filepath.Join(dir, "pad_b.glb")
	outC := filepath.Join(dir, "pad_c.glb")

	opts := DefaultMeshLaunchsiteOptions()
	opts.Preset = "massdriver"
	opts.PadRadius = 20
	opts.TowerHeight = 28
	opts.SwingArms = 5
	opts.Masts = 4
	opts.DoorOpen = 0.35
	opts.Seed = 42

	repA, err := WriteMeshLaunchsiteGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshLaunchsiteGLB A: %v", err)
	}
	repB, err := WriteMeshLaunchsiteGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshLaunchsiteGLB B: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output not deterministic for identical options")
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch between identical runs: %+v vs %+v", repA, repB)
	}

	optsDiff := opts
	optsDiff.Seed = 101
	if _, err := WriteMeshLaunchsiteGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshLaunchsiteGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildLaunchsiteValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshLaunchsiteOptions)
	}{
		{"bad preset", func(o *MeshLaunchsiteOptions) { o.Preset = "moonbase" }},
		{"zero pad radius", func(o *MeshLaunchsiteOptions) { o.PadRadius = 0 }},
		{"neg pad radius", func(o *MeshLaunchsiteOptions) { o.PadRadius = -5 }},
		{"nan pad radius", func(o *MeshLaunchsiteOptions) { o.PadRadius = math.NaN() }},
		{"zero tower height", func(o *MeshLaunchsiteOptions) { o.TowerHeight = 0 }},
		{"inf tower height", func(o *MeshLaunchsiteOptions) { o.TowerHeight = math.Inf(1) }},
		{"neg swing arms", func(o *MeshLaunchsiteOptions) { o.SwingArms = -1 }},
		{"too many swing arms", func(o *MeshLaunchsiteOptions) { o.SwingArms = 13 }},
		{"neg masts", func(o *MeshLaunchsiteOptions) { o.Masts = -1 }},
		{"too many masts", func(o *MeshLaunchsiteOptions) { o.Masts = 13 }},
		{"neg door open", func(o *MeshLaunchsiteOptions) { o.DoorOpen = -0.1 }},
		{"over door open", func(o *MeshLaunchsiteOptions) { o.DoorOpen = 1.1 }},
		{"low segments", func(o *MeshLaunchsiteOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshLaunchsiteOptions) { o.Segments = 65 }},
		{"bad concrete color", func(o *MeshLaunchsiteOptions) { o.ConcreteColor = "grey" }},
		{"bad steel color", func(o *MeshLaunchsiteOptions) { o.SteelColor = "#12345" }},
		{"bad tank color", func(o *MeshLaunchsiteOptions) { o.TankColor = "#zzzzzz" }},
		{"bad warning color", func(o *MeshLaunchsiteOptions) { o.WarningColor = "yellow" }},
		{"bad glow color", func(o *MeshLaunchsiteOptions) { o.GlowColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshLaunchsiteOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshLaunchsite(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshLaunchsiteGLB("   ", DefaultMeshLaunchsiteOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
