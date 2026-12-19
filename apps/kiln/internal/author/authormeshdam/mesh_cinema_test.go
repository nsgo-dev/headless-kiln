package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildCinemaAllPresets(t *testing.T) {
	presets := []string{"artdeco", "drivein", "multiplex", "indie", "cyberpunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCinemaOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCinema(opts)
			if err != nil {
				t.Fatalf("BuildMeshCinema(%s): %v", preset, err)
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
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("%s boundsMax.Y=%v too low for height=%v", preset, rep.BoundsMax[1], opts.Height)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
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
				t.Fatalf("%s expected emissive neon material", preset)
			}
		})
	}
}

func TestBuildCinemaOptionsImpact(t *testing.T) {
	base := DefaultMeshCinemaOptions()
	base.Preset = "artdeco"
	_, repBase, err := BuildMeshCinema(base)
	if err != nil {
		t.Fatalf("base artdeco: %v", err)
	}

	noBlade := base
	noBlade.BladeHeight = 0
	_, repNoBlade, err := BuildMeshCinema(noBlade)
	if err != nil {
		t.Fatalf("no blade: %v", err)
	}
	if repNoBlade.Triangles >= repBase.Triangles || repNoBlade.BoundsMax[1] >= repBase.BoundsMax[1] {
		t.Fatalf("expected bladeHeight=0 to reduce tris/height: base=(%d,%.2f) noBlade=(%d,%.2f)",
			repBase.Triangles, repBase.BoundsMax[1], repNoBlade.Triangles, repNoBlade.BoundsMax[1])
	}

	noPosters := base
	noPosters.Posters = 0
	_, repNoPosters, err := BuildMeshCinema(noPosters)
	if err != nil {
		t.Fatalf("no posters: %v", err)
	}
	if repNoPosters.Triangles >= repBase.Triangles {
		t.Fatalf("expected posters=0 to reduce tris: base=%d noPosters=%d", repBase.Triangles, repNoPosters.Triangles)
	}

	deepMarquee := base
	deepMarquee.MarqueeDepth = 4.5
	_, repDeep, err := BuildMeshCinema(deepMarquee)
	if err != nil {
		t.Fatalf("deep marquee: %v", err)
	}
	if repDeep.BoundsMax[2] <= repBase.BoundsMax[2]+1.0 {
		t.Fatalf("expected larger marqueeDepth to extend +Z: base=%.2f deep=%.2f", repBase.BoundsMax[2], repDeep.BoundsMax[2])
	}

	fine := DefaultMeshCinemaOptions()
	fine.Preset = "multiplex"
	fine.Segments = 28
	_, repFine, err := BuildMeshCinema(fine)
	if err != nil {
		t.Fatalf("fine multiplex: %v", err)
	}
	coarse := fine
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshCinema(coarse)
	if err != nil {
		t.Fatalf("coarse multiplex: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg28=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildCinemaDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "cinema_a.glb")
	outB := filepath.Join(dir, "cinema_b.glb")
	outC := filepath.Join(dir, "cinema_c.glb")

	opts := DefaultMeshCinemaOptions()
	opts.Preset = "cyberpunk"
	opts.WallColor = "#1a1e28"
	opts.MarqueeColor = "#2c3446"
	opts.TrimColor = "#00f0ff"
	opts.GlassColor = "#102438"
	opts.NeonColor = "#ff22aa"
	opts.Seed = 42

	repA, err := WriteMeshCinemaGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCinemaGLB A: %v", err)
	}
	repB, err := WriteMeshCinemaGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCinemaGLB B: %v", err)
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
	if _, err := WriteMeshCinemaGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCinemaGLB C: %v", err)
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

func TestBuildCinemaValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCinemaOptions)
	}{
		{"bad preset", func(o *MeshCinemaOptions) { o.Preset = "opera" }},
		{"zero width", func(o *MeshCinemaOptions) { o.Width = 0 }},
		{"neg depth", func(o *MeshCinemaOptions) { o.Depth = -4 }},
		{"nan height", func(o *MeshCinemaOptions) { o.Height = math.NaN() }},
		{"inf marquee depth", func(o *MeshCinemaOptions) { o.MarqueeDepth = math.Inf(1) }},
		{"neg blade height", func(o *MeshCinemaOptions) { o.BladeHeight = -1 }},
		{"neg posters", func(o *MeshCinemaOptions) { o.Posters = -1 }},
		{"too many posters", func(o *MeshCinemaOptions) { o.Posters = 13 }},
		{"low segments", func(o *MeshCinemaOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshCinemaOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshCinemaOptions) { o.WallColor = "red" }},
		{"bad marquee color", func(o *MeshCinemaOptions) { o.MarqueeColor = "#12345" }},
		{"bad trim color", func(o *MeshCinemaOptions) { o.TrimColor = "zzzzzz" }},
		{"bad glass color", func(o *MeshCinemaOptions) { o.GlassColor = "#12345g" }},
		{"bad neon color", func(o *MeshCinemaOptions) { o.NeonColor = "nope" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCinemaOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCinema(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCinemaGLB("   ", DefaultMeshCinemaOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
