package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildPolicestationAllPresets(t *testing.T) {
	presets := []string{"precinct", "modern", "koban", "sheriff", "cyberpunk"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPolicestationOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshPolicestation(opts)
			if err != nil {
				t.Fatalf("BuildMeshPolicestation(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("expected 6 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.Height {
				t.Fatalf("%s boundsMax.Y=%v should exceed main building height=%v (antenna/beacon)", preset, rep.BoundsMax[1], rep.Height)
			}

			emissiveParts := 0
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d invalid triangle index count %d", preset, pi, len(m.Indices))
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
				em := part.Material.Emissive
				if em.X > 0 || em.Y > 0 || em.Z > 0 {
					emissiveParts++
				}
			}
			if emissiveParts < 2 {
				t.Fatalf("%s expected at least 2 emissive material groups (blue globe/sign + light beacon), got %d", preset, emissiveParts)
			}
		})
	}
}

func TestBuildPolicestationParameters(t *testing.T) {
	withBollards := DefaultMeshPolicestationOptions()
	withBollards.Preset = "precinct"
	withBollards.Bollards = 8
	_, repWith, err := BuildMeshPolicestation(withBollards)
	if err != nil {
		t.Fatalf("with bollards: %v", err)
	}

	noBollards := withBollards
	noBollards.Bollards = 0
	_, repNo, err := BuildMeshPolicestation(noBollards)
	if err != nil {
		t.Fatalf("without bollards: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected bollards to add geometry: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	fine := DefaultMeshPolicestationOptions()
	fine.Preset = "koban"
	fine.Segments = 32
	_, repFine, err := BuildMeshPolicestation(fine)
	if err != nil {
		t.Fatalf("fine koban: %v", err)
	}

	coarse := fine
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshPolicestation(coarse)
	if err != nil {
		t.Fatalf("coarse koban: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}

	tall := DefaultMeshPolicestationOptions()
	tall.Preset = "modern"
	tall.Width = 26.0
	tall.Depth = 16.0
	tall.Height = 20.0
	tall.Stories = 6
	tall.AntennaHeight = 8.5
	_, repTall, err := BuildMeshPolicestation(tall)
	if err != nil {
		t.Fatalf("custom modern: %v", err)
	}
	if repTall.Width != 26.0 || repTall.Depth != 16.0 || repTall.Height != 20.0 || repTall.Stories != 6 || repTall.AntennaHeight != 8.5 {
		t.Fatalf("unexpected custom report: %+v", repTall)
	}
	if repTall.BoundsMax[1] < 28.0 {
		t.Fatalf("expected tall boundsMax.Y >= 28.0, got %v", repTall.BoundsMax[1])
	}
}

func TestBuildPolicestationDeterminismAndGLB(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "station_a.glb")
	outB := filepath.Join(dir, "station_b.glb")
	outC := filepath.Join(dir, "station_c.glb")

	opts := DefaultMeshPolicestationOptions()
	opts.Preset = "cyberpunk"
	opts.WallColor = "#343940"
	opts.TrimColor = "#1f242c"
	opts.GlassColor = "#183044"
	opts.BlueColor = "#00d4ff"
	opts.LightColor = "#ff2244"
	opts.Seed = 42

	repA, err := WriteMeshPolicestationGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPolicestationGLB A: %v", err)
	}
	repB, err := WriteMeshPolicestationGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPolicestationGLB B: %v", err)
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
	optsDiff.Seed = 1337
	if _, err := WriteMeshPolicestationGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshPolicestationGLB C: %v", err)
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

func TestBuildPolicestationValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPolicestationOptions)
	}{
		{"bad preset", func(o *MeshPolicestationOptions) { o.Preset = "firehouse" }},
		{"neg width", func(o *MeshPolicestationOptions) { o.Width = -1 }},
		{"nan width", func(o *MeshPolicestationOptions) { o.Width = math.NaN() }},
		{"neg depth", func(o *MeshPolicestationOptions) { o.Depth = -1 }},
		{"inf height", func(o *MeshPolicestationOptions) { o.Height = math.Inf(1) }},
		{"neg stories", func(o *MeshPolicestationOptions) { o.Stories = -1 }},
		{"too many stories", func(o *MeshPolicestationOptions) { o.Stories = 13 }},
		{"neg antenna", func(o *MeshPolicestationOptions) { o.AntennaHeight = -0.5 }},
		{"neg bollards", func(o *MeshPolicestationOptions) { o.Bollards = -1 }},
		{"too many bollards", func(o *MeshPolicestationOptions) { o.Bollards = 25 }},
		{"low segments", func(o *MeshPolicestationOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshPolicestationOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshPolicestationOptions) { o.WallColor = "brick" }},
		{"bad trim color", func(o *MeshPolicestationOptions) { o.TrimColor = "#12345" }},
		{"bad glass color", func(o *MeshPolicestationOptions) { o.GlassColor = "#gggggg" }},
		{"bad blue color", func(o *MeshPolicestationOptions) { o.BlueColor = "0000ff" }},
		{"bad light color", func(o *MeshPolicestationOptions) { o.LightColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPolicestationOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPolicestation(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPolicestationGLB("   ", DefaultMeshPolicestationOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
