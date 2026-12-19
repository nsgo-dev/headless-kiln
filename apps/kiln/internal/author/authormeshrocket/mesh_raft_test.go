package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildRaftAllPresets(t *testing.T) {
	presets := []string{"castaway", "whitewater", "zodiac", "liferaft", "bamboo"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshRaftOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshRaft(opts)
			if err != nil {
				t.Fatalf("BuildMeshRaft(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes < 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("expected >=4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.3 {
				t.Fatalf("%s height unexpectedly low: boundsMax=%v", preset, rep.BoundsMax)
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
		})
	}
}

func TestBuildRaftOptionsToggleGeometry(t *testing.T) {
	base := DefaultMeshRaftOptions()
	base.Preset = "castaway"
	_, repFull, err := BuildMeshRaft(base)
	if err != nil {
		t.Fatalf("full castaway: %v", err)
	}

	noSail := base
	noSail.Sail = false
	_, repNoSail, err := BuildMeshRaft(noSail)
	if err != nil {
		t.Fatalf("no sail castaway: %v", err)
	}
	if repFull.Triangles <= repNoSail.Triangles || repFull.BoundsMax[1] <= repNoSail.BoundsMax[1] {
		t.Fatalf("expected sail to add geometry & height: full=(%d, %.2f) noSail=(%d, %.2f)",
			repFull.Triangles, repFull.BoundsMax[1], repNoSail.Triangles, repNoSail.BoundsMax[1])
	}

	noCargo := base
	noCargo.Cargo = false
	_, repNoCargo, err := BuildMeshRaft(noCargo)
	if err != nil {
		t.Fatalf("no cargo castaway: %v", err)
	}
	if repFull.Triangles <= repNoCargo.Triangles {
		t.Fatalf("expected cargo to add geometry: full=%d noCargo=%d", repFull.Triangles, repNoCargo.Triangles)
	}

	moreLogs := base
	moreLogs.LogCount = 12
	moreLogs.Segments = 24
	_, repDense, err := BuildMeshRaft(moreLogs)
	if err != nil {
		t.Fatalf("dense castaway: %v", err)
	}
	if repDense.Triangles <= repFull.Triangles {
		t.Fatalf("expected higher logCount/segments to yield more triangles: dense=%d base=%d",
			repDense.Triangles, repFull.Triangles)
	}

	// Verify liferaft retains glowing emissive strobe beacon even without canopy.
	lifeNoCanopy := DefaultMeshRaftOptions()
	lifeNoCanopy.Preset = "liferaft"
	lifeNoCanopy.Sail = false
	builtLife, _, err := BuildMeshRaft(lifeNoCanopy)
	if err != nil {
		t.Fatalf("liferaft no canopy: %v", err)
	}
	hasEmissive := false
	for _, p := range builtLife.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			hasEmissive = true
			break
		}
	}
	if !hasEmissive {
		t.Fatalf("expected liferaft to include emissive rescue strobe material")
	}
}

func TestBuildRaftDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "raft_a.glb")
	outB := filepath.Join(dir, "raft_b.glb")
	outC := filepath.Join(dir, "raft_c.glb")

	opts := DefaultMeshRaftOptions()
	opts.Preset = "bamboo"
	opts.Length = 4.2
	opts.Width = 2.6
	opts.HullColor = "#c8a24a"
	opts.RopeColor = "#6a4828"
	opts.SailColor = "#dfcca2"
	opts.AccentColor = "#5a3a1e"
	opts.LightColor = "#ffbb55"
	opts.Seed = 42

	repA, err := WriteMeshRaftGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshRaftGLB A: %v", err)
	}
	repB, err := WriteMeshRaftGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshRaftGLB B: %v", err)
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
	if _, err := WriteMeshRaftGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshRaftGLB C: %v", err)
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
	if len(g.Materials) < 4 {
		t.Fatalf("expected >=4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildRaftValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshRaftOptions)
	}{
		{"bad preset", func(o *MeshRaftOptions) { o.Preset = "kayak" }},
		{"zero length", func(o *MeshRaftOptions) { o.Length = 0 }},
		{"neg length", func(o *MeshRaftOptions) { o.Length = -1 }},
		{"nan length", func(o *MeshRaftOptions) { o.Length = math.NaN() }},
		{"zero width", func(o *MeshRaftOptions) { o.Width = 0 }},
		{"inf width", func(o *MeshRaftOptions) { o.Width = math.Inf(1) }},
		{"low logCount", func(o *MeshRaftOptions) { o.LogCount = 2 }},
		{"high logCount", func(o *MeshRaftOptions) { o.LogCount = 17 }},
		{"zero tubeRadius", func(o *MeshRaftOptions) { o.TubeRadius = 0 }},
		{"low segments", func(o *MeshRaftOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshRaftOptions) { o.Segments = 65 }},
		{"bad hull color", func(o *MeshRaftOptions) { o.HullColor = "brown" }},
		{"bad rope color", func(o *MeshRaftOptions) { o.RopeColor = "#12345" }},
		{"bad sail color", func(o *MeshRaftOptions) { o.SailColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshRaftOptions) { o.AccentColor = "123" }},
		{"bad light color", func(o *MeshRaftOptions) { o.LightColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRaftOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshRaft(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshRaftGLB("   ", DefaultMeshRaftOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
