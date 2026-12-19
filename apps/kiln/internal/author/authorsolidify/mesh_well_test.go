package authorsolidify

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mwelBoolPtr(v bool) *bool { return &v }

func TestMeshWellAllStylesGeometryAndNormals(t *testing.T) {
	styles := []struct {
		name        string
		defaultRoof bool
		wantMats    []string
	}{
		{"village", true, []string{"well_stone", "well_wood", "well_roof", "well_water", "well_metal", "well_rope"}},
		{"stone", false, []string{"well_stone", "well_wood", "well_water", "well_metal", "well_rope"}},
		{"oriental", true, []string{"well_stone", "well_wood", "well_roof", "well_water", "well_metal", "well_rope"}},
		{"desert", false, []string{"well_stone", "well_wood", "well_water", "well_rope", "well_clay"}},
		{"ruined", false, []string{"well_stone", "well_wood", "well_water", "well_metal", "well_rope"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWellOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshWell(opts)
			if err != nil {
				t.Fatalf("BuildMeshWell(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, rep.Style)
			}
			if rep.Roof != tc.defaultRoof {
				t.Fatalf("expected default roof=%v for %s, got %v", tc.defaultRoof, tc.name, rep.Roof)
			}
			if !rep.Bucket {
				t.Fatalf("expected default bucket=true")
			}
			if rep.Vertices < 100 || rep.Triangles < 60 {
				t.Fatalf("expected non-trivial geometry for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0 for %s, got minY=%g", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= opts.WallHeight*0.8 {
				t.Fatalf("expected height > %g for %s, got %g", opts.WallHeight*0.8, tc.name, rep.BoundsMax[1])
			}
			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}

			// Verify unit outward normals and clean finite UVs across all parts.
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

func TestMeshWellRoofAndBucketToggles(t *testing.T) {
	// Village with roof=false should omit well_roof and be shorter.
	baseOpts := DefaultMeshWellOptions()
	baseOpts.Style = "village"
	_, repWithRoof, err := BuildMeshWell(baseOpts)
	if err != nil {
		t.Fatalf("village default: %v", err)
	}

	noRoofOpts := baseOpts
	noRoofOpts.Roof = mwelBoolPtr(false)
	_, repNoRoof, err := BuildMeshWell(noRoofOpts)
	if err != nil {
		t.Fatalf("village no roof: %v", err)
	}
	if repNoRoof.Roof {
		t.Fatalf("expected Roof=false")
	}
	if slices.Contains(repNoRoof.Materials, "well_roof") {
		t.Fatalf("expected well_roof omitted when roof=false, got %v", repNoRoof.Materials)
	}
	if repNoRoof.BoundsMax[1] >= repWithRoof.BoundsMax[1] {
		t.Fatalf("expected no-roof height (%g) < roofed height (%g)", repNoRoof.BoundsMax[1], repWithRoof.BoundsMax[1])
	}

	// Village with bucket=false should omit well_rope and have fewer triangles.
	noBucketOpts := baseOpts
	noBucketOpts.Bucket = false
	_, repNoBucket, err := BuildMeshWell(noBucketOpts)
	if err != nil {
		t.Fatalf("village no bucket: %v", err)
	}
	if repNoBucket.Bucket {
		t.Fatalf("expected Bucket=false")
	}
	if slices.Contains(repNoBucket.Materials, "well_rope") {
		t.Fatalf("expected well_rope omitted when bucket=false, got %v", repNoBucket.Materials)
	}
	if repNoBucket.Triangles >= repWithRoof.Triangles {
		t.Fatalf("expected fewer triangles without bucket: %d vs %d", repNoBucket.Triangles, repWithRoof.Triangles)
	}

	// Stone/desert/ruined with explicit roof=true should include well_roof.
	for _, st := range []string{"stone", "desert", "ruined"} {
		opts := DefaultMeshWellOptions()
		opts.Style = st
		opts.Roof = mwelBoolPtr(true)
		_, rep, err := BuildMeshWell(opts)
		if err != nil {
			t.Fatalf("%s roof=true: %v", st, err)
		}
		if !rep.Roof || !slices.Contains(rep.Materials, "well_roof") {
			t.Fatalf("%s with roof=true should contain well_roof, got roof=%v mats=%v", st, rep.Roof, rep.Materials)
		}
	}
}

func TestMeshWellDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "ruined_a.glb")
	outB := filepath.Join(dir, "ruined_b.glb")
	outSeed2 := filepath.Join(dir, "ruined_seed2.glb")

	opts := DefaultMeshWellOptions()
	opts.Style = "ruined"
	opts.Radius = 0.9
	opts.WallHeight = 0.95
	opts.Segments = 18
	opts.StoneColor = "#7a746c"
	opts.WoodColor = "#5a4028"
	opts.RoofColor = "#3f3227"
	opts.Seed = 42

	repA, err := WriteMeshWellGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshWellGLB A: %v", err)
	}
	repB, err := WriteMeshWellGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshWellGLB B: %v", err)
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
		t.Fatalf("expected deterministic GLB bytes for identical options")
	}
	if repA.Triangles != repB.Triangles || repA.Vertices != repB.Vertices {
		t.Fatalf("reports differ: %+v vs %+v", repA, repB)
	}

	opts.Seed = 99
	if _, err := WriteMeshWellGLB(outSeed2, opts); err != nil {
		t.Fatalf("WriteMeshWellGLB seed2: %v", err)
	}
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("different seeds should produce different ruined well geometry")
	}

	// GLB round-trip via gltf.Load.
	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(g.Meshes) == 0 || len(g.Materials) < 4 {
		t.Fatalf("expected multi-material glTF, got meshes=%d materials=%d", len(g.Meshes), len(g.Materials))
	}
	for mi, m := range g.Meshes {
		for pi, prim := range m.Primitives {
			for _, attr := range []string{"POSITION", "NORMAL", "TEXCOORD_0"} {
				if _, ok := prim.Attributes[attr]; !ok {
					t.Fatalf("mesh %d prim %d missing %s", mi, pi, attr)
				}
			}
		}
	}
}

func TestMeshWellValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshWellOptions)
	}{
		{"bad style", func(o *MeshWellOptions) { o.Style = "modern" }},
		{"radius too small", func(o *MeshWellOptions) { o.Radius = 0.1 }},
		{"radius too large", func(o *MeshWellOptions) { o.Radius = 10.0 }},
		{"radius nan", func(o *MeshWellOptions) { o.Radius = math.NaN() }},
		{"wall height too small", func(o *MeshWellOptions) { o.WallHeight = 0.05 }},
		{"wall height too large", func(o *MeshWellOptions) { o.WallHeight = 8.0 }},
		{"segments too low", func(o *MeshWellOptions) { o.Segments = 3 }},
		{"segments too high", func(o *MeshWellOptions) { o.Segments = 128 }},
		{"bad stone color", func(o *MeshWellOptions) { o.StoneColor = "#zzzzzz" }},
		{"bad wood color", func(o *MeshWellOptions) { o.WoodColor = "123" }},
		{"bad roof color", func(o *MeshWellOptions) { o.RoofColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWellOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshWell(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshWellGLB("", DefaultMeshWellOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
