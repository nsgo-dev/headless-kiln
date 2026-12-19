package authormeshlightmap

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildInnAllPresets(t *testing.T) {
	presets := []string{"coaching", "ryokan", "chalet", "caravanserai", "motel"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshInnOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshInn(opts)
			if err != nil {
				t.Fatalf("BuildMeshInn(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", preset, rep.BoundsMax[1], opts.Height)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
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
			if !hasEmissive {
				t.Fatalf("%s expected at least one emissive material for warm glowing windows/signs", preset)
			}
		})
	}
}

func TestBuildInnOptionsImpact(t *testing.T) {
	base := DefaultMeshInnOptions()
	base.Preset = "chalet"
	base.Chimney = true
	base.Sign = true
	_, repBase, err := BuildMeshInn(base)
	if err != nil {
		t.Fatalf("base chalet: %v", err)
	}

	noChimney := base
	noChimney.Chimney = false
	_, repNoChim, err := BuildMeshInn(noChimney)
	if err != nil {
		t.Fatalf("no chimney chalet: %v", err)
	}
	if repBase.Triangles <= repNoChim.Triangles {
		t.Fatalf("expected chimney to add triangles: with=%d without=%d", repBase.Triangles, repNoChim.Triangles)
	}

	noSign := base
	noSign.Sign = false
	_, repNoSign, err := BuildMeshInn(noSign)
	if err != nil {
		t.Fatalf("no sign chalet: %v", err)
	}
	if repBase.Triangles <= repNoSign.Triangles {
		t.Fatalf("expected sign to add triangles: with=%d without=%d", repBase.Triangles, repNoSign.Triangles)
	}

	tall := DefaultMeshInnOptions()
	tall.Preset = "motel"
	tall.Stories = 3
	tall.Rooms = 6
	tall.Length = 18.0
	tall.Width = 12.0
	tall.Height = 11.5
	_, repTall, err := BuildMeshInn(tall)
	if err != nil {
		t.Fatalf("tall motel: %v", err)
	}
	if math.Abs(repTall.BoundsMin[1]) > 1e-4 || math.Abs(repTall.BoundsMax[1]-11.5) > 1e-3 {
		t.Fatalf("tall motel height bounds mismatch: min=%v max=%v", repTall.BoundsMin, repTall.BoundsMax)
	}

	small := tall
	small.Stories = 1
	small.Rooms = 2
	_, repSmall, err := BuildMeshInn(small)
	if err != nil {
		t.Fatalf("small motel: %v", err)
	}
	if repTall.Triangles <= repSmall.Triangles {
		t.Fatalf("expected more stories/rooms to yield more triangles: tall=%d small=%d", repTall.Triangles, repSmall.Triangles)
	}
}

func TestBuildInnDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "inn_a.glb")
	outB := filepath.Join(dir, "inn_b.glb")
	outC := filepath.Join(dir, "inn_c.glb")

	opts := DefaultMeshInnOptions()
	opts.Preset = "coaching"
	opts.WallColor = "#d2c8b0"
	opts.WoodColor = "#3d2817"
	opts.RoofColor = "#424852"
	opts.GlassColor = "#5a7485"
	opts.GlowColor = "#ffba52"
	opts.Seed = 42

	repA, err := WriteMeshInnGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshInnGLB A: %v", err)
	}
	repB, err := WriteMeshInnGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshInnGLB B: %v", err)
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
	optsDiff.Seed = 999
	if _, err := WriteMeshInnGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshInnGLB C: %v", err)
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

func TestBuildInnValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshInnOptions)
	}{
		{"bad preset", func(o *MeshInnOptions) { o.Preset = "castle" }},
		{"zero length", func(o *MeshInnOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshInnOptions) { o.Width = -5 }},
		{"nan height", func(o *MeshInnOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshInnOptions) { o.Height = math.Inf(1) }},
		{"low stories", func(o *MeshInnOptions) { o.Stories = 0 }},
		{"high stories", func(o *MeshInnOptions) { o.Stories = 5 }},
		{"low rooms", func(o *MeshInnOptions) { o.Rooms = 1 }},
		{"high rooms", func(o *MeshInnOptions) { o.Rooms = 9 }},
		{"low segments", func(o *MeshInnOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshInnOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshInnOptions) { o.WallColor = "stone" }},
		{"bad wood color", func(o *MeshInnOptions) { o.WoodColor = "#12345" }},
		{"bad roof color", func(o *MeshInnOptions) { o.RoofColor = "#zzzzzz" }},
		{"bad glass color", func(o *MeshInnOptions) { o.GlassColor = "blue" }},
		{"bad glow color", func(o *MeshInnOptions) { o.GlowColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshInnOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshInn(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshInnGLB("   ", DefaultMeshInnOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
