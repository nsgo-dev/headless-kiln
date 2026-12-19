package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildVolcanoAllPresets(t *testing.T) {
	cases := []struct {
		preset        string
		wantSubmeshes int
		wantMaterials []string
	}{
		{"stratovolcano", 3, []string{"volcano_rock", "volcano_ash", "volcano_lava"}},
		{"active", 3, []string{"volcano_rock", "volcano_ash", "volcano_lava"}},
		{"shield", 3, []string{"volcano_rock", "volcano_ash", "volcano_lava"}},
		{"island", 4, []string{"volcano_rock", "volcano_ash", "volcano_lava", "volcano_water"}},
		{"obsidian", 4, []string{"volcano_rock", "volcano_ash", "volcano_lava", "volcano_obsidian"}},
	}

	for _, tc := range cases {
		t.Run(tc.preset, func(t *testing.T) {
			opts := DefaultMeshVolcanoOptions()
			opts.Preset = tc.preset
			built, rep, err := BuildMeshVolcano(opts)
			if err != nil {
				t.Fatalf("BuildMeshVolcano(%s): %v", tc.preset, err)
			}
			if rep.Preset != tc.preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.preset)
			}
			if rep.Submeshes != tc.wantSubmeshes || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.wantSubmeshes {
				t.Fatalf("preset %s: got %d submeshes, want %d", tc.preset, rep.Submeshes, tc.wantSubmeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", tc.preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.75 {
				t.Fatalf("%s peak too low: boundsMax.Y=%v, height=%v", tc.preset, rep.BoundsMax[1], opts.Height)
			}

			gotMats := make(map[string]bool)
			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				gotMats[part.Material.Name] = true
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					foundEmissive = true
				}
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.preset, pi, i, uv)
					}
				}
			}
			if !foundEmissive {
				t.Fatalf("%s expected emissive lava material", tc.preset)
			}
			for _, wantName := range tc.wantMaterials {
				if !gotMats[wantName] {
					t.Fatalf("%s missing expected material %q (got %v)", tc.preset, wantName, gotMats)
				}
			}
		})
	}
}

func TestBuildVolcanoOptionsAndGeometry(t *testing.T) {
	noFlows := DefaultMeshVolcanoOptions()
	noFlows.Preset = "stratovolcano"
	noFlows.LavaFlows = 0
	_, repNoFlows, err := BuildMeshVolcano(noFlows)
	if err != nil {
		t.Fatalf("noFlows: %v", err)
	}

	withFlows := noFlows
	withFlows.LavaFlows = 6
	_, repWithFlows, err := BuildMeshVolcano(withFlows)
	if err != nil {
		t.Fatalf("withFlows: %v", err)
	}
	if repWithFlows.Triangles <= repNoFlows.Triangles {
		t.Fatalf("expected lava flows to add geometry: with=%d without=%d", repWithFlows.Triangles, repNoFlows.Triangles)
	}

	coarse := DefaultMeshVolcanoOptions()
	coarse.Rings = 10
	coarse.Segments = 16
	_, repCoarse, err := BuildMeshVolcano(coarse)
	if err != nil {
		t.Fatalf("coarse: %v", err)
	}

	dense := coarse
	dense.Rings = 40
	dense.Segments = 64
	_, repDense, err := BuildMeshVolcano(dense)
	if err != nil {
		t.Fatalf("dense: %v", err)
	}
	if repDense.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected denser mesh to have more triangles: dense=%d coarse=%d", repDense.Triangles, repCoarse.Triangles)
	}

	// Island preset expands horizontal footprint with its surrounding ocean water ring.
	island := DefaultMeshVolcanoOptions()
	island.Preset = "island"
	island.BaseRadius = 15.0
	_, repIsland, err := BuildMeshVolcano(island)
	if err != nil {
		t.Fatalf("island: %v", err)
	}
	if repIsland.BoundsMax[0] <= island.BaseRadius {
		t.Fatalf("expected island water ring to extend beyond baseRadius=%v, got boundsMax.X=%v", island.BaseRadius, repIsland.BoundsMax[0])
	}
}

func TestBuildVolcanoDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "volcano_a.glb")
	outB := filepath.Join(dir, "volcano_b.glb")
	outC := filepath.Join(dir, "volcano_c.glb")

	opts := DefaultMeshVolcanoOptions()
	opts.Preset = "obsidian"
	opts.BaseRadius = 18.0
	opts.Height = 14.0
	opts.CraterRadius = 3.2
	opts.CraterDepth = 3.0
	opts.LavaFlows = 5
	opts.RoughnessAmp = 0.85
	opts.RockColor = "#1f1d22"
	opts.AshColor = "#423e44"
	opts.LavaColor = "#ff5518"
	opts.Seed = 42

	repA, err := WriteMeshVolcanoGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshVolcanoGLB A: %v", err)
	}
	repB, err := WriteMeshVolcanoGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshVolcanoGLB B: %v", err)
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
	if _, err := WriteMeshVolcanoGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshVolcanoGLB C: %v", err)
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
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in obsidian GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildVolcanoValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshVolcanoOptions)
	}{
		{"bad preset", func(o *MeshVolcanoOptions) { o.Preset = "geyser" }},
		{"zero base radius", func(o *MeshVolcanoOptions) { o.BaseRadius = 0 }},
		{"neg base radius", func(o *MeshVolcanoOptions) { o.BaseRadius = -5 }},
		{"zero height", func(o *MeshVolcanoOptions) { o.Height = 0 }},
		{"nan height", func(o *MeshVolcanoOptions) { o.Height = math.NaN() }},
		{"zero crater radius", func(o *MeshVolcanoOptions) { o.CraterRadius = 0 }},
		{"crater radius >= base", func(o *MeshVolcanoOptions) { o.CraterRadius = o.BaseRadius }},
		{"neg crater depth", func(o *MeshVolcanoOptions) { o.CraterDepth = -0.5 }},
		{"crater depth >= height", func(o *MeshVolcanoOptions) { o.CraterDepth = o.Height }},
		{"neg lava flows", func(o *MeshVolcanoOptions) { o.LavaFlows = -1 }},
		{"too many lava flows", func(o *MeshVolcanoOptions) { o.LavaFlows = 17 }},
		{"low rings", func(o *MeshVolcanoOptions) { o.Rings = 5 }},
		{"high rings", func(o *MeshVolcanoOptions) { o.Rings = 129 }},
		{"low segments", func(o *MeshVolcanoOptions) { o.Segments = 11 }},
		{"high segments", func(o *MeshVolcanoOptions) { o.Segments = 129 }},
		{"neg roughness", func(o *MeshVolcanoOptions) { o.RoughnessAmp = -0.1 }},
		{"inf roughness", func(o *MeshVolcanoOptions) { o.RoughnessAmp = math.Inf(1) }},
		{"bad rock color", func(o *MeshVolcanoOptions) { o.RockColor = "gray" }},
		{"bad ash color", func(o *MeshVolcanoOptions) { o.AshColor = "#12345" }},
		{"bad lava color", func(o *MeshVolcanoOptions) { o.LavaColor = "#zzzzzz" }},
		{"bad water color", func(o *MeshVolcanoOptions) { o.WaterColor = "blue" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshVolcanoOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshVolcano(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshVolcanoGLB("   ", DefaultMeshVolcanoOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
