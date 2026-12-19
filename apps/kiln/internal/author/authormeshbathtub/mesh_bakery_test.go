package authormeshbathtub

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildBakeryAllPresets(t *testing.T) {
	presets := []string{"parisian", "medieval", "victorian", "pizzeria", "modern"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshBakeryOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshBakery(opts)
			if err != nil {
				t.Fatalf("BuildMeshBakery(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 7 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >= 7 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.Height {
				t.Fatalf("%s roof/chimney should rise above wall height %v, got boundsMax.Y=%v", preset, opts.Height, rep.BoundsMax[1])
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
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
			}
			if !hasEmissive {
				t.Fatalf("%s expected at least one warm emissive material", preset)
			}
		})
	}
}

func TestBuildBakeryOptionsEffects(t *testing.T) {
	base := DefaultMeshBakeryOptions()
	base.Preset = "parisian"
	_, repBase, err := BuildMeshBakery(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	// Disabling awning reduces geometry.
	noAwning := base
	noAwning.AwningDepth = 0
	_, repNoAwning, err := BuildMeshBakery(noAwning)
	if err != nil {
		t.Fatalf("no awning: %v", err)
	}
	if repNoAwning.Triangles >= repBase.Triangles {
		t.Fatalf("expected awningDepth=0 to reduce triangles: noAwning=%d base=%d", repNoAwning.Triangles, repBase.Triangles)
	}

	// Disabling chimney reduces geometry.
	noChimney := base
	noChimney.Chimney = false
	_, repNoChimney, err := BuildMeshBakery(noChimney)
	if err != nil {
		t.Fatalf("no chimney: %v", err)
	}
	if repNoChimney.Triangles >= repBase.Triangles {
		t.Fatalf("expected chimney=false to reduce triangles: noChimney=%d base=%d", repNoChimney.Triangles, repBase.Triangles)
	}

	// Increasing tables adds geometry.
	moreTables := base
	moreTables.Tables = 4
	_, repMoreTables, err := BuildMeshBakery(moreTables)
	if err != nil {
		t.Fatalf("more tables: %v", err)
	}
	if repMoreTables.Triangles <= repBase.Triangles {
		t.Fatalf("expected tables=4 to add triangles: moreTables=%d base=%d", repMoreTables.Triangles, repBase.Triangles)
	}

	// Higher segments increases triangle count.
	highSegs := base
	highSegs.Segments = 32
	_, repHighSegs, err := BuildMeshBakery(highSegs)
	if err != nil {
		t.Fatalf("high segs: %v", err)
	}
	if repHighSegs.Triangles <= repBase.Triangles {
		t.Fatalf("expected segments=32 to add triangles: seg32=%d seg16=%d", repHighSegs.Triangles, repBase.Triangles)
	}
}

func TestBuildBakeryDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "bakery_a.glb")
	outB := filepath.Join(dir, "bakery_b.glb")
	outC := filepath.Join(dir, "bakery_c.glb")

	opts := DefaultMeshBakeryOptions()
	opts.Preset = "medieval"
	opts.WallColor = "#e0d4be"
	opts.AwningAColor = "#8c2d23"
	opts.AwningBColor = "#f4ead5"
	opts.RoofColor = "#4e3929"
	opts.GlassColor = "#90b8cc"
	opts.GlowColor = "#ffaa44"
	opts.Seed = 42

	repA, err := WriteMeshBakeryGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshBakeryGLB A: %v", err)
	}
	repB, err := WriteMeshBakeryGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshBakeryGLB B: %v", err)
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

	// Verify GLB parses cleanly.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != repA.Submeshes {
		t.Fatalf("GLB material count mismatch: glb=%d report=%d", len(g.Materials), repA.Submeshes)
	}

	// Different seed yields distinct deterministic output.
	optsC := opts
	optsC.Seed = 99
	if _, err := WriteMeshBakeryGLB(outC, optsC); err != nil {
		t.Fatalf("WriteMeshBakeryGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seeds to produce distinct geometry")
	}
}

func TestBuildBakeryValidation(t *testing.T) {
	bad := []MeshBakeryOptions{
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.Preset = "unknown"; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.Width = 0; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.Depth = -1; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.Height = math.NaN(); return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.AwningDepth = -0.2; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.Tables = -1; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.Tables = 7; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.Segments = 5; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.Segments = 49; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.WallColor = "red"; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.AwningAColor = "#123"; return o }(),
		func() MeshBakeryOptions { o := DefaultMeshBakeryOptions(); o.GlowColor = "#zzzzzz"; return o }(),
	}
	for i, tc := range bad {
		if _, _, err := BuildMeshBakery(tc); err == nil {
			t.Fatalf("case %d: expected error for %+v", i, tc)
		}
	}
	if _, err := WriteMeshBakeryGLB("", DefaultMeshBakeryOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
