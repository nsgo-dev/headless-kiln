package authormeshtelevision

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildStadiumAllPresets(t *testing.T) {
	presets := []string{"football", "baseball", "athletics", "dome", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshStadiumOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshStadium(opts)
			if err != nil {
				t.Fatalf("BuildMeshStadium(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != int(mstdSlotCount) || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != int(mstdSlotCount) {
				t.Fatalf("expected %d submeshes for %s, got %d", mstdSlotCount, preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.75 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, height=%v", preset, rep.BoundsMax[1], opts.Height)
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
				t.Fatalf("%s expected at least one emissive lighting/scoreboard material", preset)
			}
		})
	}
}

func TestBuildStadiumParameters(t *testing.T) {
	// Tiers and light towers increase geometry.
	base := DefaultMeshStadiumOptions()
	base.Preset = "football"
	base.Tiers = 1
	base.LightTowers = 0
	base.RoofCover = 0
	_, repBase, err := BuildMeshStadium(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	rich := base
	rich.Tiers = 3
	rich.LightTowers = 6
	rich.RoofCover = 0.85
	_, repRich, err := BuildMeshStadium(rich)
	if err != nil {
		t.Fatalf("rich: %v", err)
	}
	if repRich.Triangles <= repBase.Triangles || repRich.Submeshes <= repBase.Submeshes {
		t.Fatalf("expected tiers/towers/roof to add geometry and roof submesh: base=(%d,%d) rich=(%d,%d)",
			repBase.Triangles, repBase.Submeshes, repRich.Triangles, repRich.Submeshes)
	}

	// Higher segments yields more triangles.
	coarse := DefaultMeshStadiumOptions()
	coarse.Preset = "dome"
	coarse.Segments = 16
	_, repCoarse, err := BuildMeshStadium(coarse)
	if err != nil {
		t.Fatalf("coarse dome: %v", err)
	}
	fine := coarse
	fine.Segments = 64
	_, repFine, err := BuildMeshStadium(fine)
	if err != nil {
		t.Fatalf("fine dome: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg64=%d seg16=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildStadiumDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "stadium_a.glb")
	outB := filepath.Join(dir, "stadium_b.glb")
	outC := filepath.Join(dir, "stadium_c.glb")

	opts := DefaultMeshStadiumOptions()
	opts.Preset = "scifi"
	opts.ConcreteColor = "#2a313d"
	opts.SeatColor = "#14487a"
	opts.TurfColor = "#1a8c6c"
	opts.RoofColor = "#4e5b6e"
	opts.LightColor = "#38e8ff"
	opts.Seed = 42

	repA, err := WriteMeshStadiumGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshStadiumGLB A: %v", err)
	}
	repB, err := WriteMeshStadiumGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshStadiumGLB B: %v", err)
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
	if _, err := WriteMeshStadiumGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshStadiumGLB C: %v", err)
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
	if len(g.Materials) != int(mstdSlotCount) {
		t.Fatalf("expected %d materials in GLB, got %d", mstdSlotCount, len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildStadiumValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshStadiumOptions)
	}{
		{"bad preset", func(o *MeshStadiumOptions) { o.Preset = "velodrome" }},
		{"zero length", func(o *MeshStadiumOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshStadiumOptions) { o.Width = -10 }},
		{"nan height", func(o *MeshStadiumOptions) { o.Height = math.NaN() }},
		{"low tiers", func(o *MeshStadiumOptions) { o.Tiers = 0 }},
		{"high tiers", func(o *MeshStadiumOptions) { o.Tiers = 5 }},
		{"neg light towers", func(o *MeshStadiumOptions) { o.LightTowers = -1 }},
		{"high light towers", func(o *MeshStadiumOptions) { o.LightTowers = 9 }},
		{"neg roof cover", func(o *MeshStadiumOptions) { o.RoofCover = -0.1 }},
		{"high roof cover", func(o *MeshStadiumOptions) { o.RoofCover = 1.2 }},
		{"low segments", func(o *MeshStadiumOptions) { o.Segments = 12 }},
		{"high segments", func(o *MeshStadiumOptions) { o.Segments = 100 }},
		{"bad concrete color", func(o *MeshStadiumOptions) { o.ConcreteColor = "gray" }},
		{"bad seat color", func(o *MeshStadiumOptions) { o.SeatColor = "#12345" }},
		{"bad turf color", func(o *MeshStadiumOptions) { o.TurfColor = "#zzzzzz" }},
		{"bad roof color", func(o *MeshStadiumOptions) { o.RoofColor = "white" }},
		{"bad light color", func(o *MeshStadiumOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshStadiumOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshStadium(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshStadiumGLB("   ", DefaultMeshStadiumOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
