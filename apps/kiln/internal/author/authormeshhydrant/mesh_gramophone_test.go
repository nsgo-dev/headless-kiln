package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildGramophoneAllPresets(t *testing.T) {
	presets := []string{"victorian", "cylinder", "victrola", "portable", "steampunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshGramophoneOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshGramophone(opts)
			if err != nil {
				t.Fatalf("BuildMeshGramophone(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			wantEmissive := preset == "steampunk"
			if rep.HasEmissive != wantEmissive {
				t.Fatalf("%s: HasEmissive=%v, want %v", preset, rep.HasEmissive, wantEmissive)
			}
			wantSubmeshes := 5
			if wantEmissive {
				wantSubmeshes = 6
			}
			if rep.Submeshes != wantSubmeshes || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != wantSubmeshes {
				t.Fatalf("%s: expected %d submeshes, got rep=%d parts=%d (mats=%v)",
					preset, wantSubmeshes, rep.Submeshes, len(built.Drawables[0].Parts), rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty geometry verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: not grounded at Y=0, boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.15 {
				t.Fatalf("%s: unexpectedly short boundsMax=%v", preset, rep.BoundsMax)
			}
			if wantEmissive && !slices.Contains(rep.Materials, "gramophone_emissive") {
				t.Fatalf("steampunk missing gramophone_emissive material: %v", rep.Materials)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attributes: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, p := range m.Positions {
					if !mgrmIsFinite(float64(p.X)) || !mgrmIsFinite(float64(p.Y)) || !mgrmIsFinite(float64(p.Z)) {
						t.Fatalf("%s part %d non-finite pos[%d]=%v", preset, pi, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if !mgrmIsFinite(float64(uv.X)) || !mgrmIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d non-finite uv[%d]=%v", preset, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildGramophoneOptionsAndVariations(t *testing.T) {
	// Larger horn dimensions increase bounds height and width.
	baseOpts := DefaultMeshGramophoneOptions()
	baseOpts.Preset = "victorian"
	_, repBase, err := BuildMeshGramophone(baseOpts)
	if err != nil {
		t.Fatalf("base victorian: %v", err)
	}

	largeHorn := baseOpts
	largeHorn.HornLength = 0.72
	largeHorn.HornRadius = 0.34
	largeHorn.HornFlutes = 14
	largeHorn.Segments = 36
	_, repLarge, err := BuildMeshGramophone(largeHorn)
	if err != nil {
		t.Fatalf("large horn victorian: %v", err)
	}
	if repLarge.BoundsMax[1] <= repBase.BoundsMax[1] {
		t.Fatalf("expected taller bounds with larger horn: base=%v large=%v", repBase.BoundsMax, repLarge.BoundsMax)
	}
	if repLarge.Triangles <= repBase.Triangles {
		t.Fatalf("expected more triangles with higher segments/flutes: base=%d large=%d", repBase.Triangles, repLarge.Triangles)
	}

	// Changing crank angle shifts geometry deterministically.
	crankA := baseOpts
	crankA.CrankAngle = 0
	builtA, _, err := BuildMeshGramophone(crankA)
	if err != nil {
		t.Fatalf("crankA: %v", err)
	}
	crankB := baseOpts
	crankB.CrankAngle = 145
	builtB, _, err := BuildMeshGramophone(crankB)
	if err != nil {
		t.Fatalf("crankB: %v", err)
	}
	diffFound := false
	posA := builtA.Drawables[0].Parts[1].Mesh.Positions
	posB := builtB.Drawables[0].Parts[1].Mesh.Positions
	for i := 0; i < len(posA) && i < len(posB); i++ {
		if math.Abs(float64(posA[i].Y-posB[i].Y)) > 1e-3 || math.Abs(float64(posA[i].Z-posB[i].Z)) > 1e-3 {
			diffFound = true
			break
		}
	}
	if !diffFound {
		t.Fatalf("expected crank-angle change to move brass crank geometry")
	}

	// Victrola floor-standing cabinet should be substantially taller than portable suitcase.
	vicOpts := DefaultMeshGramophoneOptions()
	vicOpts.Preset = "victrola"
	_, repVic, err := BuildMeshGramophone(vicOpts)
	if err != nil {
		t.Fatalf("victrola: %v", err)
	}
	portOpts := DefaultMeshGramophoneOptions()
	portOpts.Preset = "portable"
	_, repPort, err := BuildMeshGramophone(portOpts)
	if err != nil {
		t.Fatalf("portable: %v", err)
	}
	if repVic.BoundsMax[1] <= repPort.BoundsMax[1]*1.5 {
		t.Fatalf("expected victrola (%v) much taller than portable (%v)", repVic.BoundsMax[1], repPort.BoundsMax[1])
	}
}

func TestBuildGramophoneDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "gram_a.glb")
	outB := filepath.Join(dir, "gram_b.glb")
	outC := filepath.Join(dir, "gram_c.glb")

	opts := DefaultMeshGramophoneOptions()
	opts.Preset = "steampunk"
	opts.WoodColor = "#3a1e10"
	opts.BrassColor = "#d9923b"
	opts.VinylColor = "#121216"
	opts.FeltColor = "#165c38"
	opts.LabelColor = "#c4242b"
	opts.Seed = 42

	repA, err := WriteMeshGramophoneGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshGramophoneGLB A: %v", err)
	}
	repB, err := WriteMeshGramophoneGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshGramophoneGLB B: %v", err)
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

	// Verify GLB loads cleanly via gltf.Load and preserves all 6 materials.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in steampunk GLB, got %d", len(g.Materials))
	}

	// Different seed yields distinct deterministic output.
	opts.Seed = 99
	if _, err := WriteMeshGramophoneGLB(outC, opts); err != nil {
		t.Fatalf("WriteMeshGramophoneGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}
}

func TestBuildGramophoneValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshGramophoneOptions)
	}{
		{"bad preset", func(o *MeshGramophoneOptions) { o.Preset = "boombox" }},
		{"zero baseWidth", func(o *MeshGramophoneOptions) { o.BaseWidth = 0 }},
		{"neg baseHeight", func(o *MeshGramophoneOptions) { o.BaseHeight = -0.1 }},
		{"nan hornLength", func(o *MeshGramophoneOptions) { o.HornLength = math.NaN() }},
		{"zero hornRadius", func(o *MeshGramophoneOptions) { o.HornRadius = 0 }},
		{"flutes neg", func(o *MeshGramophoneOptions) { o.HornFlutes = -1 }},
		{"flutes too high", func(o *MeshGramophoneOptions) { o.HornFlutes = 25 }},
		{"inf crankAngle", func(o *MeshGramophoneOptions) { o.CrankAngle = math.Inf(1) }},
		{"segments too low", func(o *MeshGramophoneOptions) { o.Segments = 7 }},
		{"segments too high", func(o *MeshGramophoneOptions) { o.Segments = 65 }},
		{"bad wood color", func(o *MeshGramophoneOptions) { o.WoodColor = "brown" }},
		{"bad brass color", func(o *MeshGramophoneOptions) { o.BrassColor = "#12345" }},
		{"bad vinyl color", func(o *MeshGramophoneOptions) { o.VinylColor = "#zzzzzz" }},
		{"bad felt color", func(o *MeshGramophoneOptions) { o.FeltColor = "green" }},
		{"bad label color", func(o *MeshGramophoneOptions) { o.LabelColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGramophoneOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshGramophone(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGramophoneGLB("   ", DefaultMeshGramophoneOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
