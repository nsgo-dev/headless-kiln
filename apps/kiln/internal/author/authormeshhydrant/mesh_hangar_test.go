package authormeshhydrant

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestBuildHangarAllPresets(t *testing.T) {
	presets := []string{"arched", "military", "commercial", "starship", "vintage"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := DefaultMeshHangarOptions()
			opts.Preset = preset
			built, rep, err := BuildMeshHangar(opts)
			if err != nil {
				t.Fatalf("BuildMeshHangar(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Submeshes != 5 || len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != 5 {
				t.Fatalf("expected 5 submeshes for %s, got %d", preset, rep.Submeshes)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("%s height too small: boundsMax.Y=%v, want >= %v", preset, rep.BoundsMax[1], opts.Height*0.95)
			}

			hasEmissive := false
			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 {
					t.Fatalf("%s part %d (%s) is empty", preset, pi, part.Material.Name)
				}
				if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
					t.Fatalf("%s part %d mismatched attribute lengths: pos=%d norm=%d uv=%d",
						preset, pi, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				if len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d non-triangle index count %d", preset, pi, len(m.Indices))
				}
				for i, idx := range m.Indices {
					if int(idx) >= len(m.Positions) {
						t.Fatalf("%s part %d index[%d]=%d out of range %d", preset, pi, i, idx, len(m.Positions))
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %d normal[%d] not unit length: len=%v (%v)", preset, pi, i, l, n)
					}
				}
				for i, uv := range m.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %d uv[%d] non-finite: %v", preset, pi, i, uv)
					}
				}
				if part.Material.Emissive.X > 0 || part.Material.Emissive.Y > 0 || part.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
			}
			if !hasEmissive {
				t.Fatalf("%s missing emissive light material", preset)
			}
		})
	}
}

func TestBuildHangarParameters(t *testing.T) {
	// Ribs increase triangle count.
	fewRibs := DefaultMeshHangarOptions()
	fewRibs.Preset = "arched"
	fewRibs.Ribs = 3
	_, repFew, err := BuildMeshHangar(fewRibs)
	if err != nil {
		t.Fatalf("few ribs: %v", err)
	}

	manyRibs := fewRibs
	manyRibs.Ribs = 10
	_, repMany, err := BuildMeshHangar(manyRibs)
	if err != nil {
		t.Fatalf("many ribs: %v", err)
	}
	if repMany.Triangles <= repFew.Triangles {
		t.Fatalf("expected more ribs to yield more triangles: ribs10=%d ribs3=%d", repMany.Triangles, repFew.Triangles)
	}

	// Segments increase triangle count on curved arch shell.
	coarse := DefaultMeshHangarOptions()
	coarse.Preset = "military"
	coarse.Segments = 8
	_, repCoarse, err := BuildMeshHangar(coarse)
	if err != nil {
		t.Fatalf("coarse segments: %v", err)
	}
	fine := coarse
	fine.Segments = 28
	_, repFine, err := BuildMeshHangar(fine)
	if err != nil {
		t.Fatalf("fine segments: %v", err)
	}
	if repFine.Triangles <= repCoarse.Triangles {
		t.Fatalf("expected more segments to yield more triangles: seg28=%d seg8=%d", repFine.Triangles, repCoarse.Triangles)
	}

	// DoorOpen changes door vertex positions.
	closed := DefaultMeshHangarOptions()
	closed.Preset = "vintage"
	closed.DoorOpen = 0.0
	builtClosed, _, err := BuildMeshHangar(closed)
	if err != nil {
		t.Fatalf("door closed: %v", err)
	}
	open := closed
	open.DoorOpen = 1.0
	builtOpen, _, err := BuildMeshHangar(open)
	if err != nil {
		t.Fatalf("door open: %v", err)
	}
	doorClosed := builtClosed.Drawables[0].Parts[1].Mesh.Positions
	doorOpen := builtOpen.Drawables[0].Parts[1].Mesh.Positions
	moved := false
	for i := 0; i < len(doorClosed) && i < len(doorOpen); i++ {
		if math.Abs(float64(doorClosed[i].X-doorOpen[i].X)) > 0.1 ||
			math.Abs(float64(doorClosed[i].Z-doorOpen[i].Z)) > 0.1 {
			moved = true
			break
		}
	}
	if !moved {
		t.Fatalf("expected DoorOpen=0 vs DoorOpen=1 to move hangar doors")
	}
}

func TestBuildHangarDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "hangar_a.glb")
	outB := filepath.Join(dir, "hangar_b.glb")
	outC := filepath.Join(dir, "hangar_c.glb")

	opts := DefaultMeshHangarOptions()
	opts.Preset = "starship"
	opts.Length = 28
	opts.Width = 24
	opts.Height = 11
	opts.DoorOpen = 0.7
	opts.ShellColor = "#2d3542"
	opts.DoorColor = "#1f2630"
	opts.FloorColor = "#383e48"
	opts.TrimColor = "#5a687c"
	opts.LightColor = "#22e0ff"
	opts.Seed = 42

	repA, err := WriteMeshHangarGLB(outA, opts)
	if err != nil {
		t.Fatalf("WriteMeshHangarGLB A: %v", err)
	}
	repB, err := WriteMeshHangarGLB(outB, opts)
	if err != nil {
		t.Fatalf("WriteMeshHangarGLB B: %v", err)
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
	if _, err := WriteMeshHangarGLB(outC, optsDiff); err != nil {
		t.Fatalf("WriteMeshHangarGLB C: %v", err)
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
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected meshes in GLB, got 0")
	}
}

func TestBuildHangarValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*MeshHangarOptions)
	}{
		{"bad preset", func(o *MeshHangarOptions) { o.Preset = "submarine" }},
		{"zero length", func(o *MeshHangarOptions) { o.Length = 0 }},
		{"neg width", func(o *MeshHangarOptions) { o.Width = -10 }},
		{"nan height", func(o *MeshHangarOptions) { o.Height = math.NaN() }},
		{"inf length", func(o *MeshHangarOptions) { o.Length = math.Inf(1) }},
		{"neg door open", func(o *MeshHangarOptions) { o.DoorOpen = -0.1 }},
		{"over door open", func(o *MeshHangarOptions) { o.DoorOpen = 1.1 }},
		{"low ribs", func(o *MeshHangarOptions) { o.Ribs = 2 }},
		{"high ribs", func(o *MeshHangarOptions) { o.Ribs = 17 }},
		{"low segments", func(o *MeshHangarOptions) { o.Segments = 5 }},
		{"high segments", func(o *MeshHangarOptions) { o.Segments = 49 }},
		{"bad shell color", func(o *MeshHangarOptions) { o.ShellColor = "gray" }},
		{"bad door color", func(o *MeshHangarOptions) { o.DoorColor = "#12345" }},
		{"bad floor color", func(o *MeshHangarOptions) { o.FloorColor = "#zzzzzz" }},
		{"bad trim color", func(o *MeshHangarOptions) { o.TrimColor = "123" }},
		{"bad light color", func(o *MeshHangarOptions) { o.LightColor = "#1234567" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshHangarOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshHangar(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshHangarGLB("   ", DefaultMeshHangarOptions()); err == nil {
		t.Fatalf("expected error for blank output path")
	}
}
