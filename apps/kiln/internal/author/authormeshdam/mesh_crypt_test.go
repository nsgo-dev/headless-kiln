package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCryptAllPresets(t *testing.T) {
	presets := []string{"catacomb", "royal", "ossuary", "pharaoh", "barrow"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCryptOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCrypt(opts)
			if err != nil {
				t.Fatalf("BuildMeshCrypt(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.05 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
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
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected at least one emissive material when candles=true", preset)
			}
		})
	}
}

func TestBuildCryptFeatureTogglesAndOptions(t *testing.T) {
	base := DefaultMeshCryptOptions()
	base.Preset = "catacomb"
	_, repBase, err := BuildMeshCrypt(base)
	if err != nil {
		t.Fatalf("base catacomb: %v", err)
	}

	noSarc := base
	noSarc.Sarcophagus = false
	_, repNoSarc, err := BuildMeshCrypt(noSarc)
	if err != nil {
		t.Fatalf("no sarcophagus: %v", err)
	}
	if repBase.Triangles <= repNoSarc.Triangles {
		t.Fatalf("expected sarcophagus to add triangles: with=%d without=%d", repBase.Triangles, repNoSarc.Triangles)
	}

	noCandles := base
	noCandles.Candles = false
	builtNoCandles, repNoCandles, err := BuildMeshCrypt(noCandles)
	if err != nil {
		t.Fatalf("no candles: %v", err)
	}
	if repBase.Triangles <= repNoCandles.Triangles {
		t.Fatalf("expected candles to add triangles: with=%d without=%d", repBase.Triangles, repNoCandles.Triangles)
	}
	for _, p := range builtNoCandles.Drawables[0].Parts {
		if p.Material.Name == "crypt_glow" {
			t.Fatalf("did not expect crypt_glow submesh when candles=false")
		}
	}

	moreNiches := base
	moreNiches.Niches = 5
	_, repMoreNiches, err := BuildMeshCrypt(moreNiches)
	if err != nil {
		t.Fatalf("more niches: %v", err)
	}
	if repMoreNiches.Triangles <= repBase.Triangles {
		t.Fatalf("expected more niches to increase triangles: n5=%d n3=%d", repMoreNiches.Triangles, repBase.Triangles)
	}

	fine := base
	fine.Segments = 32
	_, repFine, err := BuildMeshCrypt(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	if repFine.Triangles <= repBase.Triangles {
		t.Fatalf("expected more segments to increase triangles: seg32=%d seg16=%d", repFine.Triangles, repBase.Triangles)
	}
}

func TestBuildCryptDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "crypt_a.glb")
	outB := filepath.Join(dir, "crypt_b.glb")
	outC := filepath.Join(dir, "crypt_c.glb")

	opts := DefaultMeshCryptOptions()
	opts.Preset = "ossuary"
	opts.Length = 10.5
	opts.Width = 7.0
	opts.Height = 5.2
	opts.Niches = 4
	opts.StoneColor = "#3c3a40"
	opts.TrimColor = "#c4ba9f"
	opts.IronColor = "#202226"
	opts.GoldColor = "#b8903c"
	opts.GlowColor = "#66ff88"
	opts.Seed = 42

	repA, err := WriteMeshCryptGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCryptGLB A: %v", err)
	}
	repB, err := WriteMeshCryptGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCryptGLB B: %v", err)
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
	if _, err := WriteMeshCryptGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCryptGLB C: %v", err)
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

func TestBuildCryptValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCryptOptions)
	}{
		{"bad preset", func(o *MeshCryptOptions) { o.Preset = "dungeon" }},
		{"low length", func(o *MeshCryptOptions) { o.Length = 0.5 }},
		{"high length", func(o *MeshCryptOptions) { o.Length = 50 }},
		{"nan width", func(o *MeshCryptOptions) { o.Width = math.NaN() }},
		{"inf height", func(o *MeshCryptOptions) { o.Height = math.Inf(1) }},
		{"neg niches", func(o *MeshCryptOptions) { o.Niches = -1 }},
		{"high niches", func(o *MeshCryptOptions) { o.Niches = 9 }},
		{"low segments", func(o *MeshCryptOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshCryptOptions) { o.Segments = 49 }},
		{"bad stone color", func(o *MeshCryptOptions) { o.StoneColor = "gray" }},
		{"bad trim color", func(o *MeshCryptOptions) { o.TrimColor = "#12345" }},
		{"bad iron color", func(o *MeshCryptOptions) { o.IronColor = "#zzzzzz" }},
		{"bad gold color", func(o *MeshCryptOptions) { o.GoldColor = "gold" }},
		{"bad glow color", func(o *MeshCryptOptions) { o.GlowColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCryptOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCrypt(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCryptGLB("   ", DefaultMeshCryptOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
