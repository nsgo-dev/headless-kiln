package authormeshpotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildPostofficeAllPresets(t *testing.T) {
	presets := []string{"classical", "village", "frontier", "british", "modern"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshPostofficeOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshPostoffice(opts)
			if err != nil {
				t.Fatalf("BuildMeshPostoffice(%s): %v", preset, err)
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
			if rep.BoundsMax[1] < rep.Height*0.95 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, expected >= %v", preset, rep.BoundsMax[1], rep.Height*0.95)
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

func TestBuildPostofficeParametersAffectGeometry(t *testing.T) {
	base := DefaultMeshPostofficeOptions()
	base.Preset = "classical"
	base.Flagpole = true
	base.Mailboxes = 2
	base.Columns = 4
	base.Steps = 4
	_, repBase, err := BuildMeshPostoffice(base)
	if err != nil {
		t.Fatalf("base classical: %v", err)
	}

	noFlag := base
	noFlag.Flagpole = false
	_, repNoFlag, err := BuildMeshPostoffice(noFlag)
	if err != nil {
		t.Fatalf("no flagpole: %v", err)
	}
	if repBase.Triangles <= repNoFlag.Triangles {
		t.Fatalf("expected flagpole to add triangles: with=%d without=%d", repBase.Triangles, repNoFlag.Triangles)
	}

	noMail := base
	noMail.Mailboxes = 0
	_, repNoMail, err := BuildMeshPostoffice(noMail)
	if err != nil {
		t.Fatalf("no mailboxes: %v", err)
	}
	if repBase.Triangles <= repNoMail.Triangles {
		t.Fatalf("expected mailboxes to add triangles: with=%d without=%d", repBase.Triangles, repNoMail.Triangles)
	}

	moreCols := base
	moreCols.Columns = 6
	moreCols.Steps = 6
	_, repMore, err := BuildMeshPostoffice(moreCols)
	if err != nil {
		t.Fatalf("more columns/steps: %v", err)
	}
	if repMore.Triangles <= repBase.Triangles {
		t.Fatalf("expected more columns/steps to add triangles: more=%d base=%d", repMore.Triangles, repBase.Triangles)
	}

	customSize := DefaultMeshPostofficeOptions()
	customSize.Preset = "modern"
	customSize.Width = 18.0
	customSize.Depth = 12.0
	customSize.Height = 6.5
	_, repCustom, err := BuildMeshPostoffice(customSize)
	if err != nil {
		t.Fatalf("custom size: %v", err)
	}
	if repCustom.Width != 18.0 || repCustom.Depth != 12.0 || repCustom.Height != 6.5 {
		t.Fatalf("unexpected resolved dimensions: %+v", repCustom)
	}
}

func TestBuildPostofficeDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "postoffice_a.glb")
	outB := filepath.Join(dir, "postoffice_b.glb")
	outC := filepath.Join(dir, "postoffice_c.glb")

	opts := DefaultMeshPostofficeOptions()
	opts.Preset = "british"
	opts.WallColor = "#923d33"
	opts.RoofColor = "#2f353d"
	opts.TrimColor = "#dfd4be"
	opts.AccentColor = "#c41e25"
	opts.GlassColor = "#fae0a2"
	opts.Seed = 42

	repA, err := WriteMeshPostofficeGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshPostofficeGLB A: %v", err)
	}
	repB, err := WriteMeshPostofficeGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshPostofficeGLB B: %v", err)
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
	if _, err := WriteMeshPostofficeGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshPostofficeGLB C: %v", err)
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

func TestBuildPostofficeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshPostofficeOptions)
	}{
		{"bad preset", func(o *MeshPostofficeOptions) { o.Preset = "castle" }},
		{"neg width", func(o *MeshPostofficeOptions) { o.Width = -1 }},
		{"nan depth", func(o *MeshPostofficeOptions) { o.Depth = math.NaN() }},
		{"inf height", func(o *MeshPostofficeOptions) { o.Height = math.Inf(1) }},
		{"low columns", func(o *MeshPostofficeOptions) { o.Columns = 1 }},
		{"high columns", func(o *MeshPostofficeOptions) { o.Columns = 9 }},
		{"neg steps", func(o *MeshPostofficeOptions) { o.Steps = -1 }},
		{"high steps", func(o *MeshPostofficeOptions) { o.Steps = 9 }},
		{"neg mailboxes", func(o *MeshPostofficeOptions) { o.Mailboxes = -1 }},
		{"high mailboxes", func(o *MeshPostofficeOptions) { o.Mailboxes = 5 }},
		{"low segments", func(o *MeshPostofficeOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshPostofficeOptions) { o.Segments = 49 }},
		{"bad wall color", func(o *MeshPostofficeOptions) { o.WallColor = "brick" }},
		{"bad roof color", func(o *MeshPostofficeOptions) { o.RoofColor = "#123" }},
		{"bad trim color", func(o *MeshPostofficeOptions) { o.TrimColor = "#zzzzzz" }},
		{"bad accent color", func(o *MeshPostofficeOptions) { o.AccentColor = "blue" }},
		{"bad glass color", func(o *MeshPostofficeOptions) { o.GlassColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshPostofficeOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshPostoffice(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshPostofficeGLB("   ", DefaultMeshPostofficeOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
