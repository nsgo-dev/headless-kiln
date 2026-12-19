package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshRadarAllStylesGeometryAndNormals(t *testing.T) {
	styles := []struct {
		name          string
		defaultRadius float64
		wantMats      []string
	}{
		{"dish", 1.5, []string{"radar_dish", "radar_base", "radar_steel", "radar_accent", "radar_beacon"}},
		{"military", 1.5, []string{"radar_dish", "radar_base", "radar_steel", "radar_accent", "radar_beacon"}},
		{"naval", 0.85, []string{"radar_dish", "radar_base", "radar_steel", "radar_accent", "radar_beacon"}},
		{"rooftop", 0.45, []string{"radar_dish", "radar_base", "radar_steel", "radar_accent", "radar_beacon"}},
		{"observatory", 4.0, []string{"radar_dish", "radar_base", "radar_steel", "radar_accent", "radar_beacon"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshRadarOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshRadar(opts)
			if err != nil {
				t.Fatalf("BuildMeshRadar(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, rep.Style)
			}
			if math.Abs(rep.Radius-tc.defaultRadius) > 1e-6 {
				t.Fatalf("expected default radius %g for %s, got %g", tc.defaultRadius, tc.name, rep.Radius)
			}
			if !rep.HasEmissive {
				t.Fatalf("expected HasEmissive=true for %s", tc.name)
			}
			if rep.Vertices < 100 || rep.Triangles < 60 {
				t.Fatalf("expected non-trivial geometry for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0 for %s, got minY=%g", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= tc.defaultRadius*0.8 {
				t.Fatalf("expected height > %g for %s, got %g", tc.defaultRadius*0.8, tc.name, rep.BoundsMax[1])
			}
			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}

			// Verify unit outward normals, finite UVs, and winding across all parts.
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

func TestMeshRadarYawAndElevationPoseChanges(t *testing.T) {
	// Dish at yaw=0 vs yaw=90 should swap X and Z extents noticeably.
	o0 := DefaultMeshRadarOptions()
	o0.Style = "dish"
	o0.Yaw = 0
	o0.Elevation = 20
	_, r0, err := BuildMeshRadar(o0)
	if err != nil {
		t.Fatalf("BuildMeshRadar yaw=0: %v", err)
	}

	oYaw := o0
	oYaw.Yaw = 90
	_, rYaw, err := BuildMeshRadar(oYaw)
	if err != nil {
		t.Fatalf("BuildMeshRadar yaw=90: %v", err)
	}
	if math.Abs(r0.BoundsMin[0]-rYaw.BoundsMin[0]) < 0.2 || math.Abs(r0.BoundsMin[2]-rYaw.BoundsMin[2]) < 0.2 {
		t.Fatalf("expected yaw=90 to swap horizontal bounds: yaw0=%v..%v yaw90=%v..%v",
			r0.BoundsMin, r0.BoundsMax, rYaw.BoundsMin, rYaw.BoundsMax)
	}

	// Dish at elevation=5 vs elevation=80 should change height and Z extent.
	oLow := DefaultMeshRadarOptions()
	oLow.Style = "dish"
	oLow.Elevation = 5
	_, rLow, err := BuildMeshRadar(oLow)
	if err != nil {
		t.Fatalf("BuildMeshRadar elev=5: %v", err)
	}

	oHigh := oLow
	oHigh.Elevation = 80
	_, rHigh, err := BuildMeshRadar(oHigh)
	if err != nil {
		t.Fatalf("BuildMeshRadar elev=80: %v", err)
	}
	if math.Abs(rLow.BoundsMin[2]-rHigh.BoundsMin[2]) < 0.5 {
		t.Fatalf("expected elevation change to shift Z bounds: low=%v..%v high=%v..%v",
			rLow.BoundsMin, rLow.BoundsMax, rHigh.BoundsMin, rHigh.BoundsMax)
	}
	if math.Abs(rLow.BoundsMin[1]) > 1e-5 || math.Abs(rHigh.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded Y=0 at all elevations, got low=%g high=%g", rLow.BoundsMin[1], rHigh.BoundsMin[1])
	}

	// Naval T-bar yaw=0 vs yaw=90 should rotate its long axis from X to Z.
	n0 := DefaultMeshRadarOptions()
	n0.Style = "naval"
	n0.Yaw = 0
	_, rn0, err := BuildMeshRadar(n0)
	if err != nil {
		t.Fatalf("naval yaw=0: %v", err)
	}
	n90 := n0
	n90.Yaw = 90
	_, rn90, err := BuildMeshRadar(n90)
	if err != nil {
		t.Fatalf("naval yaw=90: %v", err)
	}
	spanX0 := rn0.BoundsMax[0] - rn0.BoundsMin[0]
	spanZ0 := rn0.BoundsMax[2] - rn0.BoundsMin[2]
	spanX90 := rn90.BoundsMax[0] - rn90.BoundsMin[0]
	spanZ90 := rn90.BoundsMax[2] - rn90.BoundsMin[2]
	if !(spanX0 > spanZ0 && spanZ90 > spanX90) {
		t.Fatalf("expected naval T-bar to rotate long axis from X to Z: yaw0=(%g,%g) yaw90=(%g,%g)",
			spanX0, spanZ0, spanX90, spanZ90)
	}
}

func TestMeshRadarDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "radar_a.glb")
	outB := filepath.Join(dir, "radar_b.glb")

	opts := DefaultMeshRadarOptions()
	opts.Style = "observatory"
	opts.Radius = 3.5
	opts.Yaw = -45
	opts.Elevation = 55
	opts.DishColor = "#f0f4f8"
	opts.BaseColor = "#6c727a"
	opts.AccentColor = "#2b8cbe"

	repA, err := WriteMeshRadarGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshRadarGLB A: %v", err)
	}
	repB, err := WriteMeshRadarGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshRadarGLB B: %v", err)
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
		t.Fatalf("expected deterministic identical GLB output across runs (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles {
		t.Fatalf("report mismatch: %+v vs %+v", repA, repB)
	}

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected at least 5 materials in observatory GLB, got %d", len(g.Materials))
	}
}

func TestMeshRadarValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshRadarOptions)
	}{
		{"invalid style", func(o *MeshRadarOptions) { o.Style = "submarine" }},
		{"radius too small", func(o *MeshRadarOptions) { o.Radius = 0.05 }},
		{"radius too large", func(o *MeshRadarOptions) { o.Radius = 50.0 }},
		{"radius NaN", func(o *MeshRadarOptions) { o.Radius = math.NaN() }},
		{"yaw too low", func(o *MeshRadarOptions) { o.Yaw = -200 }},
		{"yaw too high", func(o *MeshRadarOptions) { o.Yaw = 200 }},
		{"elevation negative", func(o *MeshRadarOptions) { o.Elevation = -5 }},
		{"elevation too high", func(o *MeshRadarOptions) { o.Elevation = 90 }},
		{"bad dish color", func(o *MeshRadarOptions) { o.DishColor = "xyz" }},
		{"bad base color", func(o *MeshRadarOptions) { o.BaseColor = "#12345" }},
		{"bad accent color", func(o *MeshRadarOptions) { o.AccentColor = "#gggggg" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := DefaultMeshRadarOptions()
			tc.mod(&o)
			if _, _, err := BuildMeshRadar(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshRadarGLB("", DefaultMeshRadarOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
