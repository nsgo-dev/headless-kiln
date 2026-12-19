package authormeshuvcopy

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildTheaterAllPresets(t *testing.T) {
	presets := []string{"opera", "globe", "proscenium", "broadway", "concert"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshTheaterOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshTheater(opts)
			if err != nil {
				t.Fatalf("BuildMeshTheater(%s): %v", preset, err)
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
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 0.35 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want ~%v", preset, rep.BoundsMax[1], opts.Height)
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

func TestBuildTheaterParameterEffects(t *testing.T) {
	base := DefaultMeshTheaterOptions()
	base.Preset = "proscenium"
	base.Tiers = 2
	base.Columns = 4
	base.Segments = 12
	_, repLow, err := BuildMeshTheater(base)
	if err != nil {
		t.Fatalf("low detail proscenium: %v", err)
	}

	high := base
	high.Tiers = 5
	high.Columns = 10
	high.Segments = 32
	_, repHigh, err := BuildMeshTheater(high)
	if err != nil {
		t.Fatalf("high detail proscenium: %v", err)
	}
	if repHigh.Triangles <= repLow.Triangles {
		t.Fatalf("expected more tiers/columns/segments to increase triangles: high=%d low=%d",
			repHigh.Triangles, repLow.Triangles)
	}

	// Curtain opening should alter geometry deterministically without failing.
	closedOpts := base
	closedOpts.CurtainOpen = 0.0
	openOpts := base
	openOpts.CurtainOpen = 1.0
	builtClosed, _, err := BuildMeshTheater(closedOpts)
	if err != nil {
		t.Fatalf("curtain closed: %v", err)
	}
	builtOpen, _, err := BuildMeshTheater(openOpts)
	if err != nil {
		t.Fatalf("curtain open: %v", err)
	}
	// Velvet submesh is index 2; positions should differ when curtainOpen changes.
	pClosed := builtClosed.Drawables[0].Parts[2].Mesh.Positions
	pOpen := builtOpen.Drawables[0].Parts[2].Mesh.Positions
	differ := len(pClosed) != len(pOpen)
	if !differ {
		for i := range pClosed {
			if pClosed[i] != pOpen[i] {
				differ = true
				break
			}
		}
	}
	if !differ {
		t.Fatalf("expected curtainOpen=0 and curtainOpen=1 to produce distinct curtain geometry")
	}
}

func TestBuildTheaterDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "theater_a.glb")
	outB := filepath.Join(dir, "theater_b.glb")
	outC := filepath.Join(dir, "theater_c.glb")

	opts := DefaultMeshTheaterOptions()
	opts.Preset = "opera"
	opts.Length = 26.0
	opts.Width = 20.0
	opts.Height = 18.0
	opts.Seed = 42

	repA, err := WriteMeshTheaterGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshTheaterGLB A: %v", err)
	}
	repB, err := WriteMeshTheaterGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshTheaterGLB B: %v", err)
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
	if _, err := WriteMeshTheaterGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshTheaterGLB C: %v", err)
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

func TestBuildTheaterValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshTheaterOptions)
	}{
		{"bad preset", func(o *MeshTheaterOptions) { o.Preset = "amphitheater" }},
		{"zero length", func(o *MeshTheaterOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshTheaterOptions) { o.Width = -4 }},
		{"nan height", func(o *MeshTheaterOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshTheaterOptions) { o.Height = math.Inf(1) }},
		{"low tiers", func(o *MeshTheaterOptions) { o.Tiers = 0 }},
		{"high tiers", func(o *MeshTheaterOptions) { o.Tiers = 7 }},
		{"low columns", func(o *MeshTheaterOptions) { o.Columns = 1 }},
		{"high columns", func(o *MeshTheaterOptions) { o.Columns = 17 }},
		{"neg curtain", func(o *MeshTheaterOptions) { o.CurtainOpen = -0.1 }},
		{"over curtain", func(o *MeshTheaterOptions) { o.CurtainOpen = 1.1 }},
		{"low segments", func(o *MeshTheaterOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshTheaterOptions) { o.Segments = 65 }},
		{"bad stone color", func(o *MeshTheaterOptions) { o.StoneColor = "cream" }},
		{"bad roof color", func(o *MeshTheaterOptions) { o.RoofColor = "#12345" }},
		{"bad curtain color", func(o *MeshTheaterOptions) { o.CurtainColor = "red" }},
		{"bad gold color", func(o *MeshTheaterOptions) { o.GoldColor = "#zzzzzz" }},
		{"bad light color", func(o *MeshTheaterOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshTheaterOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshTheater(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshTheaterGLB("   ", DefaultMeshTheaterOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
