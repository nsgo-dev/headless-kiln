package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestBuildSpaceportAllPresets(t *testing.T) {
	presets := []string{"terminal", "frontier", "military", "orbital", "lunar"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshSpaceportOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshSpaceport(opts)
			if err != nil {
				t.Fatalf("BuildMeshSpaceport(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || rep.Materials != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 PBR submeshes for %s, got submeshes=%d mats=%d", preset, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.PadHeight {
				t.Fatalf("%s height too small: boundsMax=%v", preset, rep.BoundsMax)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "spaceport_glow" && part.Material.Emissive != (math3d.Vec3{}) {
					foundEmissive = true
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
				for i, p := range m.Positions {
					if !msptIsFinite(float64(p.X)) || !msptIsFinite(float64(p.Y)) || !msptIsFinite(float64(p.Z)) {
						t.Fatalf("%s part %d position[%d] non-finite: %v", preset, pi, i, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if !msptIsFinite(float64(uv.X)) || !msptIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}
			if !foundEmissive {
				t.Fatalf("%s missing emissive spaceport_glow material", preset)
			}
		})
	}
}

func TestBuildSpaceportTogglesAndScaling(t *testing.T) {
	base := DefaultMeshSpaceportOptions()
	base.Preset = "terminal"
	_, repBase, err := BuildMeshSpaceport(base)
	if err != nil {
		t.Fatalf("base terminal: %v", err)
	}

	noShields := base
	noShields.BlastShields = false
	_, repNoShields, err := BuildMeshSpaceport(noShields)
	if err != nil {
		t.Fatalf("no blast shields: %v", err)
	}
	if repNoShields.Triangles >= repBase.Triangles {
		t.Fatalf("expected disabling blast shields to reduce triangles: with=%d without=%d", repBase.Triangles, repNoShields.Triangles)
	}

	noBeacons := base
	noBeacons.Beacons = false
	_, repNoBeacons, err := BuildMeshSpaceport(noBeacons)
	if err != nil {
		t.Fatalf("no beacons: %v", err)
	}
	if repNoBeacons.Submeshes != 4 || repNoBeacons.Triangles >= repBase.Triangles {
		t.Fatalf("expected disabling beacons to drop glow submesh: submeshes=%d tris=%d vs base=%d",
			repNoBeacons.Submeshes, repNoBeacons.Triangles, repBase.Triangles)
	}

	large := base
	large.Radius = 20.0
	large.TowerHeight = 24.0
	large.Segments = 36
	_, repLarge, err := BuildMeshSpaceport(large)
	if err != nil {
		t.Fatalf("large terminal: %v", err)
	}
	if repLarge.BoundsMax[1] <= repBase.BoundsMax[1] || repLarge.Triangles <= repBase.Triangles {
		t.Fatalf("expected larger radius/tower/segments to grow bounds & triangles: large=(h=%.2f,tris=%d) base=(h=%.2f,tris=%d)",
			repLarge.BoundsMax[1], repLarge.Triangles, repBase.BoundsMax[1], repBase.Triangles)
	}
}

func TestBuildSpaceportDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "spaceport_a.glb")
	outB := filepath.Join(dir, "spaceport_b.glb")
	outC := filepath.Join(dir, "spaceport_c.glb")

	opts := DefaultMeshSpaceportOptions()
	opts.Preset = "orbital"
	opts.ConcreteColor = "#707882"
	opts.HullColor = "#d8e0ea"
	opts.TrimColor = "#242c38"
	opts.GlowColor = "#2ef2ff"
	opts.Seed = 42

	repA, err := WriteMeshSpaceportGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSpaceportGLB A: %v", err)
	}
	repB, err := WriteMeshSpaceportGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSpaceportGLB B: %v", err)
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

	// Different seed produces distinct deterministic geometry.
	optsDiff := opts
	optsDiff.Seed = 99
	if _, err := WriteMeshSpaceportGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshSpaceportGLB C: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different seed to produce distinct GLB bytes")
	}

	// Verify GLB round-trips cleanly through gltf.Load.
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

func TestBuildSpaceportValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshSpaceportOptions)
	}{
		{"bad preset", func(o *MeshSpaceportOptions) { o.Preset = "suborbital" }},
		{"zero radius", func(o *MeshSpaceportOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshSpaceportOptions) { o.Radius = -4 }},
		{"nan radius", func(o *MeshSpaceportOptions) { o.Radius = math.NaN() }},
		{"zero pad height", func(o *MeshSpaceportOptions) { o.PadHeight = 0 }},
		{"inf pad height", func(o *MeshSpaceportOptions) { o.PadHeight = math.Inf(1) }},
		{"zero tower height", func(o *MeshSpaceportOptions) { o.TowerHeight = 0 }},
		{"low segments", func(o *MeshSpaceportOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshSpaceportOptions) { o.Segments = 65 }},
		{"bad concrete color", func(o *MeshSpaceportOptions) { o.ConcreteColor = "grey" }},
		{"bad hull color", func(o *MeshSpaceportOptions) { o.HullColor = "#12345" }},
		{"bad trim color", func(o *MeshSpaceportOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad glow color", func(o *MeshSpaceportOptions) { o.GlowColor = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSpaceportOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshSpaceport(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSpaceportGLB("   ", DefaultMeshSpaceportOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
