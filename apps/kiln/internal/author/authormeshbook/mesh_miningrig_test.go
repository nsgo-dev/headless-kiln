package authormeshbook

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildMiningrigAllPresets(t *testing.T) {
	presets := []string{"bucketwheel", "headframe", "drillrig", "scifi", "stampmill"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshMiningrigOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshMiningrig(opts)
			if err != nil {
				t.Fatalf("BuildMeshMiningrig(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 PBR submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s unexpectedly flat: boundsMax=%v", preset, rep.BoundsMax)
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
				t.Fatalf("%s expected at least one emissive glow material", preset)
			}
		})
	}
}

func TestBuildMiningrigParametersAndGeometry(t *testing.T) {
	base := DefaultMeshMiningrigOptions()
	base.Preset = "bucketwheel"
	base.Buckets = 8
	base.Segments = 10
	_, repBase, err := BuildMeshMiningrig(base)
	if err != nil {
		t.Fatalf("base bucketwheel: %v", err)
	}

	more := base
	more.Buckets = 18
	more.Segments = 24
	more.BoomAngle = 28
	more.WheelRadius = 4.2
	_, repMore, err := BuildMeshMiningrig(more)
	if err != nil {
		t.Fatalf("detailed bucketwheel: %v", err)
	}
	if repMore.Triangles <= repBase.Triangles || repMore.Vertices <= repBase.Vertices {
		t.Fatalf("expected more buckets/segments to increase geometry: base=(%d,%d) more=(%d,%d)",
			repBase.Vertices, repBase.Triangles, repMore.Vertices, repMore.Triangles)
	}
	if repMore.BoundsMax[1] <= repBase.BoundsMax[1] {
		t.Fatalf("expected higher boomAngle/wheelRadius to raise top bound: base=%.2f more=%.2f",
			repBase.BoundsMax[1], repMore.BoundsMax[1])
	}
}

func TestBuildMiningrigDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "rig_a.glb")
	outB := filepath.Join(dir, "rig_b.glb")
	outC := filepath.Join(dir, "rig_c.glb")

	opts := DefaultMeshMiningrigOptions()
	opts.Preset = "scifi"
	opts.SteelColor = "#384858"
	opts.PaintColor = "#206890"
	opts.AccentColor = "#f0a020"
	opts.TrackColor = "#1a1e24"
	opts.GlowColor = "#22e5ff"
	opts.Seed = 42

	repA, err := WriteMeshMiningrigGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshMiningrigGLB A: %v", err)
	}
	repB, err := WriteMeshMiningrigGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshMiningrigGLB B: %v", err)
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
	if _, err := WriteMeshMiningrigGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshMiningrigGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildMiningrigValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshMiningrigOptions)
	}{
		{"bad preset", func(o *MeshMiningrigOptions) { o.Preset = "dredge" }},
		{"neg length", func(o *MeshMiningrigOptions) { o.Length = -1 }},
		{"nan width", func(o *MeshMiningrigOptions) { o.Width = math.NaN() }},
		{"huge height", func(o *MeshMiningrigOptions) { o.Height = 500 }},
		{"small wheelRadius", func(o *MeshMiningrigOptions) { o.WheelRadius = 0.05 }},
		{"bad boomAngle", func(o *MeshMiningrigOptions) { o.BoomAngle = 90 }},
		{"low buckets", func(o *MeshMiningrigOptions) { o.Buckets = 2 }},
		{"high buckets", func(o *MeshMiningrigOptions) { o.Buckets = 40 }},
		{"low segments", func(o *MeshMiningrigOptions) { o.Segments = 4 }},
		{"high segments", func(o *MeshMiningrigOptions) { o.Segments = 64 }},
		{"bad steel color", func(o *MeshMiningrigOptions) { o.SteelColor = "gray" }},
		{"bad paint color", func(o *MeshMiningrigOptions) { o.PaintColor = "#123" }},
		{"bad accent color", func(o *MeshMiningrigOptions) { o.AccentColor = "#zzzzzz" }},
		{"bad track color", func(o *MeshMiningrigOptions) { o.TrackColor = "000000" }},
		{"bad glow color", func(o *MeshMiningrigOptions) { o.GlowColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshMiningrigOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshMiningrig(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshMiningrigGLB("   ", DefaultMeshMiningrigOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
