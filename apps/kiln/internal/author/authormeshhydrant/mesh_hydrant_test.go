package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshHydrantAllStyles(t *testing.T) {
	styles := []string{"american", "european", "industrial", "bollard", "vintage"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshHydrantOptions()
			opts.Style = style
			built, rep, err := BuildMeshHydrant(opts)
			if err != nil {
				t.Fatalf("BuildMeshHydrant(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("got style %q, want %q", rep.Style, style)
			}
			if rep.Submeshes != 2 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 2 {
				t.Fatalf("expected 2 submeshes for %s, got %d", style, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if math.Abs(rep.BoundsMax[1]-opts.Height) > 1e-3 {
				t.Fatalf("%s height mismatch: boundsMax.Y=%v, want %v", style, rep.BoundsMax[1], opts.Height)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						style, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", style, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", style, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", style, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", style, pi, i, uv)
					}
				}
			}
		})
	}
}

func TestMeshHydrantBoltsAndHeightOptions(t *testing.T) {
	withBolts := DefaultMeshHydrantOptions()
	withBolts.Style = "american"
	withBolts.Bolts = true
	_, repWith, err := BuildMeshHydrant(withBolts)
	if err != nil {
		t.Fatalf("with bolts: %v", err)
	}

	noBolts := withBolts
	noBolts.Bolts = false
	_, repNo, err := BuildMeshHydrant(noBolts)
	if err != nil {
		t.Fatalf("without bolts: %v", err)
	}
	if repWith.Vertices <= repNo.Vertices || repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected bolts to add geometry: with=(%d,%d) without=(%d,%d)",
			repWith.Vertices, repWith.Triangles, repNo.Vertices, repNo.Triangles)
	}

	tall := DefaultMeshHydrantOptions()
	tall.Style = "european"
	tall.Height = 1.25
	tall.Segments = 32
	_, repTall, err := BuildMeshHydrant(tall)
	if err != nil {
		t.Fatalf("tall european: %v", err)
	}
	if math.Abs(repTall.BoundsMin[1]) > 1e-4 || math.Abs(repTall.BoundsMax[1]-1.25) > 1e-3 {
		t.Fatalf("tall bounds mismatch: min=%v max=%v", repTall.BoundsMin, repTall.BoundsMax)
	}

	coarse := tall
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshHydrant(coarse)
	if err != nil {
		t.Fatalf("coarse european: %v", err)
	}
	if repTall.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg32=%d seg10=%d",
			repTall.Triangles, repCoarse.Triangles)
	}
}

func TestMeshHydrantDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "hydrant_a.glb")
	outB := filepath.Join(dir, "hydrant_b.glb")
	outC := filepath.Join(dir, "hydrant_c.glb")

	opts := DefaultMeshHydrantOptions()
	opts.Style = "industrial"
	opts.BodyColor = "#d8a81c"
	opts.CapColor = "#c42820"
	opts.Seed = 42

	repA, err := WriteMeshHydrantGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHydrantGLB A: %v", err)
	}
	repB, err := WriteMeshHydrantGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHydrantGLB B: %v", err)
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
	if _, err := WriteMeshHydrantGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshHydrantGLB C: %v", err)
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
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestMeshHydrantValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshHydrantOptions)
	}{
		{"bad style", func(o *MeshHydrantOptions) { o.Style = "fountain" }},
		{"zero height", func(o *MeshHydrantOptions) { o.Height = 0 }},
		{"neg height", func(o *MeshHydrantOptions) { o.Height = -0.5 }},
		{"nan height", func(o *MeshHydrantOptions) { o.Height = math.NaN() }},
		{"inf height", func(o *MeshHydrantOptions) { o.Height = math.Inf(1) }},
		{"low segments", func(o *MeshHydrantOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshHydrantOptions) { o.Segments = 65 }},
		{"bad body color", func(o *MeshHydrantOptions) { o.BodyColor = "red" }},
		{"bad cap color", func(o *MeshHydrantOptions) { o.CapColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHydrantOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshHydrant(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshHydrantGLB("   ", DefaultMeshHydrantOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
