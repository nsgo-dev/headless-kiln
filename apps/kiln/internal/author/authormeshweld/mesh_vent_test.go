package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshVentAllStyles(t *testing.T) {
	styles := []string{"duct", "rooftop", "acunit", "louver", "turbine"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshVentOptions()
			opts.Style = style

			built, rep, err := BuildMeshVent(opts)
			if err != nil {
				t.Fatalf("BuildMeshVent(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style = %q, want %q", rep.Style, style)
			}
			if rep.Width <= 0 || rep.Height <= 0 || rep.Length <= 0 {
				t.Fatalf("%s: expected resolved positive dimensions, got %+v", style, rep)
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
				for vi, uv := range part.Mesh.UVs {
					if !mvntIsFinite(float64(uv.X)) || !mvntIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d vert %d: non-finite UV (%v)", style, pi, vi, uv)
					}
				}
				for ii, idx := range part.Mesh.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("%s part %d index %d out of range (%d >= %d)", style, pi, ii, idx, nVerts)
					}
				}
			}
			for _, want := range []string{"body", "trim", "hardware"} {
				if !matNames[want] {
					t.Fatalf("%s: missing expected material %q (got %v)", style, want, matNames)
				}
			}

			outPath := filepath.Join(dir, style+".glb")
			wRep, err := WriteMeshVentGLB(outPath, opts)
			if err != nil {
				t.Fatalf("WriteMeshVentGLB(%s): %v", style, err)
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

func TestMeshVentDuctGrilleToggle(t *testing.T) {
	withOpts := DefaultMeshVentOptions()
	withOpts.Style = "duct"
	withOpts.Grille = true
	_, repWith, err := BuildMeshVent(withOpts)
	if err != nil {
		t.Fatalf("duct with grille: %v", err)
	}

	withoutOpts := DefaultMeshVentOptions()
	withoutOpts.Style = "duct"
	withoutOpts.Grille = false
	builtWithout, repWithout, err := BuildMeshVent(withoutOpts)
	if err != nil {
		t.Fatalf("duct without grille: %v", err)
	}

	if repWith.Submeshes != 3 || !repWith.Grille {
		t.Fatalf("expected 3 submeshes with grille, got %+v", repWith)
	}
	if repWithout.Submeshes != 2 || repWithout.Grille {
		t.Fatalf("expected 2 submeshes without grille, got %+v", repWithout)
	}
	if repWithout.Triangles >= repWith.Triangles {
		t.Fatalf("omitting grille should reduce triangles: without=%d with=%d", repWithout.Triangles, repWith.Triangles)
	}
	if repWithout.BoundsMin[1] != 0 {
		t.Fatalf("duct without grille not grounded: BoundsMin[1]=%g", repWithout.BoundsMin[1])
	}
	for _, p := range builtWithout.Drawables[0].Parts {
		if p.Material.Name == "trim" {
			t.Fatalf("unexpected trim submesh on duct when Grille=false")
		}
	}
}

func TestMeshVentFanAngleRotatesImpeller(t *testing.T) {
	for _, style := range []string{"rooftop", "acunit", "turbine"} {
		t.Run(style, func(t *testing.T) {
			o0 := DefaultMeshVentOptions()
			o0.Style = style
			o0.FanAngle = 0
			b0, r0, err := BuildMeshVent(o0)
			if err != nil {
				t.Fatalf("%s angle 0: %v", style, err)
			}

			o1 := DefaultMeshVentOptions()
			o1.Style = style
			o1.FanAngle = 37.5
			b1, r1, err := BuildMeshVent(o1)
			if err != nil {
				t.Fatalf("%s angle 37.5: %v", style, err)
			}

			if r0.Vertices != r1.Vertices || r0.Triangles != r1.Triangles {
				t.Fatalf("%s: fan rotation changed topology: %+v vs %+v", style, r0, r1)
			}
			if r1.BoundsMin[1] != 0 {
				t.Fatalf("%s: rotated fan not grounded: BoundsMin[1]=%g", style, r1.BoundsMin[1])
			}

			// Verify trim submesh (which holds fan blades) actually moved vertices.
			var p0, p1 []float32
			for _, part := range b0.Drawables[0].Parts {
				if part.Material.Name == "trim" {
					for _, v := range part.Mesh.Positions {
						p0 = append(p0, v.X, v.Y, v.Z)
					}
				}
			}
			for _, part := range b1.Drawables[0].Parts {
				if part.Material.Name == "trim" {
					for _, v := range part.Mesh.Positions {
						p1 = append(p1, v.X, v.Y, v.Z)
					}
				}
			}
			if len(p0) == 0 || len(p0) != len(p1) {
				t.Fatalf("%s: unexpected trim vertex counts %d vs %d", style, len(p0), len(p1))
			}
			maxDiff := 0.0
			for i := range p0 {
				d := math.Abs(float64(p0[i] - p1[i]))
				if d > maxDiff {
					maxDiff = d
				}
			}
			if maxDiff < 1e-3 {
				t.Fatalf("%s: expected fan-angle=37.5 to rotate impeller vertices, maxDiff=%g", style, maxDiff)
			}
		})
	}
}

func TestMeshVentCustomDimensions(t *testing.T) {
	opts := DefaultMeshVentOptions()
	opts.Style = "duct"
	opts.Width = 1.4
	opts.Height = 1.1
	opts.Length = 3.0

	_, rep, err := BuildMeshVent(opts)
	if err != nil {
		t.Fatalf("custom dims: %v", err)
	}
	if rep.Width != 1.4 || rep.Height != 1.1 || rep.Length != 3.0 {
		t.Fatalf("unexpected resolved dims: %+v", rep)
	}
	if rep.BoundsMax[2]-rep.BoundsMin[2] < 3.0 {
		t.Fatalf("expected duct Z extent >= 3.0, got [%g, %g]", rep.BoundsMin[2], rep.BoundsMax[2])
	}
}

func TestMeshVentDeterminism(t *testing.T) {
	dir := t.TempDir()
	opts := DefaultMeshVentOptions()
	opts.Style = "turbine"
	opts.FanAngle = 22.5

	p1 := filepath.Join(dir, "v1.glb")
	p2 := filepath.Join(dir, "v2.glb")
	if _, err := WriteMeshVentGLB(p1, opts); err != nil {
		t.Fatalf("write 1: %v", err)
	}
	if _, err := WriteMeshVentGLB(p2, opts); err != nil {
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
		t.Fatalf("gen mesh vent GLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestMeshVentInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshVentOptions)
	}{
		{"bad style", func(o *MeshVentOptions) { o.Style = "chimney" }},
		{"neg width", func(o *MeshVentOptions) { o.Width = -0.5 }},
		{"neg height", func(o *MeshVentOptions) { o.Height = -1 }},
		{"neg length", func(o *MeshVentOptions) { o.Length = -0.1 }},
		{"inf width", func(o *MeshVentOptions) { o.Width = math.Inf(1) }},
		{"nan height", func(o *MeshVentOptions) { o.Height = math.NaN() }},
		{"inf length", func(o *MeshVentOptions) { o.Length = math.Inf(-1) }},
		{"nan fan angle", func(o *MeshVentOptions) { o.FanAngle = math.NaN() }},
		{"inf fan angle", func(o *MeshVentOptions) { o.FanAngle = math.Inf(1) }},
		{"bad body color", func(o *MeshVentOptions) { o.BodyColor = "steel" }},
		{"bad trim color", func(o *MeshVentOptions) { o.TrimColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshVentOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshVent(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshVentGLB("", DefaultMeshVentOptions()); err == nil {
		t.Fatalf("expected error for empty output path, got nil")
	}
}
