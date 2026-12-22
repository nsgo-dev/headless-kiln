package meshcan

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCandelabraAllPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name      string
		wantSlots int
	}{
		{"table", 4},
		{"floor", 4},
		{"gothic", 4},
		{"wall", 4},
		{"menorah", 4},
		{"melted", 5},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			opts := mcndOptions{
				Preset: tc.name,
				Scale:  1.0,
				Arms:   5,
				Lit:    true,
				Drips:  true,
				Finish: "brass",
				Seed:   42,
			}
			built, rep, err := mcndBuildScene(opts)
			if err != nil {
				t.Fatalf("mcndBuildScene(%s): %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected positive geometry, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != tc.wantSlots {
				t.Fatalf("submeshes: got %d, want %d (materials=%v)", rep.Submeshes, tc.wantSlots, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-6 {
				t.Fatalf("expected grounded on y=0, got boundsMin.y=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("invalid vertical bounds: min=%v max=%v", rep.BoundsMin[1], rep.BoundsMax[1])
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid mesh buffers for material %s", part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute count mismatch for material %s", part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("non-finite position at %d in %s: %+v", i, part.Material.Name, p)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s: len=%v", i, part.Material.Name, l)
						}
					}
					vCount := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= vCount {
							t.Fatalf("out-of-range index %d at %d (verts=%d) in %s", idx, i, vCount, part.Material.Name)
						}
					}
				}
			}

			outPath := filepath.Join(dir, tc.name+".glb")
			if _, err := mcndWriteGLB(outPath, opts); err != nil {
				t.Fatalf("mcndWriteGLB(%s): %v", tc.name, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != tc.wantSlots {
				t.Fatalf("loaded glb materials: got %d, want %d", len(g.Materials), tc.wantSlots)
			}
		})
	}
}

func TestMeshCandelabraFlagsAndFinishes(t *testing.T) {
	// Arms scaling: 3 < 5 < 7 vertices.
	var prevVerts int
	for _, arms := range []int{3, 5, 7} {
		_, rep, err := mcndBuildScene(mcndOptions{
			Preset: "table",
			Scale:  1.0,
			Arms:   arms,
			Lit:    true,
			Drips:  true,
			Finish: "brass",
			Seed:   7,
		})
		if err != nil {
			t.Fatalf("arms=%d: %v", arms, err)
		}
		if rep.Vertices <= prevVerts {
			t.Fatalf("expected vertices to grow with arms=%d: got %d <= %d", arms, rep.Vertices, prevVerts)
		}
		prevVerts = rep.Vertices
	}

	// Unlit omits flame submesh.
	_, unlitRep, err := mcndBuildScene(mcndOptions{
		Preset: "gothic",
		Scale:  1.0,
		Arms:   5,
		Lit:    false,
		Drips:  true,
		Finish: "iron",
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("unlit gothic: %v", err)
	}
	if unlitRep.Submeshes != 3 {
		t.Fatalf("expected 3 submeshes when unlit, got %d (%v)", unlitRep.Submeshes, unlitRep.Materials)
	}

	// Drips toggle changes geometry count.
	_, withDrips, err := mcndBuildScene(mcndOptions{
		Preset: "table",
		Scale:  1.0,
		Arms:   5,
		Lit:    true,
		Drips:  true,
		Finish: "silver",
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("with drips: %v", err)
	}
	_, noDrips, err := mcndBuildScene(mcndOptions{
		Preset: "table",
		Scale:  1.0,
		Arms:   5,
		Lit:    true,
		Drips:  false,
		Finish: "silver",
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("without drips: %v", err)
	}
	if noDrips.Triangles >= withDrips.Triangles {
		t.Fatalf("expected fewer triangles without drips: noDrips=%d withDrips=%d", noDrips.Triangles, withDrips.Triangles)
	}

	// Uniform scale doubles height.
	_, s1, err := mcndBuildScene(mcndOptions{
		Preset: "menorah",
		Scale:  1.0,
		Arms:   7,
		Lit:    true,
		Drips:  false,
		Finish: "gilded",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, s2, err := mcndBuildScene(mcndOptions{
		Preset: "menorah",
		Scale:  2.0,
		Arms:   7,
		Lit:    true,
		Drips:  false,
		Finish: "gilded",
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("scale 2: %v", err)
	}
	if math.Abs(s2.BoundsMax[1]-2.0*s1.BoundsMax[1]) > 1e-4 {
		t.Fatalf("expected scaled height %.4f, got %.4f", 2.0*s1.BoundsMax[1], s2.BoundsMax[1])
	}

	// All finishes produce valid distinct metal material names.
	for _, finish := range []string{"brass", "silver", "iron", "gilded", "weathered"} {
		_, rep, err := mcndBuildScene(mcndOptions{
			Preset: "wall",
			Scale:  1.0,
			Arms:   3,
			Lit:    true,
			Drips:  true,
			Finish: finish,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", finish, err)
		}
		if len(rep.Materials) == 0 || rep.Materials[0] != "candelabra_metal_"+finish {
			t.Fatalf("finish %s: unexpected first material %v", finish, rep.Materials)
		}
	}
}

func TestMeshCandelabraDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mcndOptions{
		Preset: "floor",
		Scale:  1.15,
		Arms:   7,
		Lit:    true,
		Drips:  true,
		Finish: "weathered",
		Seed:   12345,
	}
	if _, err := mcndWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcndWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected byte-identical GLB output for same seed (lenA=%d, lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshCandelabraCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "candelabra_table.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "candelabra",
		"-preset", "table",
		"-scale", "1.2",
		"-arms", "5",
		"-lit=true",
		"-drips=true",
		"-finish", "silver",
		"-seed", "11",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcandelabra json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "table" || doc.Finish != "silver" || doc.Arms != 5 ||
		!doc.Lit || !doc.Drips || doc.Submeshes != 4 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	// Plain text run for melted preset.
	outPlain := filepath.Join(dir, "melted.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "candelabra",
		"-preset", "melted",
		"-finish", "iron",
		"-arms", "7",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcandelabra melted exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "preset=melted") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCandelabraCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "candelabra"},
		{"gen", "mesh", "candelabra", "extra.glb", "-out", outPath},
		{"gen", "mesh", "candelabra", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "candelabra", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "candelabra", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "candelabra", "-arms", "4", "-out", outPath},
		{"gen", "mesh", "candelabra", "-arms", "9", "-out", outPath},
		{"gen", "mesh", "candelabra", "-finish", "plastic", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
