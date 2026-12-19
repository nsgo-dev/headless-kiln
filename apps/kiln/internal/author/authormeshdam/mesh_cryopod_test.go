package authormeshdam

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildCryopodAllPresets(t *testing.T) {
	presets := []string{"stasis", "hypersleep", "medtank", "specimen", "capsule"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshCryopodOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshCryopod(opts)
			if err != nil {
				t.Fatalf("BuildMeshCryopod(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMin[1]) > 1e-3 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if preset != "hypersleep" {
				if math.Abs(rep.BoundsMax[1]-opts.Height) > 5e-2 {
					t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
				}
			} else {
				spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
				if spanZ < opts.Length*0.85 {
					t.Fatalf("hypersleep Z span too short: got %v, want >= %v", spanZ, opts.Length*0.85)
				}
			}

			foundGlass := false
			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid index count %d", preset, pi, len(m.Indices))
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
				if part.Material.Name == "cryopod_glass" && part.Material.AlphaMode == render3d.AlphaBlend {
					foundGlass = true
				}
				if part.Material.Name == "cryopod_fluid" && part.Material.Emissive != (math3d.Vec3{}) {
					foundEmissive = true
				}
			}
			if !foundGlass {
				t.Fatalf("%s missing translucent cryopod_glass material", preset)
			}
			if !foundEmissive {
				t.Fatalf("%s missing emissive cryopod_fluid material", preset)
			}
		})
	}
}

func TestBuildCryopodLidOpenPipeCountAndSegments(t *testing.T) {
	// Hypersleep canopy opening should raise top Y bound.
	closedOpts := DefaultMeshCryopodOptions()
	closedOpts.Preset = "hypersleep"
	closedOpts.LidOpen = 0.0
	_, repClosed, err := BuildMeshCryopod(closedOpts)
	if err != nil {
		t.Fatalf("closed hypersleep: %v", err)
	}

	openOpts := closedOpts
	openOpts.LidOpen = 0.85
	_, repOpen, err := BuildMeshCryopod(openOpts)
	if err != nil {
		t.Fatalf("open hypersleep: %v", err)
	}
	if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.05 {
		t.Fatalf("expected open hypersleep canopy to raise BoundsMax.Y: closed=%v open=%v",
			repClosed.BoundsMax[1], repOpen.BoundsMax[1])
	}

	// PipeCount = 0 vs PipeCount = 6 should change triangle count.
	noPipes := DefaultMeshCryopodOptions()
	noPipes.Preset = "stasis"
	noPipes.PipeCount = 0
	_, repNoPipes, err := BuildMeshCryopod(noPipes)
	if err != nil {
		t.Fatalf("stasis 0 pipes: %v", err)
	}
	manyPipes := noPipes
	manyPipes.PipeCount = 6
	_, repManyPipes, err := BuildMeshCryopod(manyPipes)
	if err != nil {
		t.Fatalf("stasis 6 pipes: %v", err)
	}
	if repManyPipes.Triangles <= repNoPipes.Triangles {
		t.Fatalf("expected more pipes to increase triangles: 0=%d 6=%d", repNoPipes.Triangles, repManyPipes.Triangles)
	}

	// Higher segments should increase triangle count.
	coarse := DefaultMeshCryopodOptions()
	coarse.Preset = "medtank"
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshCryopod(coarse)
	if err != nil {
		t.Fatalf("coarse medtank: %v", err)
	}
	fine := coarse
	fine.Segments = 36
	_, repFine, err := BuildMeshCryopod(fine)
	if err != nil {
		t.Fatalf("fine medtank: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg36=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildCryopodDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "cryo_a.glb")
	outB := filepath.Join(dir, "cryo_b.glb")
	outC := filepath.Join(dir, "cryo_c.glb")

	opts := DefaultMeshCryopodOptions()
	opts.Preset = "specimen"
	opts.ChassisColor = "#3c4650"
	opts.GlassColor = "#92e6d8"
	opts.FluidColor = "#38ff8c"
	opts.AccentColor = "#ffaa1d"
	opts.Seed = 42

	repA, err := WriteMeshCryopodGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshCryopodGLB A: %v", err)
	}
	repB, err := WriteMeshCryopodGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshCryopodGLB B: %v", err)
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
	if _, err := WriteMeshCryopodGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshCryopodGLB C: %v", err)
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

func TestBuildCryopodValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshCryopodOptions)
	}{
		{"bad preset", func(o *MeshCryopodOptions) { o.Preset = "coffin" }},
		{"zero radius", func(o *MeshCryopodOptions) { o.Radius = 0 }},
		{"neg height", func(o *MeshCryopodOptions) { o.Height = -1 }},
		{"nan length", func(o *MeshCryopodOptions) { o.Length = math.NaN() }},
		{"neg lidOpen", func(o *MeshCryopodOptions) { o.LidOpen = -0.1 }},
		{"high lidOpen", func(o *MeshCryopodOptions) { o.LidOpen = 1.2 }},
		{"neg pipeCount", func(o *MeshCryopodOptions) { o.PipeCount = -1 }},
		{"high pipeCount", func(o *MeshCryopodOptions) { o.PipeCount = 13 }},
		{"low segments", func(o *MeshCryopodOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshCryopodOptions) { o.Segments = 65 }},
		{"bad chassis color", func(o *MeshCryopodOptions) { o.ChassisColor = "steel" }},
		{"bad glass color", func(o *MeshCryopodOptions) { o.GlassColor = "#12345" }},
		{"bad fluid color", func(o *MeshCryopodOptions) { o.FluidColor = "cyan" }},
		{"bad accent color", func(o *MeshCryopodOptions) { o.AccentColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshCryopodOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshCryopod(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshCryopodGLB("   ", DefaultMeshCryopodOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
