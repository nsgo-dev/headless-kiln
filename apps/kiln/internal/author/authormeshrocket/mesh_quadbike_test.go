package authormeshrocket

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildQuadbikeAllPresets(t *testing.T) {
	presets := []struct {
		name   string
		wheels int
	}{
		{"utility", 4},
		{"sport", 4},
		{"military", 4},
		{"amphibious", 6},
		{"scifi", 4},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshQuadbikeOptions()
			opts.Preset = tc.name
			built, rep, err := BuildMeshQuadbike(opts)
			if err != nil {
				t.Fatalf("BuildMeshQuadbike(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("got preset %q, want %q", rep.Preset, tc.name)
			}
			if rep.Wheels != tc.wheels {
				t.Fatalf("%s: got %d wheels, want %d", tc.name, rep.Wheels, tc.wheels)
			}
			if rep.Submeshes != 6 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 6 {
				t.Fatalf("%s: expected 6 submeshes, got %d", tc.name, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty geometry verts=%d tris=%d", tc.name, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: not grounded at Y=0: boundsMin=%v", tc.name, rep.BoundsMin)
			}
			spanX := rep.BoundsMax[0] - rep.BoundsMin[0]
			spanY := rep.BoundsMax[1] - rep.BoundsMin[1]
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanX <= 0.5 || spanY <= 0.5 || spanZ <= 1.0 {
				t.Fatalf("%s: degenerate bounds span=(%.3f, %.3f, %.3f)", tc.name, spanX, spanY, spanZ)
			}

			foundEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				if part.Material.Name == "quadbike_lights" {
					e := part.Material.Emissive
					if e.X > 0 || e.Y > 0 || e.Z > 0 {
						foundEmissive = true
					}
				}
				m := part.Mesh
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						tc.name, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", tc.name, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", tc.name, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", tc.name, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", tc.name, pi, i, uv)
					}
				}
			}
			if !foundEmissive {
				t.Fatalf("%s: expected emissive quadbike_lights material", tc.name)
			}
		})
	}
}

func TestBuildQuadbikeOptions(t *testing.T) {
	// Racks toggle adds geometry across presets.
	withRacks := DefaultMeshQuadbikeOptions()
	withRacks.Preset = "utility"
	withRacks.Racks = true
	_, repWith, err := BuildMeshQuadbike(withRacks)
	if err != nil {
		t.Fatalf("with racks: %v", err)
	}
	noRacks := withRacks
	noRacks.Racks = false
	_, repNo, err := BuildMeshQuadbike(noRacks)
	if err != nil {
		t.Fatalf("without racks: %v", err)
	}
	if repWith.Triangles <= repNo.Triangles {
		t.Fatalf("expected racks=true to add triangles: with=%d without=%d", repWith.Triangles, repNo.Triangles)
	}

	// SteerAngle visibly changes geometry bounds/vertex coordinates.
	straight := DefaultMeshQuadbikeOptions()
	straight.Preset = "sport"
	straight.SteerAngle = 0
	builtStraight, _, err := BuildMeshQuadbike(straight)
	if err != nil {
		t.Fatalf("straight: %v", err)
	}
	turned := straight
	turned.SteerAngle = 25
	builtTurned, repTurned, err := BuildMeshQuadbike(turned)
	if err != nil {
		t.Fatalf("turned: %v", err)
	}
	if repTurned.SteerAngle != 25 {
		t.Fatalf("expected steerAngle=25, got %v", repTurned.SteerAngle)
	}
	differs := false
	for pi := range builtStraight.Drawables[0].Parts {
		pA := builtStraight.Drawables[0].Parts[pi].Mesh.Positions
		pB := builtTurned.Drawables[0].Parts[pi].Mesh.Positions
		if len(pA) != len(pB) {
			differs = true
			break
		}
		for i := range pA {
			if math.Abs(float64(pA[i].X-pB[i].X)) > 1e-4 || math.Abs(float64(pA[i].Z-pB[i].Z)) > 1e-4 {
				differs = true
				break
			}
		}
		if differs {
			break
		}
	}
	if !differs {
		t.Fatalf("expected non-zero steerAngle to move front wheels/handlebars")
	}

	// Higher segments increases triangle count.
	coarse := DefaultMeshQuadbikeOptions()
	coarse.Segments = 10
	_, repCoarse, err := BuildMeshQuadbike(coarse)
	if err != nil {
		t.Fatalf("coarse: %v", err)
	}
	fine := coarse
	fine.Segments = 28
	_, repFine, err := BuildMeshQuadbike(fine)
	if err != nil {
		t.Fatalf("fine: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg28=%d seg10=%d", repFine.Triangles, repCoarse.Triangles)
	}
}

func TestBuildQuadbikeDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "quad_a.glb")
	outB := filepath.Join(dir, "quad_b.glb")
	outC := filepath.Join(dir, "quad_c.glb")

	opts := DefaultMeshQuadbikeOptions()
	opts.Preset = "scifi"
	opts.PaintColor = "#e0e4ec"
	opts.FrameColor = "#222832"
	opts.TireColor = "#262a30"
	opts.SeatColor = "#1a1e26"
	opts.LightColor = "#20f0ff"
	opts.Seed = 17

	repA, err := WriteMeshQuadbikeGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshQuadbikeGLB A: %v", err)
	}
	repB, err := WriteMeshQuadbikeGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshQuadbikeGLB B: %v", err)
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
	if _, err := WriteMeshQuadbikeGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshQuadbikeGLB C: %v", err)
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
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildQuadbikeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshQuadbikeOptions)
	}{
		{"bad preset", func(o *MeshQuadbikeOptions) { o.Preset = "hovercraft" }},
		{"zero length", func(o *MeshQuadbikeOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshQuadbikeOptions) { o.Width = -1 }},
		{"nan height", func(o *MeshQuadbikeOptions) { o.Height = math.NaN() }},
		{"inf wheel radius", func(o *MeshQuadbikeOptions) { o.WheelRadius = math.Inf(1) }},
		{"oversized wheel radius", func(o *MeshQuadbikeOptions) { o.WheelRadius = 0.95 }},
		{"excess steer angle", func(o *MeshQuadbikeOptions) { o.SteerAngle = 45 }},
		{"low segments", func(o *MeshQuadbikeOptions) { o.Segments = 7 }},
		{"high segments", func(o *MeshQuadbikeOptions) { o.Segments = 49 }},
		{"bad paint color", func(o *MeshQuadbikeOptions) { o.PaintColor = "olive" }},
		{"bad frame color", func(o *MeshQuadbikeOptions) { o.FrameColor = "#12345" }},
		{"bad tire color", func(o *MeshQuadbikeOptions) { o.TireColor = "#zzzzzz" }},
		{"bad seat color", func(o *MeshQuadbikeOptions) { o.SeatColor = "brown" }},
		{"bad light color", func(o *MeshQuadbikeOptions) { o.LightColor = "#12" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshQuadbikeOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshQuadbike(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshQuadbikeGLB("   ", DefaultMeshQuadbikeOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
