package authormeshglobe

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildFortressAllPresets(t *testing.T) {
	presets := []string{"starfort", "seafort", "stockade", "stronghold", "scifi"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshFortressOptions()
			opts.Preset = preset
			built, rep, err := BuildFortress(opts)
			if err != nil {
				t.Fatalf("BuildFortress(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 4 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 4 {
				t.Fatalf("expected 4 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= opts.WallHeight*0.8 {
				t.Fatalf("%s too short: boundsMax.Y=%v, wallHeight=%v", preset, rep.BoundsMax[1], opts.WallHeight)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d is empty", preset, pi)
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

func TestBuildFortressOptionsAffectGeometry(t *testing.T) {
	withTowers := DefaultMeshFortressOptions()
	withTowers.Preset = "starfort"
	withTowers.Towers = true
	_, repWith, err := BuildFortress(withTowers)
	if err != nil {
		t.Fatalf("with towers: %v", err)
	}

	noTowers := withTowers
	noTowers.Towers = false
	_, repNo, err := BuildFortress(noTowers)
	if err != nil {
		t.Fatalf("without towers: %v", err)
	}
	if repWith.Vertices <= repNo.Vertices || repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected towers to add geometry: with=(%d,%d) without=(%d,%d)",
			repWith.Vertices, repWith.Triangles, repNo.Vertices, repNo.Triangles)
	}

	moreBastions := withTowers
	moreBastions.BastionCount = 8
	_, repMore, err := BuildFortress(moreBastions)
	if err != nil {
		t.Fatalf("more bastions: %v", err)
	}
	if repMore.Triangles <= repWith.Triangles {
		t.Fatalf("expected more bastions to yield more triangles: b8=%d b5=%d",
			repMore.Triangles, repWith.Triangles)
	}

	fineSea := DefaultMeshFortressOptions()
	fineSea.Preset = "seafort"
	fineSea.Segments = 32
	_, repFine, err := BuildFortress(fineSea)
	if err != nil {
		t.Fatalf("fine seafort: %v", err)
	}
	coarseSea := fineSea
	coarseSea.Segments = 8
	_, repCoarse, err := BuildFortress(coarseSea)
	if err != nil {
		t.Fatalf("coarse seafort: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg8=%d",
			repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildFortressDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "fort_a.glb")
	outB := filepath.Join(dir, "fort_b.glb")
	outC := filepath.Join(dir, "fort_c.glb")

	opts := DefaultMeshFortressOptions()
	opts.Preset = "scifi"
	opts.BastionCount = 6
	opts.WallColor = "#3c4552"
	opts.AccentColor = "#00f0ff"
	opts.Seed = 42

	repA, err := WriteFortressGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteFortressGLB A: %v", err)
	}
	repB, err := WriteFortressGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteFortressGLB B: %v", err)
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
	if _, err := WriteFortressGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteFortressGLB C: %v", err)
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
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildFortressValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshFortressOptions)
	}{
		{"bad preset", func(o *MeshFortressOptions) { o.Preset = "castle" }},
		{"zero radius", func(o *MeshFortressOptions) { o.Radius = 0 }},
		{"neg radius", func(o *MeshFortressOptions) { o.Radius = -10 }},
		{"nan radius", func(o *MeshFortressOptions) { o.Radius = math.NaN() }},
		{"zero wall height", func(o *MeshFortressOptions) { o.WallHeight = 0 }},
		{"inf wall height", func(o *MeshFortressOptions) { o.WallHeight = math.Inf(1) }},
		{"low bastions", func(o *MeshFortressOptions) { o.BastionCount = 2 }},
		{"high bastions", func(o *MeshFortressOptions) { o.BastionCount = 13 }},
		{"zero bastion depth", func(o *MeshFortressOptions) { o.BastionDepth = 0 }},
		{"low segments", func(o *MeshFortressOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshFortressOptions) { o.Segments = 65 }},
		{"bad wall color", func(o *MeshFortressOptions) { o.WallColor = "stone" }},
		{"bad trim color", func(o *MeshFortressOptions) { o.TrimColor = "#12345" }},
		{"bad roof color", func(o *MeshFortressOptions) { o.RoofColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshFortressOptions) { o.AccentColor = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshFortressOptions()
			tc.mod(&opts)
			if _, _, err := BuildFortress(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteFortressGLB("   ", DefaultMeshFortressOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
