package authormeshweld

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshWaterwheelAllStylesGeometryAndNormals(t *testing.T) {
	styles := []struct {
		name     string
		wantMats []string
	}{
		{"overshot", []string{"waterwheel_wood", "waterwheel_wood_dark", "waterwheel_metal"}},
		{"undershot", []string{"waterwheel_wood", "waterwheel_wood_dark", "waterwheel_metal"}},
		{"noria", []string{"waterwheel_wood", "waterwheel_wood_dark", "waterwheel_metal", "waterwheel_rope"}},
		{"steampunk", []string{"waterwheel_metal", "waterwheel_bronze"}},
		{"paddleboat", []string{"waterwheel_wood", "waterwheel_metal", "waterwheel_bronze"}},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWaterwheelOptions()
			opts.Style = tc.name
			built, rep, err := BuildMeshWaterwheel(opts)
			if err != nil {
				t.Fatalf("BuildMeshWaterwheel(%s): %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("expected style %q, got %q", tc.name, rep.Style)
			}
			if rep.Stand || rep.Flume {
				t.Fatalf("expected default stand=false flume=false for %s", tc.name)
			}
			if rep.Vertices < 200 || rep.Triangles < 100 {
				t.Fatalf("expected non-trivial geometry for %s, got verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}

			// Without stand, axle is centered at (0, 0, 0), so Y bounds span [-R, +R].
			if rep.BoundsMin[1] >= -opts.Radius*0.85 || rep.BoundsMax[1] <= opts.Radius*0.85 {
				t.Fatalf("expected wheel centered around Y=0 for %s, got minY=%g maxY=%g",
					tc.name, rep.BoundsMin[1], rep.BoundsMax[1])
			}
			if math.Abs(rep.BoundsMin[1]+rep.BoundsMax[1]) > 0.25 {
				t.Fatalf("expected symmetric Y bounds around axle for %s, got [%g, %g]",
					tc.name, rep.BoundsMin[1], rep.BoundsMax[1])
			}

			for _, wantMat := range tc.wantMats {
				if !slices.Contains(rep.Materials, wantMat) {
					t.Fatalf("%s missing expected material %q in %v", tc.name, wantMat, rep.Materials)
				}
			}

			// Verify unit outward normals, finite UVs, and non-inverted triangle winding.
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

func TestMeshWaterwheelBucketsAngleStandAndFlume(t *testing.T) {
	// Bucket count should monotonically increase triangle count.
	opts8 := DefaultMeshWaterwheelOptions()
	opts8.Buckets = 8
	_, rep8, err := BuildMeshWaterwheel(opts8)
	if err != nil {
		t.Fatalf("buckets=8: %v", err)
	}
	opts24 := DefaultMeshWaterwheelOptions()
	opts24.Buckets = 24
	_, rep24, err := BuildMeshWaterwheel(opts24)
	if err != nil {
		t.Fatalf("buckets=24: %v", err)
	}
	if rep24.Triangles <= rep8.Triangles {
		t.Fatalf("expected buckets=24 tris (%d) > buckets=8 tris (%d)", rep24.Triangles, rep8.Triangles)
	}

	// Stand grounds the assembly at Y = 0 and adds support geometry.
	standOpts := DefaultMeshWaterwheelOptions()
	standOpts.Stand = true
	_, repStand, err := BuildMeshWaterwheel(standOpts)
	if err != nil {
		t.Fatalf("stand=true: %v", err)
	}
	if !repStand.Stand {
		t.Fatalf("expected report Stand=true")
	}
	if math.Abs(repStand.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded Y=0 with stand=true, got minY=%g", repStand.BoundsMin[1])
	}
	if repStand.BoundsMax[1] <= standOpts.Radius*2.0 {
		t.Fatalf("expected elevated wheel top > 2*radius (%g), got %g", standOpts.Radius*2.0, repStand.BoundsMax[1])
	}

	// Flume adds overhead trough and glossy water stream material.
	flumeOpts := DefaultMeshWaterwheelOptions()
	flumeOpts.Stand = true
	flumeOpts.Flume = true
	_, repFlume, err := BuildMeshWaterwheel(flumeOpts)
	if err != nil {
		t.Fatalf("stand+flume: %v", err)
	}
	if !repFlume.Flume {
		t.Fatalf("expected report Flume=true")
	}
	if !slices.Contains(repFlume.Materials, "waterwheel_water") {
		t.Fatalf("expected waterwheel_water material when flume=true, got %v", repFlume.Materials)
	}
	if math.Abs(repFlume.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded Y=0 with stand+flume, got minY=%g", repFlume.BoundsMin[1])
	}
	if repFlume.BoundsMax[1] <= repStand.BoundsMax[1] {
		t.Fatalf("expected flume top (%g) > stand-only top (%g)", repFlume.BoundsMax[1], repStand.BoundsMax[1])
	}

	// Rotation angle rotates wheel vertices without changing topology count.
	rotOpts0 := DefaultMeshWaterwheelOptions()
	rotOpts0.Style = "undershot"
	rotOpts0.Angle = 0
	built0, rep0, err := BuildMeshWaterwheel(rotOpts0)
	if err != nil {
		t.Fatalf("angle=0: %v", err)
	}
	rotOpts22 := rotOpts0
	rotOpts22.Angle = 22.5
	built22, rep22, err := BuildMeshWaterwheel(rotOpts22)
	if err != nil {
		t.Fatalf("angle=22.5: %v", err)
	}
	if rep0.Triangles != rep22.Triangles || rep0.Vertices != rep22.Vertices {
		t.Fatalf("rotation should preserve topology: %d/%d vs %d/%d",
			rep0.Vertices, rep0.Triangles, rep22.Vertices, rep22.Triangles)
	}
	pos0 := built0.Drawables[0].Parts[0].Mesh.Positions
	pos22 := built22.Drawables[0].Parts[0].Mesh.Positions
	moved := false
	for i := range pos0 {
		if math.Abs(float64(pos0[i].X-pos22[i].X)) > 1e-3 || math.Abs(float64(pos0[i].Y-pos22[i].Y)) > 1e-3 {
			moved = true
			break
		}
	}
	if !moved {
		t.Fatalf("expected angle=22.5 to rotate wheel vertex positions")
	}
}

func TestMeshWaterwheelDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "wheel_a.glb")
	outB := filepath.Join(dir, "wheel_b.glb")

	opts := DefaultMeshWaterwheelOptions()
	opts.Style = "overshot"
	opts.Radius = 2.1
	opts.Width = 0.85
	opts.Buckets = 18
	opts.Angle = 15
	opts.Stand = true
	opts.Flume = true
	opts.WoodColor = "#66442a"
	opts.MetalColor = "#3c4147"

	repA, err := WriteMeshWaterwheelGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshWaterwheelGLB A: %v", err)
	}
	repB, err := WriteMeshWaterwheelGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshWaterwheelGLB B: %v", err)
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

func TestMeshWaterwheelValidationErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MeshWaterwheelOptions)
	}{
		{"bad style", func(o *MeshWaterwheelOptions) { o.Style = "hydrofoil" }},
		{"radius too small", func(o *MeshWaterwheelOptions) { o.Radius = 0.1 }},
		{"radius too large", func(o *MeshWaterwheelOptions) { o.Radius = 12.0 }},
		{"radius nan", func(o *MeshWaterwheelOptions) { o.Radius = math.NaN() }},
		{"width too small", func(o *MeshWaterwheelOptions) { o.Width = 0.05 }},
		{"width too large", func(o *MeshWaterwheelOptions) { o.Width = 6.0 }},
		{"buckets too few", func(o *MeshWaterwheelOptions) { o.Buckets = 4 }},
		{"buckets too many", func(o *MeshWaterwheelOptions) { o.Buckets = 64 }},
		{"angle inf", func(o *MeshWaterwheelOptions) { o.Angle = math.Inf(1) }},
		{"bad wood color", func(o *MeshWaterwheelOptions) { o.WoodColor = "xyz" }},
		{"bad metal color", func(o *MeshWaterwheelOptions) { o.MetalColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshWaterwheelOptions()
			tc.mutate(&opts)
			if _, _, err := BuildMeshWaterwheel(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshWaterwheelGLB("", DefaultMeshWaterwheelOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
