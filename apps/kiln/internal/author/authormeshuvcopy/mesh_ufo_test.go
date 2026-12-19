package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildUFOAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		wantSubmesh  int
		wantBeamPart bool
	}{
		{"saucer", 4, false},
		{"scout", 4, false},
		{"abductor", 5, true},
		{"tripod", 4, false},
		{"mothership", 4, false},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshUFOOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshUFO(opts)
			if err != nil {
				t.Fatalf("BuildMeshUFO(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Submeshes != tc.wantSubmesh || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != tc.wantSubmesh {
				t.Fatalf("expected %d submeshes for %s, got %d", tc.wantSubmesh, tc.name, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("degenerate Y bounds for %s: min=%v max=%v", tc.name, rep.BoundsMin, rep.BoundsMax)
			}

			hasEmissive := false
			hasBeam := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.name, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.name, pi, i, idx, len(m.Positions))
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
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
				if part.Material.Name == "ufo_beam" {
					hasBeam = true
					if part.Material.AlphaMode != render3d.AlphaBlend || !part.Material.DoubleSided {
						t.Fatalf("expected translucent double-sided beam material, got %+v", part.Material)
					}
				}
			}
			if !hasEmissive {
				t.Fatalf("%s expected emissive material part", tc.name)
			}
			if hasBeam != tc.wantBeamPart {
				t.Fatalf("%s beam part mismatch: got %v, want %v", tc.name, hasBeam, tc.wantBeamPart)
			}
		})
	}
}

func TestBuildUFOParameterVariations(t *testing.T) {
	// Abductor with BeamHeight == 0 omits beam submesh.
	noBeam := DefaultMeshUFOOptions()
	noBeam.Preset = "abductor"
	noBeam.BeamHeight = 0
	_, repNoBeam, err := BuildMeshUFO(noBeam)
	if err != nil {
		t.Fatalf("abductor no beam: %v", err)
	}
	if repNoBeam.Submeshes != 4 {
		t.Fatalf("expected 4 submeshes when beamHeight=0, got %d", repNoBeam.Submeshes)
	}

	// More lights and legs increase geometry count.
	base := DefaultMeshUFOOptions()
	base.Preset = "saucer"
	base.LightsCount = 0
	base.LegCount = 2
	_, repBase, err := BuildMeshUFO(base)
	if err != nil {
		t.Fatalf("base saucer: %v", err)
	}

	rich := base
	rich.LightsCount = 16
	rich.LegCount = 5
	_, repRich, err := BuildMeshUFO(rich)
	if err != nil {
		t.Fatalf("rich saucer: %v", err)
	}
	if repRich.Triangles <= repBase.Triangles || repRich.Vertices <= repBase.Vertices {
		t.Fatalf("expected more lights/legs to increase geometry: rich=(%d,%d) base=(%d,%d)",
			repRich.Vertices, repRich.Triangles, repBase.Vertices, repBase.Triangles)
	}

	// Higher segments increase triangle count.
	coarse := DefaultMeshUFOOptions()
	coarse.Preset = "mothership"
	coarse.Segments = 12
	_, repCoarse, err := BuildMeshUFO(coarse)
	if err != nil {
		t.Fatalf("coarse mothership: %v", err)
	}
	fine := coarse
	fine.Segments = 48
	_, repFine, err := BuildMeshUFO(fine)
	if err != nil {
		t.Fatalf("fine mothership: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected finer segments to yield more triangles: seg48=%d seg12=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildUFODeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "ufo_a.glb")
	outB := filepath.Join(dir, "ufo_b.glb")
	outC := filepath.Join(dir, "ufo_c.glb")

	opts := DefaultMeshUFOOptions()
	opts.Preset = "abductor"
	opts.Radius = 4.0
	opts.Height = 1.6
	opts.DomeRadius = 1.5
	opts.BeamHeight = 5.0
	opts.LightsCount = 16
	opts.HullColor = "#9aa6b8"
	opts.DomeColor = "#244e6e"
	opts.GlowColor = "#2ef5a8"
	opts.AccentColor = "#1f242c"
	opts.Seed = 42

	repA, err := WriteMeshUFOGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshUFOGLB A: %v", err)
	}
	repB, err := WriteMeshUFOGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshUFOGLB B: %v", err)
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
	if _, err := WriteMeshUFOGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshUFOGLB C: %v", err)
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
		t.Fatalf("expected 5 materials in abductor GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildUFOValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshUFOOptions)
	}{
		{"bad preset", func(o *MeshUFOOptions) { o.Preset = "zeppelin" }},
		{"zero radius", func(o *MeshUFOOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshUFOOptions) { o.Radius = -2 }},
		{"nan radius", func(o *MeshUFOOptions) { o.Radius = math.NaN() }},
		{"zero height", func(o *MeshUFOOptions) { o.Height = 0 }},
		{"inf height", func(o *MeshUFOOptions) { o.Height = math.Inf(1) }},
		{"zero dome radius", func(o *MeshUFOOptions) { o.DomeRadius = 0 }},
		{"neg lights", func(o *MeshUFOOptions) { o.LightsCount = -1 }},
		{"too many lights", func(o *MeshUFOOptions) { o.LightsCount = 65 }},
		{"neg beam height", func(o *MeshUFOOptions) { o.BeamHeight = -0.1 }},
		{"few legs", func(o *MeshUFOOptions) { o.LegCount = 1 }},
		{"many legs", func(o *MeshUFOOptions) { o.LegCount = 9 }},
		{"low segments", func(o *MeshUFOOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshUFOOptions) { o.Segments = 65 }},
		{"bad hull color", func(o *MeshUFOOptions) { o.HullColor = "silver" }},
		{"bad dome color", func(o *MeshUFOOptions) { o.DomeColor = "#12345" }},
		{"bad glow color", func(o *MeshUFOOptions) { o.GlowColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshUFOOptions) { o.AccentColor = "dark" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshUFOOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshUFO(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshUFOGLB("   ", DefaultMeshUFOOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
