package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildGliderAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
	}{
		{"sailplane", 4},
		{"hangglider", 3},
		{"rpg", 3},
		{"davinci", 3},
		{"scifi", 4},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGliderOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshGlider(opts)
			if err != nil {
				t.Fatalf("BuildMeshGlider(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes < tc.minSubmeshes || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("preset %s: got %d submeshes, want >= %d", tc.name, rep.Submeshes, tc.minSubmeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			spanActual := rep.BoundsMax[0] - rep.BoundsMin[0]
			if spanActual < rep.Wingspan*0.85 || spanActual > rep.Wingspan*1.25 {
				t.Fatalf("%s wingspan out of expected range: actual=%.3f target=%.3f", tc.name, spanActual, rep.Wingspan)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d invalid triangle index count %d", tc.name, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.name, pi, i, idx, len(m.Positions))
					}
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
						math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s part %d position[%d] non-finite: %v", tc.name, pi, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.name, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.name, pi, i, uv)
					}
				}
			}
			if tc.name == "scifi" && !hasEmissive {
				t.Fatalf("expected scifi preset to include emissive plasma wing material")
			}
		})
	}
}

func TestBuildGliderOptionsAndWinglets(t *testing.T) {
	// Winglets toggle adds geometry.
	withWL := DefaultMeshGliderOptions()
	withWL.Preset = "sailplane"
	withWL.Winglets = true
	_, repWith, err := BuildMeshGlider(withWL)
	if err != nil {
		t.Fatalf("with winglets: %v", err)
	}

	noWL := withWL
	noWL.Winglets = false
	_, repNo, err := BuildMeshGlider(noWL)
	if err != nil {
		t.Fatalf("without winglets: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected winglets to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// Higher dihedral increases total vertical height.
	flat := DefaultMeshGliderOptions()
	flat.Preset = "hangglider"
	flat.Dihedral = 0
	_, repFlat, err := BuildMeshGlider(flat)
	if err != nil {
		t.Fatalf("flat dihedral: %v", err)
	}
	steep := flat
	steep.Dihedral = 18
	_, repSteep, err := BuildMeshGlider(steep)
	if err != nil {
		t.Fatalf("steep dihedral: %v", err)
	}
	if repSteep.BoundsMax[1] <= repFlat.BoundsMax[1] {
		t.Fatalf("expected steeper dihedral to increase height: steep=%.3f flat=%.3f", repSteep.BoundsMax[1], repFlat.BoundsMax[1])
	}

	// Higher segment count increases triangle count.
	fine := DefaultMeshGliderOptions()
	fine.Preset = "sailplane"
	fine.Segments = 36
	_, repFine, err := BuildMeshGlider(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	coarse := fine
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshGlider(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg36=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildGliderDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "glider_a.glb")
	outB := filepath.Join(dir, "glider_b.glb")
	outC := filepath.Join(dir, "glider_c.glb")

	opts := DefaultMeshGliderOptions()
	opts.Preset = "scifi"
	opts.Wingspan = 4.2
	opts.Length = 1.8
	opts.WingColor = "#1a2028"
	opts.GlowColor = "#00f0ff"
	opts.Seed = 42

	repA, err := WriteMeshGliderGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshGliderGLB A: %v", err)
	}
	repB, err := WriteMeshGliderGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshGliderGLB B: %v", err)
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
	optsDiff.Seed = 99
	if _, err := WriteMeshGliderGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshGliderGLB C: %v", err)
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
	if len(g.Materials) != repA.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", repA.Submeshes, len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildGliderValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshGliderOptions)
	}{
		{"bad preset", func(o *MeshGliderOptions) { o.Preset = "biplane" }},
		{"neg wingspan", func(o *MeshGliderOptions) { o.Wingspan = -1 }},
		{"huge wingspan", func(o *MeshGliderOptions) { o.Wingspan = 99 }},
		{"nan wingspan", func(o *MeshGliderOptions) { o.Wingspan = math.NaN() }},
		{"neg length", func(o *MeshGliderOptions) { o.Length = -0.5 }},
		{"huge length", func(o *MeshGliderOptions) { o.Length = 40 }},
		{"low dihedral", func(o *MeshGliderOptions) { o.Dihedral = -25 }},
		{"high dihedral", func(o *MeshGliderOptions) { o.Dihedral = 50 }},
		{"low sweep", func(o *MeshGliderOptions) { o.SweepAngle = -20 }},
		{"high sweep", func(o *MeshGliderOptions) { o.SweepAngle = 60 }},
		{"low segments", func(o *MeshGliderOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshGliderOptions) { o.Segments = 65 }},
		{"bad wing color", func(o *MeshGliderOptions) { o.WingColor = "white" }},
		{"bad accent color", func(o *MeshGliderOptions) { o.AccentColor = "#12345" }},
		{"bad frame color", func(o *MeshGliderOptions) { o.FrameColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshGliderOptions) { o.GlassColor = "blue" }},
		{"bad glow color", func(o *MeshGliderOptions) { o.GlowColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGliderOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshGlider(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGliderGLB("   ", DefaultMeshGliderOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
