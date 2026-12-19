package authormeshfiretruck

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDoghouseAllStylesGeometryAndNormals(t *testing.T) {
	styles := []struct {
		name     string
		wantMats []string
	}{
		{"classic", []string{"doghouse_wall", "doghouse_roof", "doghouse_trim", "doghouse_floor", "doghouse_bowl", "doghouse_food"}},
		{"cottage", []string{"doghouse_wall", "doghouse_roof", "doghouse_trim", "doghouse_floor", "doghouse_bowl", "doghouse_food", "doghouse_glass"}},
		{"coop", []string{"doghouse_wall", "doghouse_roof", "doghouse_trim", "doghouse_floor", "doghouse_bowl", "doghouse_food", "doghouse_metal"}},
		{"hutch", []string{"doghouse_wall", "doghouse_roof", "doghouse_trim", "doghouse_floor", "doghouse_bowl", "doghouse_food", "doghouse_metal"}},
		{"modern", []string{"doghouse_wall", "doghouse_roof", "doghouse_trim", "doghouse_floor", "doghouse_bowl", "doghouse_food", "doghouse_metal"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDoghouseOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshDoghouse(opts)
			if err != nil {
				t.Fatalf("BuildMeshDoghouse(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, rep.Style)
			}
			if !rep.Bowl {
				t.Fatalf("expected default bowl=true")
			}
			defW, defD, defH := MeshDoghouseStyleDefaults(tc.name)
			if rep.Width != defW || rep.Depth != defD || rep.Height != defH {
				t.Fatalf("expected default dims (%g,%g,%g), got (%g,%g,%g)", defW, defD, defH, rep.Width, rep.Depth, rep.Height)
			}
			if rep.Vertices < 200 || rep.Triangles < 100 {
				t.Fatalf("expected non-trivial geometry for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0 for %s, got minY=%g", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < defH*0.85 {
				t.Fatalf("expected height >= %g for %s, got %g", defH*0.85, tc.name, rep.BoundsMax[1])
			}
			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}

			// Verify unit outward normals, finite UVs, and CCW winding across all parts.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					pos := part.Mesh.Positions
					norms := part.Mesh.Normals
					uvs := part.Mesh.UVs
					idx := part.Mesh.Indices
					if len(pos) != len(norms) || len(pos) != len(uvs) {
						t.Fatalf("attribute length mismatch in %s: pos=%d norm=%d uv=%d",
							part.Material.Name, len(pos), len(norms), len(uvs))
					}
					for i, n := range norms {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %s[%d]: (%g,%g,%g) len=%g",
								part.Material.Name, i, n.X, n.Y, n.Z, l)
						}
					}
					for i, uv := range uvs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %s[%d]: %+v", part.Material.Name, i, uv)
						}
					}
					for tIdx := 0; tIdx+2 < len(idx); tIdx += 3 {
						a := pos[idx[tIdx]]
						b := pos[idx[tIdx+1]]
						c := pos[idx[tIdx+2]]
						e1x, e1y, e1z := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
						e2x, e2y, e2z := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
						cx := e1y*e2z - e1z*e2y
						cy := e1z*e2x - e1x*e2z
						cz := e1x*e2y - e1y*e2x
						area := math.Sqrt(cx*cx + cy*cy + cz*cz)
						if area < 1e-9 {
							continue
						}
						na := norms[idx[tIdx]]
						dot := cx*float64(na.X) + cy*float64(na.Y) + cz*float64(na.Z)
						if dot < 0 {
							t.Fatalf("inverted triangle winding in %s tri %d (dot=%g)", part.Material.Name, tIdx/3, dot)
						}
					}
				}
			}
		})
	}
}

func TestMeshDoghouseBowlToggle(t *testing.T) {
	for _, st := range []string{"classic", "cottage", "coop", "hutch", "modern"} {
		t.Run(st, func(t *testing.T) {
			withOpts := DefaultMeshDoghouseOptions()
			withOpts.Style = st
			withOpts.Bowl = true
			_, repWith, err := BuildMeshDoghouse(withOpts)
			if err != nil {
				t.Fatalf("%s bowl=true: %v", st, err)
			}

			noOpts := withOpts
			noOpts.Bowl = false
			_, repNo, err := BuildMeshDoghouse(noOpts)
			if err != nil {
				t.Fatalf("%s bowl=false: %v", st, err)
			}
			if repNo.Bowl {
				t.Fatalf("expected Bowl=false")
			}
			if slices.Contains(repNo.Materials, "doghouse_bowl") || slices.Contains(repNo.Materials, "doghouse_food") {
				t.Fatalf("expected bowl/food materials omitted when bowl=false, got %v", repNo.Materials)
			}
			if repNo.Triangles >= repWith.Triangles {
				t.Fatalf("expected fewer triangles without bowl: %d vs %d", repNo.Triangles, repWith.Triangles)
			}
		})
	}
}

func TestMeshDoghouseDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "classic_a.glb")
	outB := filepath.Join(dir, "classic_b.glb")
	outSeed2 := filepath.Join(dir, "classic_seed2.glb")

	opts := DefaultMeshDoghouseOptions()
	opts.Style = "classic"
	opts.Width = 1.1
	opts.Depth = 1.3
	opts.Height = 1.2
	opts.WallColor = "#b55239"
	opts.RoofColor = "#3d332f"
	opts.TrimColor = "#f5efe6"
	opts.Seed = 42

	repA, err := WriteMeshDoghouseGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshDoghouseGLB A: %v", err)
	}
	repB, err := WriteMeshDoghouseGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshDoghouseGLB B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", repA, repB)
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
		t.Fatalf("same seed produced non-identical GLB output")
	}

	optsSeed2 := opts
	optsSeed2.Seed = 99
	if _, err := WriteMeshDoghouseGLB(outSeed2, optsSeed2); err != nil {
		t.Fatalf("WriteMeshDoghouseGLB seed2: %v", err)
	}
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("different seeds produced identical GLB output")
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected >= 6 materials in classic doghouse GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB")
	}
}

func TestMeshDoghouseValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshDoghouseOptions)
	}{
		{"invalid style", func(o *MeshDoghouseOptions) { o.Style = "igloo" }},
		{"width too small", func(o *MeshDoghouseOptions) { o.Width = 0.1 }},
		{"width negative", func(o *MeshDoghouseOptions) { o.Width = -1.0 }},
		{"width too large", func(o *MeshDoghouseOptions) { o.Width = 10.0 }},
		{"depth NaN", func(o *MeshDoghouseOptions) { o.Depth = math.NaN() }},
		{"height Inf", func(o *MeshDoghouseOptions) { o.Height = math.Inf(1) }},
		{"bad wall color", func(o *MeshDoghouseOptions) { o.WallColor = "red" }},
		{"bad roof color", func(o *MeshDoghouseOptions) { o.RoofColor = "#12345" }},
		{"bad trim color", func(o *MeshDoghouseOptions) { o.TrimColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshDoghouseOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshDoghouse(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshDoghouseGLB("   ", DefaultMeshDoghouseOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
