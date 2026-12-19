package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCastleAllPresets(t *testing.T) {
	presets := []string{"medieval", "fairytale", "ruined", "kasbah", "dread"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCastleOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCastle(opts)
			if err != nil {
				t.Fatalf("BuildMeshCastle(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.KeepHeight {
				t.Fatalf("%s keep height not reached: boundsMax.Y=%v, keepHeight=%v", preset, rep.BoundsMax[1], opts.KeepHeight)
			}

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
			}

			if preset == "dread" {
				foundEmissive := false
				for _, part := range built.Drawables[0].Parts {
					e := part.Material.Emissive
					if e.X > 0 || e.Y > 0 || e.Z > 0 {
						foundEmissive = true
						break
					}
				}
				if !foundEmissive {
					t.Fatalf("dread preset should include emissive glowing slit windows")
				}
			}
		})
	}
}

func TestBuildCastleParametersEffect(t *testing.T) {
	base := DefaultMeshCastleOptions()
	base.Preset = "medieval"
	_, repBase, err := BuildMeshCastle(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	noBattlements := base
	noBattlements.Battlements = false
	_, repNoBat, err := BuildMeshCastle(noBattlements)
	if err != nil {
		t.Fatalf("no battlements: %v", err)
	}
	if repBase.Triangles <= repNoBat.Triangles {
		t.Fatalf("expected battlements to add triangles: with=%d without=%d", repBase.Triangles, repNoBat.Triangles)
	}

	moreTowers := base
	moreTowers.Towers = 7
	_, repMoreTowers, err := BuildMeshCastle(moreTowers)
	if err != nil {
		t.Fatalf("more towers: %v", err)
	}
	if repMoreTowers.Triangles <= repBase.Triangles {
		t.Fatalf("expected more towers to add triangles: towers7=%d towers4=%d", repMoreTowers.Triangles, repBase.Triangles)
	}

	noTowers := base
	noTowers.Towers = 0
	_, repNoTowers, err := BuildMeshCastle(noTowers)
	if err != nil {
		t.Fatalf("no towers: %v", err)
	}
	if repNoTowers.Triangles >= repBase.Triangles {
		t.Fatalf("expected 0 towers to have fewer triangles than 4 towers: t0=%d t4=%d", repNoTowers.Triangles, repBase.Triangles)
	}

	fine := base
	fine.Segments = 32
	_, repFine, err := BuildMeshCastle(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	if repFine.Triangles <= repBase.Triangles {
		t.Fatalf("expected higher segments to yield more triangles: seg32=%d seg16=%d", repFine.Triangles, repBase.Triangles)
	}
}

func TestBuildCastleDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "castle_a.glb")
	outB := filepath.Join(dir, "castle_b.glb")
	outC := filepath.Join(dir, "castle_c.glb")

	opts := DefaultMeshCastleOptions()
	opts.Preset = "ruined"
	opts.StoneColor = "#7a786c"
	opts.RoofColor = "#3c4448"
	opts.TrimColor = "#5c6054"
	opts.GateColor = "#3a2e22"
	opts.BannerColor = "#8a2828"
	opts.Seed = 42

	repA, err := WriteMeshCastleGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCastleGLB A: %v", err)
	}
	repB, err := WriteMeshCastleGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCastleGLB B: %v", err)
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
	if _, err := WriteMeshCastleGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCastleGLB C: %v", err)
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
	if len(g.Materials) < 5 {
		t.Fatalf("expected >=5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildCastleValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCastleOptions)
	}{
		{"bad preset", func(o *MeshCastleOptions) { o.Preset = "palace" }},
		{"zero width", func(o *MeshCastleOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshCastleOptions) { o.Depth = -5 }},
		{"nan wall height", func(o *MeshCastleOptions) { o.WallHeight = math.NaN() }},
		{"inf keep height", func(o *MeshCastleOptions) { o.KeepHeight = math.Inf(1) }},
		{"zero tower radius", func(o *MeshCastleOptions) { o.TowerRadius = 0 }},
		{"neg towers", func(o *MeshCastleOptions) { o.Towers = -1 }},
		{"too many towers", func(o *MeshCastleOptions) { o.Towers = 9 }},
		{"low segments", func(o *MeshCastleOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshCastleOptions) { o.Segments = 65 }},
		{"bad stone color", func(o *MeshCastleOptions) { o.StoneColor = "gray" }},
		{"bad roof color", func(o *MeshCastleOptions) { o.RoofColor = "#12345" }},
		{"bad trim color", func(o *MeshCastleOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad gate color", func(o *MeshCastleOptions) { o.GateColor = "brown" }},
		{"bad banner color", func(o *MeshCastleOptions) { o.BannerColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCastleOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCastle(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCastleGLB("   ", DefaultMeshCastleOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
