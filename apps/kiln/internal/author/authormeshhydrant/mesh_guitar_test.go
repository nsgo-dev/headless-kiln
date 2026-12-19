package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildGuitarAllPresets(t *testing.T) {
	presets := []string{"electric", "acoustic", "flyingv", "bass", "lute"}
	for _, preset := range presets {
		for _, withStand := range []bool{false, true} {
			name := preset
			if withStand {
				name += "_stand"
			}
			t.Run(name, func(t *testing.T) {
				opts := DefaultMeshGuitarOptions()
				opts.Preset = preset
				opts.Stand = withStand

				built, rep, err := BuildMeshGuitar(opts)
				if err != nil {
					t.Fatalf("BuildMeshGuitar(%s): %v", name, err)
				}
				if rep.Preset != preset {
					t.Fatalf("got preset %q, want %q", rep.Preset, preset)
				}
				if rep.Stand != withStand {
					t.Fatalf("got stand %v, want %v", rep.Stand, withStand)
				}
				if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
					t.Fatalf("expected 5 submeshes for %s, got %d", name, rep.Submeshes)
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 {
					t.Fatalf("empty geometry for %s: verts=%d tris=%d", name, rep.Vertices, rep.Triangles)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("%s not grounded at Y=0: boundsMin=%v", name, rep.BoundsMin)
				}
				if !withStand {
					// Standalone instrument height matches configured length closely (accounting for bottom strap button).
					if rep.BoundsMax[1] < rep.Length*0.95 || rep.BoundsMax[1] > rep.Length*1.06 {
						t.Fatalf("%s standalone height %v outside expected range around length %v", name, rep.BoundsMax[1], rep.Length)
					}
				} else {
					if rep.BoundsMax[1] <= rep.Length {
						t.Fatalf("%s with stand expected height > length (%v <= %v)", name, rep.BoundsMax[1], rep.Length)
					}
				}

				for pi, part := range built.Drawables[0].Parts {
					m := part.Mesh
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
							name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %d non-triangle index count %d", name, pi, len(m.Indices))
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %d index[%d]=%d out of range %d", name, pi, i, idx, len(m.Positions))
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", name, pi, i, l, n)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %d uv[%d] non-finite: %v", name, pi, i, uv)
						}
					}
				}
			})
		}
	}
}

