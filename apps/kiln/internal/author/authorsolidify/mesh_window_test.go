package authorsolidify

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshWindowAllStyles(t *testing.T) {
	styles := []string{"casement", "arched", "shuttered", "industrial", "porthole"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshWindowOptions()
			opts.Style = style

			built, rep, err := BuildMeshWindow(opts)
			if err != nil {
				t.Fatalf("BuildMeshWindow(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes != 3 {
				t.Fatalf("unexpected counts for %s: %+v", style, rep)
			}
			if rep.BoundsMin[1] != 0 {
				t.Fatalf("%s: expected grounded BoundsMin[1]==0, got %g", style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0 {
				t.Fatalf("%s: expected BoundsMax[1] > 0, got %g", style, rep.BoundsMax[1])
			}

			// Verify unit normals and valid indices on every submesh.
			matNames := make(map[string]bool)
			for pi, part := range built.Drawables[0].Parts {
				matNames[part.Material.Name] = true
				nVerts := len(part.Mesh.Positions)
				if len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
					t.Fatalf("%s part %d: attribute length mismatch", style, pi)
				}
				for vi, n := range part.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-4 {
						t.Fatalf("%s part %d vert %d: normal not unit length (%g)", style, pi, vi, l)
					}
				}
				for ii, idx := range part.Mesh.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("%s part %d index %d out of range (%d >= %d)", style, pi, ii, idx, nVerts)
					}
				}
				if part.Material.Name == "glass" {
					if part.Material.AlphaMode != render3d.AlphaBlend {
						t.Fatalf("%s: glass alpha mode = %v, want AlphaBlend", style, part.Material.AlphaMode)
					}
					if math.Abs(float64(part.Material.Roughness)-0.08) > 1e-5 {
						t.Fatalf("%s: glass roughness = %g, want 0.08", style, part.Material.Roughness)
					}
					if math.Abs(float64(part.Material.BaseColor.W)-0.35) > 1e-5 {
						t.Fatalf("%s: glass alpha = %g, want 0.35", style, part.Material.BaseColor.W)
					}
				}
			}
			for _, want := range []string{"frame", "sill", "glass"} {
				if !matNames[want] {
					t.Fatalf("%s: missing expected material %q (got %v)", style, want, matNames)
				}
			}

			// GLB round-trip check.
			outPath := filepath.Join(dir, style+".glb")
			wRep, err := WriteMeshWindowGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshWindowGLB(%s): %v", style, err)
			}
			if wRep.Output != outPath || wRep.Triangles != rep.Triangles || wRep.Submeshes != rep.Submeshes {
				t.Fatalf("%s: write report mismatch: %+v vs %+v", style, wRep, rep)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != 3 {
				t.Fatalf("%s: glTF materials = %d, want 3", style, len(g.Materials))
			}
		})
	}
}

func TestMeshWindowGlassToggle(t *testing.T) {
	withOpts := DefaultMeshWindowOptions()
	withOpts.IncludeGlass = true
	builtWith, repWith, err := BuildMeshWindow(withOpts)
	if err != nil {
		t.Fatalf("with glass: %v", err)
	}
	hasGlass := false
	for _, p := range builtWith.Drawables[0].Parts {
		if p.Material.Name == "glass" {
			hasGlass = true
		}
	}
	if !hasGlass || !repWith.IncludeGlass || repWith.Submeshes != 3 {
		t.Fatalf("expected glass submesh when IncludeGlass=true, rep=%+v", repWith)
	}

	withoutOpts := DefaultMeshWindowOptions()
	withoutOpts.IncludeGlass = false
	builtWithout, repWithout, err := BuildMeshWindow(withoutOpts)
	if err != nil {
		t.Fatalf("without glass: %v", err)
	}
	for _, p := range builtWithout.Drawables[0].Parts {
		if p.Material.Name == "glass" {
			t.Fatalf("unexpected glass submesh when IncludeGlass=false")
		}
	}
	if repWithout.IncludeGlass || repWithout.Submeshes != 2 {
		t.Fatalf("expected 2 submeshes without glass, rep=%+v", repWithout)
	}
	if repWithout.Triangles >= repWith.Triangles {
		t.Fatalf("omitting glass should reduce triangles: without=%d with=%d", repWithout.Triangles, repWith.Triangles)
	}
}

func TestMeshWindowPanesIncreaseTriangles(t *testing.T) {
	for _, style := range []string{"casement", "arched", "shuttered", "industrial", "porthole"} {
		o1 := DefaultMeshWindowOptions()
		o1.Style = style
		o1.PanesX = 1
		o1.PanesY = 1
		_, rep1, err := BuildMeshWindow(o1)
		if err != nil {
			t.Fatalf("%s 1x1: %v", style, err)
		}

		o3 := DefaultMeshWindowOptions()
		o3.Style = style
		o3.PanesX = 3
		o3.PanesY = 3
		_, rep3, err := BuildMeshWindow(o3)
		if err != nil {
			t.Fatalf("%s 3x3: %v", style, err)
		}

		if rep3.Triangles <= rep1.Triangles {
			t.Fatalf("%s: expected 3x3 tris (%d) > 1x1 tris (%d)", style, rep3.Triangles, rep1.Triangles)
		}
	}
}

func TestMeshWindowDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshWindowOptions()
	opts.Style = "shuttered"
	opts.PanesX = 3
	opts.PanesY = 2

	p1 := filepath.Join(dir, "w1.glb")
	p2 := filepath.Join(dir, "w2.glb")
	if _, err := WriteMeshWindowGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshWindowGLB(p2, opts); err != nil {
		t.Fatalf("write 2: %v", err)
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read 1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read 2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("gen mesh window GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshWindowInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshWindowOptions)
	}{
		{"bad style", func(o *MeshWindowOptions) { o.Style = "bay" }},
		{"zero width", func(o *MeshWindowOptions) { o.Width = 0 }},
		{"neg height", func(o *MeshWindowOptions) { o.Height = -1 }},
		{"inf depth", func(o *MeshWindowOptions) { o.Depth = math.Inf(1) }},
		{"nan width", func(o *MeshWindowOptions) { o.Width = math.NaN() }},
		{"panes-x low", func(o *MeshWindowOptions) { o.PanesX = 0 }},
		{"panes-x high", func(o *MeshWindowOptions) { o.PanesX = 9 }},
		{"panes-y low", func(o *MeshWindowOptions) { o.PanesY = 0 }},
		{"panes-y high", func(o *MeshWindowOptions) { o.PanesY = 9 }},
		{"bad frame color", func(o *MeshWindowOptions) { o.FrameColor = "wood" }},
		{"bad glass color", func(o *MeshWindowOptions) { o.GlassColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWindowOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshWindow(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshWindowGLB("", DefaultMeshWindowOptions()); err == nil {
		t.Fatalf("expected error for empty output path, got nil")
	}
}
