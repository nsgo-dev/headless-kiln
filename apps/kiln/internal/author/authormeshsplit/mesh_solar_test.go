package authormeshsplit

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshSolarAllStylesGeometryAndNormals(t *testing.T) {
	styles := []struct {
		name     string
		wantMats []string
	}{
		{"array", []string{"solar_cell", "solar_grid", "solar_frame", "solar_steel", "solar_base", "solar_hardware"}},
		{"tracker", []string{"solar_cell", "solar_grid", "solar_frame", "solar_steel", "solar_base", "solar_hardware"}},
		{"rooftop", []string{"solar_cell", "solar_grid", "solar_frame", "solar_steel", "solar_base", "solar_hardware"}},
		{"portable", []string{"solar_cell", "solar_grid", "solar_frame", "solar_steel", "solar_hardware"}},
		{"wing", []string{"solar_cell", "solar_kapton", "solar_frame", "solar_steel", "solar_base", "solar_hardware"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSolarOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshSolar(opts)
			if err != nil {
				t.Fatalf("BuildMeshSolar(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, rep.Style)
			}
			if rep.Panels != mslrDefaultPanels || rep.Tilt != mslrDefaultTilt || rep.Yaw != mslrDefaultYaw {
				t.Fatalf("unexpected report defaults for %s: %+v", tc.name, rep)
			}
			if rep.Vertices < 100 || rep.Triangles < 60 {
				t.Fatalf("expected non-trivial geometry for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded Y=0 for %s, got minY=%g", tc.name, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 0.3 {
				t.Fatalf("expected positive height for %s, got maxY=%g", tc.name, rep.BoundsMax[1])
			}
			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}

			// Verify unit outward normals, finite UVs, and triangle winding across all parts.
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

func TestMeshSolarPanelsTiltAndYawOptions(t *testing.T) {
	// Scaling -panels from 1 to 6 should grow width and triangle count monotonically.
	opts1 := DefaultMeshSolarOptions()
	opts1.Style = "array"
	opts1.Panels = 1
	_, rep1, err := BuildMeshSolar(opts1)
	if err != nil {
		t.Fatalf("array panels=1: %v", err)
	}

	opts6 := opts1
	opts6.Panels = 6
	_, rep6, err := BuildMeshSolar(opts6)
	if err != nil {
		t.Fatalf("array panels=6: %v", err)
	}
	w1 := rep1.BoundsMax[0] - rep1.BoundsMin[0]
	w6 := rep6.BoundsMax[0] - rep6.BoundsMin[0]
	if w6 <= w1*3.0 {
		t.Fatalf("expected 6 panels to be much wider than 1 panel: w1=%g w6=%g", w1, w6)
	}
	if rep6.Triangles <= rep1.Triangles {
		t.Fatalf("expected 6 panels to have more triangles than 1: %d vs %d", rep6.Triangles, rep1.Triangles)
	}

	// Steep tilt (75 deg) should produce a taller silhouette than flat (0 deg).
	flatOpts := DefaultMeshSolarOptions()
	flatOpts.Style = "rooftop"
	flatOpts.Tilt = 0
	_, repFlat, err := BuildMeshSolar(flatOpts)
	if err != nil {
		t.Fatalf("rooftop tilt=0: %v", err)
	}
	steepOpts := flatOpts
	steepOpts.Tilt = 75
	_, repSteep, err := BuildMeshSolar(steepOpts)
	if err != nil {
		t.Fatalf("rooftop tilt=75: %v", err)
	}
	if repSteep.BoundsMax[1] <= repFlat.BoundsMax[1]+0.5 {
		t.Fatalf("expected tilt=75 maxY (%g) > tilt=0 maxY (%g)+0.5", repSteep.BoundsMax[1], repFlat.BoundsMax[1])
	}
	if math.Abs(repFlat.BoundsMin[1]) > 1e-5 || math.Abs(repSteep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded Y=0 at both tilts, got flat=%g steep=%g", repFlat.BoundsMin[1], repSteep.BoundsMin[1])
	}

	// Tracker yaw=90 should swap dominant horizontal span from X to Z.
	t0 := DefaultMeshSolarOptions()
	t0.Style = "tracker"
	t0.Panels = 4
	t0.Tilt = 45
	t0.Yaw = 0
	_, repYaw0, err := BuildMeshSolar(t0)
	if err != nil {
		t.Fatalf("tracker yaw=0: %v", err)
	}
	t90 := t0
	t90.Yaw = 90
	_, repYaw90, err := BuildMeshSolar(t90)
	if err != nil {
		t.Fatalf("tracker yaw=90: %v", err)
	}
	spanX0 := repYaw0.BoundsMax[0] - repYaw0.BoundsMin[0]
	spanZ0 := repYaw0.BoundsMax[2] - repYaw0.BoundsMin[2]
	spanX90 := repYaw90.BoundsMax[0] - repYaw90.BoundsMin[0]
	spanZ90 := repYaw90.BoundsMax[2] - repYaw90.BoundsMin[2]
	if !(spanX0 > spanZ0 && spanZ90 > spanX90) {
		t.Fatalf("expected yaw=90 to rotate dominant span from X to Z: yaw0=(%g,%g) yaw90=(%g,%g)",
			spanX0, spanZ0, spanX90, spanZ90)
	}

	// Portable flat mode (tilt=0) should also ground cleanly without error.
	portFlat := DefaultMeshSolarOptions()
	portFlat.Style = "portable"
	portFlat.Tilt = 0
	_, repPortFlat, err := BuildMeshSolar(portFlat)
	if err != nil {
		t.Fatalf("portable tilt=0: %v", err)
	}
	if math.Abs(repPortFlat.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected portable tilt=0 grounded at Y=0, got %g", repPortFlat.BoundsMin[1])
	}
}

func TestMeshSolarDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "wing_a.glb")
	outB := filepath.Join(dir, "wing_b.glb")

	opts := DefaultMeshSolarOptions()
	opts.Style = "wing"
	opts.Panels = 4
	opts.Tilt = 25
	opts.CellColor = "#1a3b7a"
	opts.FrameColor = "#cfd5dc"
	opts.BaseColor = "#b8bec6"

	repA, err := WriteMeshSolarGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshSolarGLB A: %v", err)
	}
	repB, err := WriteMeshSolarGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshSolarGLB B: %v", err)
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

	g, err := gltf.Load(bytesA, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(g.Meshes) == 0 || len(g.Materials) < 5 {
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

func TestMeshSolarValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshSolarOptions)
	}{
		{"bad style", func(o *MeshSolarOptions) { o.Style = "wind" }},
		{"panels too low", func(o *MeshSolarOptions) { o.Panels = 0 }},
		{"panels too high", func(o *MeshSolarOptions) { o.Panels = 7 }},
		{"tilt negative", func(o *MeshSolarOptions) { o.Tilt = -5 }},
		{"tilt too steep", func(o *MeshSolarOptions) { o.Tilt = 80 }},
		{"tilt nan", func(o *MeshSolarOptions) { o.Tilt = math.NaN() }},
		{"yaw too low", func(o *MeshSolarOptions) { o.Yaw = -190 }},
		{"yaw too high", func(o *MeshSolarOptions) { o.Yaw = 200 }},
		{"yaw inf", func(o *MeshSolarOptions) { o.Yaw = math.Inf(1) }},
		{"bad cell color", func(o *MeshSolarOptions) { o.CellColor = "#zzzzzz" }},
		{"bad frame color", func(o *MeshSolarOptions) { o.FrameColor = "123" }},
		{"bad base color", func(o *MeshSolarOptions) { o.BaseColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshSolarOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshSolar(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshSolarGLB("", DefaultMeshSolarOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