func TestBuildGuitarOptionsAffectGeometry(t *testing.T) {
	base := DefaultMeshGuitarOptions()
	base.Preset = "electric"
	base.Stand = false
	_, repBase, err := BuildMeshGuitar(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	withStand := base
	withStand.Stand = true
	_, repStand, err := BuildMeshGuitar(withStand)
	if err != nil {
		t.Fatalf("withStand: %v", err)
	}
	if repStand.Triangles <= repBase.Triangles {
		t.Fatalf("expected stand to add triangles: stand=%d base=%d", repStand.Triangles, repBase.Triangles)
	}

	moreStrings := base
	moreStrings.Strings = 8
	_, repStrings, err := BuildMeshGuitar(moreStrings)
	if err != nil {
		t.Fatalf("moreStrings: %v", err)
	}
	if repStrings.Triangles <= repBase.Triangles {
		t.Fatalf("expected 8 strings > 6 strings triangles: %d <= %d", repStrings.Triangles, repBase.Triangles)
	}

	moreFrets := base
	moreFrets.Frets = 24
	fewerFrets := base
	fewerFrets.Frets = 12
	_, rep24, err := BuildMeshGuitar(moreFrets)
	if err != nil {
		t.Fatalf("24 frets: %v", err)
	}
	_, rep12, err := BuildMeshGuitar(fewerFrets)
	if err != nil {
		t.Fatalf("12 frets: %v", err)
	}
	if rep24.Triangles <= rep12.Triangles {
		t.Fatalf("expected 24 frets > 12 frets triangles: %d <= %d", rep24.Triangles, rep12.Triangles)
	}

	hiSeg := base
	hiSeg.Segments = 40
	loSeg := base
	loSeg.Segments = 10
	_, repHi, err := BuildMeshGuitar(hiSeg)
	if err != nil {
		t.Fatalf("hiSeg: %v", err)
	}
	_, repLo, err := BuildMeshGuitar(loSeg)
	if err != nil {
		t.Fatalf("loSeg: %v", err)
	}
	if repHi.Triangles <= repLo.Triangles {
		t.Fatalf("expected segments=40 > segments=10 triangles: %d <= %d", repHi.Triangles, repLo.Triangles)
	}

	// Bass defaults to 4 strings; acoustic defaults to 6; lute defaults to 8.
	bassOpts := DefaultMeshGuitarOptions()
	bassOpts.Preset = "bass"
	_, repBass, err := BuildMeshGuitar(bassOpts)
	if err != nil {
		t.Fatalf("bass: %v", err)
	}
	if repBass.Strings != 4 {
		t.Fatalf("expected bass default strings=4, got %d", repBass.Strings)
	}

	luteOpts := DefaultMeshGuitarOptions()
	luteOpts.Preset = "lute"
	_, repLute, err := BuildMeshGuitar(luteOpts)
	if err != nil {
		t.Fatalf("lute: %v", err)
	}
	if repLute.Strings != 8 {
		t.Fatalf("expected lute default strings=8, got %d", repLute.Strings)
	}
}

func TestBuildGuitarDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "guitar_a.glb")
	outB := filepath.Join(dir, "guitar_b.glb")
	outC := filepath.Join(dir, "guitar_c.glb")

	opts := DefaultMeshGuitarOptions()
	opts.Preset = "electric"
	opts.Length = 1.05
	opts.BodyWidth = 0.35
	opts.BodyDepth = 0.048
	opts.Strings = 6
	opts.Frets = 22
	opts.Stand = true
	opts.BodyColor = "#1a5cb8"
	opts.GuardColor = "#f0eadc"
	opts.NeckColor = "#d8b47c"
	opts.ChromeColor = "#e0e5ea"
	opts.StringColor = "#c0c8d0"
	opts.Seed = 42

	repA, err := WriteMeshGuitarGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshGuitarGLB A: %v", err)
	}
	repB, err := WriteMeshGuitarGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshGuitarGLB B: %v", err)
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
	if _, err := WriteMeshGuitarGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshGuitarGLB C: %v", err)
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

func TestBuildGuitarValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshGuitarOptions)
	}{
		{"bad preset", func(o *MeshGuitarOptions) { o.Preset = "banjo" }},
		{"neg length", func(o *MeshGuitarOptions) { o.Length = -1.0 }},
		{"tiny length", func(o *MeshGuitarOptions) { o.Length = 0.1 }},
		{"huge length", func(o *MeshGuitarOptions) { o.Length = 5.0 }},
		{"nan length", func(o *MeshGuitarOptions) { o.Length = math.NaN() }},
		{"inf length", func(o *MeshGuitarOptions) { o.Length = math.Inf(1) }},
		{"tiny body width", func(o *MeshGuitarOptions) { o.BodyWidth = 0.05 }},
		{"huge body width", func(o *MeshGuitarOptions) { o.BodyWidth = 2.0 }},
		{"tiny body depth", func(o *MeshGuitarOptions) { o.BodyDepth = 0.005 }},
		{"huge body depth", func(o *MeshGuitarOptions) { o.BodyDepth = 1.0 }},
		{"low strings", func(o *MeshGuitarOptions) { o.Strings = 3 }},
		{"high strings", func(o *MeshGuitarOptions) { o.Strings = 13 }},
		{"low frets", func(o *MeshGuitarOptions) { o.Frets = 7 }},
		{"high frets", func(o *MeshGuitarOptions) { o.Frets = 29 }},
		{"low segments", func(o *MeshGuitarOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshGuitarOptions) { o.Segments = 65 }},
		{"bad body color", func(o *MeshGuitarOptions) { o.BodyColor = "red" }},
		{"bad guard color", func(o *MeshGuitarOptions) { o.GuardColor = "#12345" }},
		{"bad neck color", func(o *MeshGuitarOptions) { o.NeckColor = "#gggggg" }},
		{"bad chrome color", func(o *MeshGuitarOptions) { o.ChromeColor = "silver" }},
		{"bad string color", func(o *MeshGuitarOptions) { o.StringColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshGuitarOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshGuitar(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshGuitarGLB("   ", DefaultMeshGuitarOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
