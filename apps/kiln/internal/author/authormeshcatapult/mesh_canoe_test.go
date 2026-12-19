package authormeshcatapult

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCanoeAllPresets(t *testing.T) {
	presets := []string{"birchbark", "cedar", "outrigger", "dugout", "aluminum"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCanoeOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCanoe(opts)
			if err != nil {
				t.Fatalf("BuildMeshCanoe(%s): %v", preset, err)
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
			zSpan := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(zSpan-opts.Length) > 0.25 {
				t.Fatalf("%s length mismatch: zSpan=%.3f, want ~%.3f", preset, zSpan, opts.Length)
			}
			if preset == "outrigger" {
				// Outrigger ama float extends far to starboard (+X).
				if rep.BoundsMax[0] < opts.Beam {
					t.Fatalf("outrigger expected ama float beyond beam: boundsMax.X=%.3f, beam=%.3f", rep.BoundsMax[0], opts.Beam)
				}
				if !rep.Sail {
					t.Fatalf("expected outrigger default sail=true")
				}
			} else if rep.Sail {
				t.Fatalf("expected sail=false for non-outrigger preset %s", preset)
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
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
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
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestBuildCanoeParameterVariations(t *testing.T) {
	base := DefaultMeshCanoeOptions()
	base.Preset = "cedar"
	base.Seats = 0
	base.Paddles = 0
	_, repEmpty, err := BuildMeshCanoe(base)
	if err != nil {
		t.Fatalf("empty cedar: %v", err)
	}

	full := base
	full.Seats = 3
	full.Paddles = 2
	_, repFull, err := BuildMeshCanoe(full)
	if err != nil {
		t.Fatalf("full cedar: %v", err)
	}
	if repFull.Triangles <= repEmpty.Triangles {
		t.Fatalf("expected seats & paddles to add geometry: full=%d empty=%d", repFull.Triangles, repEmpty.Triangles)
	}
	if repFull.Submeshes <= repEmpty.Submeshes {
		t.Fatalf("expected seats & paddles to add material submeshes: full=%d empty=%d", repFull.Submeshes, repEmpty.Submeshes)
	}

	// Outrigger sail toggle.
	outWithSail := DefaultMeshCanoeOptions()
	outWithSail.Preset = "outrigger"
	outWithSail.Sail = true
	_, repSail, err := BuildMeshCanoe(outWithSail)
	if err != nil {
		t.Fatalf("outrigger with sail: %v", err)
	}
	outNoSail := outWithSail
	outNoSail.Sail = false
	_, repNoSail, err := BuildMeshCanoe(outNoSail)
	if err != nil {
		t.Fatalf("outrigger without sail: %v", err)
	}
	if repSail.BoundsMax[1] <= repNoSail.BoundsMax[1]+0.5 {
		t.Fatalf("expected crab-claw sail to raise boundsMax.Y: sail=%.3f noSail=%.3f", repSail.BoundsMax[1], repNoSail.BoundsMax[1])
	}

	// Segments variation.
	fine := DefaultMeshCanoeOptions()
	fine.Segments = 40
	_, repFine, err := BuildMeshCanoe(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	coarse := fine
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshCanoe(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg40=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildCanoeDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "canoe_a.glb")
	outB := filepath.Join(dir, "canoe_b.glb")
	outC := filepath.Join(dir, "canoe_c.glb")

	opts := DefaultMeshCanoeOptions()
	opts.Preset = "birchbark"
	opts.HullColor = "#e4d8bd"
	opts.GunwaleColor = "#6a4222"
	opts.RibColor = "#b87e48"
	opts.SeatColor = "#cfa96c"
	opts.PaddleColor = "#9d6b38"
	opts.Seed = 42

	repA, err := WriteMeshCanoeGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCanoeGLB A: %v", err)
	}
	repB, err := WriteMeshCanoeGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCanoeGLB B: %v", err)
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
	if _, err := WriteMeshCanoeGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCanoeGLB C: %v", err)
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

func TestBuildCanoeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCanoeOptions)
	}{
		{"bad preset", func(o *MeshCanoeOptions) { o.Preset = "kayak" }},
		{"zero length", func(o *MeshCanoeOptions) { o.Length = 0 }},
		{"neg length", func(o *MeshCanoeOptions) { o.Length = -2.0 }},
		{"nan length", func(o *MeshCanoeOptions) { o.Length = math.NaN() }},
		{"zero beam", func(o *MeshCanoeOptions) { o.Beam = 0 }},
		{"zero depth", func(o *MeshCanoeOptions) { o.Depth = 0 }},
		{"neg rocker", func(o *MeshCanoeOptions) { o.Rocker = -0.05 }},
		{"inf rocker", func(o *MeshCanoeOptions) { o.Rocker = math.Inf(1) }},
		{"neg seats", func(o *MeshCanoeOptions) { o.Seats = -1 }},
		{"too many seats", func(o *MeshCanoeOptions) { o.Seats = 5 }},
		{"neg paddles", func(o *MeshCanoeOptions) { o.Paddles = -1 }},
		{"too many paddles", func(o *MeshCanoeOptions) { o.Paddles = 5 }},
		{"low segments", func(o *MeshCanoeOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshCanoeOptions) { o.Segments = 65 }},
		{"bad hull color", func(o *MeshCanoeOptions) { o.HullColor = "brown" }},
		{"bad gunwale color", func(o *MeshCanoeOptions) { o.GunwaleColor = "#12345" }},
		{"bad rib color", func(o *MeshCanoeOptions) { o.RibColor = "#zzzzzz" }},
		{"bad seat color", func(o *MeshCanoeOptions) { o.SeatColor = "tan" }},
		{"bad paddle color", func(o *MeshCanoeOptions) { o.PaddleColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCanoeOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCanoe(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCanoeGLB("   ", DefaultMeshCanoeOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
