package authorcrowd

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBoatAllStylesAndGLBRoundTrip(t *testing.T) {
	for _, style := range MeshBoatStyles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshBoatOptions()
			opts.Style = style
			if style == "longboat" {
				opts.Sail = true
			}

			built, rep, err := BuildMeshBoat(opts)
			if err != nil {
				t.Fatalf("BuildMeshBoat(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("%s: empty mesh verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.MinY) > 1e-4 {
				t.Fatalf("%s: MinY = %v, want 0 (grounded)", style, rep.MinY)
			}
			if rep.MaxY <= 0.1 {
				t.Fatalf("%s: MaxY = %v, want > 0.1", style, rep.MaxY)
			}

			for pi, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s part %d: invalid counts", style, pi)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s part %d: attribute mismatch", style, pi)
				}
				for vi, p := range m.Positions {
					if !mbatIsFinite(float64(p.X)) || !mbatIsFinite(float64(p.Y)) || !mbatIsFinite(float64(p.Z)) {
						t.Fatalf("%s part %d vert %d: non-finite pos", style, pi, vi)
					}
					n := m.Normals[vi]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if !mbatIsFinite(nLen) || math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s part %d vert %d: non-unit normal len=%v", style, pi, vi, nLen)
					}
					uv := m.UVs[vi]
					if !mbatIsFinite(float64(uv.X)) || !mbatIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %d vert %d: non-finite UV", style, pi, vi)
					}
				}
				nVerts := uint32(len(m.Positions))
				for ii, idx := range m.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %d index[%d]=%d >= %d", style, pi, ii, idx, nVerts)
					}
				}
			}

			glb, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", style, err)
			}
			parsed, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != len(rep.Materials) {
				t.Fatalf("%s: decoded glb meshes=%d mats=%d, want mats=%d",
					style, len(parsed.Meshes), len(parsed.Materials), len(rep.Materials))
			}
		})
	}
}

func TestMeshBoatOarsAndSailToggles(t *testing.T) {
	for _, style := range MeshBoatStyles {
		baseOpts := DefaultMeshBoatOptions()
		baseOpts.Style = style
		baseOpts.Oars = false
		baseOpts.Sail = false

		_, repBase, err := BuildMeshBoat(baseOpts)
		if err != nil {
			t.Fatalf("BuildMeshBoat(%s base): %v", style, err)
		}

		oarOpts := baseOpts
		oarOpts.Oars = true
		_, repOars, err := BuildMeshBoat(oarOpts)
		if err != nil {
			t.Fatalf("BuildMeshBoat(%s oars): %v", style, err)
		}
		if repOars.Triangles <= repBase.Triangles {
			t.Fatalf("%s: expected Oars=true to add triangles (%d <= %d)", style, repOars.Triangles, repBase.Triangles)
		}

		sailOpts := baseOpts
		sailOpts.Sail = true
		builtSail, repSail, err := BuildMeshBoat(sailOpts)
		if err != nil {
			t.Fatalf("BuildMeshBoat(%s sail): %v", style, err)
		}
		if repSail.Triangles <= repBase.Triangles {
			t.Fatalf("%s: expected Sail=true to add triangles (%d <= %d)", style, repSail.Triangles, repBase.Triangles)
		}
		if repSail.MaxY <= repBase.MaxY+0.5 {
			t.Fatalf("%s: expected Sail=true to increase MaxY substantially (%v vs %v)", style, repSail.MaxY, repBase.MaxY)
		}

		foundSailMat := false
		for _, part := range builtSail.Drawables[0].Parts {
			if part.Material.Name == "boat_sail" {
				foundSailMat = true
				if !part.Material.DoubleSided {
					t.Fatalf("%s: boat_sail material must be DoubleSided", style)
				}
			}
		}
		if !foundSailMat {
			t.Fatalf("%s: expected boat_sail material when Sail=true", style)
		}
	}
}

func TestMeshBoatDeterminismAndSeedVariation(t *testing.T) {
	optsA := DefaultMeshBoatOptions()
	optsA.Style = "raft"
	optsA.Seed = 42

	b1, _, err := BuildMeshBoat(optsA)
	if err != nil {
		t.Fatalf("BuildMeshBoat 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, _, err := BuildMeshBoat(optsA)
	if err != nil {
		t.Fatalf("BuildMeshBoat 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildMeshBoat is not byte-for-byte deterministic for identical seed")
	}

	optsB := optsA
	optsB.Seed = 99
	b3, _, err := BuildMeshBoat(optsB)
	if err != nil {
		t.Fatalf("BuildMeshBoat seed 99: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(b3, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Fatalf("expected different seeds to produce different GLB output")
	}
}

func TestMeshBoatValidationAndWriteGLB(t *testing.T) {
	badCases := []struct {
		name string
		mod  func(*MeshBoatOptions)
	}{
		{"bad style", func(o *MeshBoatOptions) { o.Style = "galleon" }},
		{"zero length", func(o *MeshBoatOptions) { o.Length = 0 }},
		{"neg beam", func(o *MeshBoatOptions) { o.Beam = -1.2 }},
		{"nan length", func(o *MeshBoatOptions) { o.Length = math.NaN() }},
		{"inf beam", func(o *MeshBoatOptions) { o.Beam = math.Inf(1) }},
		{"bad hull color", func(o *MeshBoatOptions) { o.HullColor = "#12345" }},
		{"bad trim color", func(o *MeshBoatOptions) { o.TrimColor = "zzzzzz" }},
		{"bad sail color", func(o *MeshBoatOptions) { o.SailColor = "#GGGGGG" }},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultMeshBoatOptions()
			tc.mod(&opts)
			if _, _, err := BuildMeshBoat(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := WriteMeshBoatGLB("", DefaultMeshBoatOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}

	outPath := filepath.Join(t.TempDir(), "nested", "skiff.glb")
	opts := DefaultMeshBoatOptions()
	opts.Style = "skiff"
	rep, err := WriteMeshBoatGLB(outPath, opts)
	if err != nil {
		t.Fatalf("WriteMeshBoatGLB: %v", err)
	}
	if rep.Output != outPath {
		t.Fatalf("rep.Output = %q, want %q", rep.Output, outPath)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load written file: %v", err)
	}
}
