package authormeshchest

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshChariotAllStylesGeometryAndNormals(t *testing.T) {
	styles := []struct {
		name     string
		wantMats []string
	}{
		{MeshChariotStyleRoman, []string{"chariot_body", "chariot_trim", "chariot_wheel", "chariot_tire", "chariot_upholstery"}},
		{MeshChariotStyleCarriage, []string{"chariot_body", "chariot_trim", "chariot_wheel", "chariot_tire", "chariot_upholstery", "chariot_glass"}},
		{MeshChariotStyleStagecoach, []string{"chariot_body", "chariot_trim", "chariot_wheel", "chariot_tire", "chariot_upholstery", "chariot_glass"}},
		{MeshChariotStyleSled, []string{"chariot_body", "chariot_trim", "chariot_wheel", "chariot_tire", "chariot_upholstery"}},
		{MeshChariotStyleRickshaw, []string{"chariot_body", "chariot_trim", "chariot_wheel", "chariot_tire", "chariot_upholstery"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshChariotOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshChariot(opts)
			if err != nil {
				t.Fatalf("BuildMeshChariot(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, rep.Style)
			}
			wantLen := MeshChariotStyleDefaultLength(tc.name)
			if math.Abs(rep.Length-wantLen) > 1e-9 {
				t.Fatalf("expected default length %g for %s, got %g", wantLen, tc.name, rep.Length)
			}
			if rep.Spokes != mchtDefaultSpokes {
				t.Fatalf("expected default spokes %d, got %d", mchtDefaultSpokes, rep.Spokes)
			}
			if rep.Vertices < 200 || rep.Triangles < 100 {
				t.Fatalf("expected rich geometry for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0 for %s, got minY=%g", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[2] <= 0 {
				t.Fatalf("expected vehicle facing +Z for %s, got maxZ=%g", tc.name, rep.BoundsMax[2])
			}
			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}

			// Verify unit outward normals, finite UVs, and CCW outward triangle winding.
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

func TestMeshChariotRomanScythesAndSpokes(t *testing.T) {
	baseOpts := DefaultMeshChariotOptions()
	baseOpts.Style = MeshChariotStyleRoman
	baseOpts.Spokes = 8
	baseOpts.Scythes = false
	_, baseRep, err := BuildMeshChariot(baseOpts)
	if err != nil {
		t.Fatalf("roman base: %v", err)
	}

	scytheOpts := baseOpts
	scytheOpts.Scythes = true
	_, scytheRep, err := BuildMeshChariot(scytheOpts)
	if err != nil {
		t.Fatalf("roman scythes: %v", err)
	}
	if !scytheRep.Scythes {
		t.Fatalf("expected Scythes=true in report")
	}
	if scytheRep.Triangles <= baseRep.Triangles {
		t.Fatalf("expected scythes to add triangles: base=%d scythes=%d", baseRep.Triangles, scytheRep.Triangles)
	}
	baseSpanX := baseRep.BoundsMax[0] - baseRep.BoundsMin[0]
	scytheSpanX := scytheRep.BoundsMax[0] - scytheRep.BoundsMin[0]
	if scytheSpanX <= baseSpanX {
		t.Fatalf("expected hub scythes to widen X span: base=%g scythes=%g", baseSpanX, scytheSpanX)
	}

	manySpokesOpts := baseOpts
	manySpokesOpts.Spokes = 16
	_, manySpokesRep, err := BuildMeshChariot(manySpokesOpts)
	if err != nil {
		t.Fatalf("roman 16 spokes: %v", err)
	}
	if manySpokesRep.Triangles <= baseRep.Triangles {
		t.Fatalf("expected 16 spokes to produce more triangles than 8: 8=%d 16=%d", baseRep.Triangles, manySpokesRep.Triangles)
	}
}

func TestMeshChariotLengthScaling(t *testing.T) {
	small := DefaultMeshChariotOptions()
	small.Style = MeshChariotStyleCarriage
	small.Length = 2.0
	_, smallRep, err := BuildMeshChariot(small)
	if err != nil {
		t.Fatalf("small carriage: %v", err)
	}

	large := small
	large.Length = 4.0
	_, largeRep, err := BuildMeshChariot(large)
	if err != nil {
		t.Fatalf("large carriage: %v", err)
	}

	smallZ := smallRep.BoundsMax[2] - smallRep.BoundsMin[2]
	largeZ := largeRep.BoundsMax[2] - largeRep.BoundsMin[2]
	ratio := largeZ / smallZ
	if math.Abs(ratio-2.0) > 0.05 {
		t.Fatalf("expected length ratio ~2.0, got %g (small=%g large=%g)", ratio, smallZ, largeZ)
	}
}

func TestMeshChariotDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "chariot_a.glb")
	outB := filepath.Join(dir, "chariot_b.glb")
	outC := filepath.Join(dir, "chariot_c.glb")

	opts := DefaultMeshChariotOptions()
	opts.Style = MeshChariotStyleRoman
	opts.Scythes = true
	opts.Spokes = 12
	opts.BodyColor = "#7a4422"
	opts.TrimColor = "#d4a63a"
	opts.WheelColor = "#4e321d"
	opts.Seed = 42

	repA, err := WriteMeshChariotGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshChariotGLB A: %v", err)
	}
	repB, err := WriteMeshChariotGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshChariotGLB B: %v", err)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected byte-identical deterministic GLB output for identical options")
	}
	if repA.Triangles != repB.Triangles || repA.Vertices != repB.Vertices {
		t.Fatalf("report mismatch between deterministic runs: %+v vs %+v", repA, repB)
	}

	// Verify GLB round-trip with gltf.Load.
	g, err := gltf.Load(dataA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 4 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Different seed should still succeed and differ subtly.
	opts.Seed = 99
	if _, err := WriteMeshChariotGLB(outC, opts); err != nil {
		t.Fatalf("WriteMeshChariotGLB C: %v", err)
	}
	dataC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(dataA, dataC) {
		t.Fatalf("expected different seed to produce subtly different GLB output")
	}
}

func TestMeshChariotValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshChariotOptions)
	}{
		{"bad_style", func(o *MeshChariotOptions) { o.Style = "tank" }},
		{"negative_length", func(o *MeshChariotOptions) { o.Length = -1.0 }},
		{"tiny_length", func(o *MeshChariotOptions) { o.Length = 0.2 }},
		{"huge_length", func(o *MeshChariotOptions) { o.Length = 50.0 }},
		{"nan_length", func(o *MeshChariotOptions) { o.Length = math.NaN() }},
		{"too_few_spokes", func(o *MeshChariotOptions) { o.Spokes = 4 }},
		{"too_many_spokes", func(o *MeshChariotOptions) { o.Spokes = 24 }},
		{"bad_body_color", func(o *MeshChariotOptions) { o.BodyColor = "red" }},
		{"bad_trim_color", func(o *MeshChariotOptions) { o.TrimColor = "#12345" }},
		{"bad_wheel_color", func(o *MeshChariotOptions) { o.WheelColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshChariotOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshChariot(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshChariotGLB("", DefaultMeshChariotOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
