package meshru

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshRuinedWallAllStylesAndMeshValidity(t *testing.T) {
	cases := []struct {
		style        string
		wantMaterial string
		minSubmeshes int
	}{
		{style: "castle", wantMaterial: "weathered_ashlar_stone", minSubmeshes: 3},
		{style: "concrete", wantMaterial: "rusted_rebar_steel", minSubmeshes: 5},
		{style: "temple", wantMaterial: "carved_sandstone", minSubmeshes: 3},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := mrwlOptions{
				Style:  tc.style,
				Width:  6.0,
				Depth:  0.7,
				Height: 3.6,
				Damage: 0.55,
				Seed:   42,
			}
			built, rep, err := mrwlBuild(opts)
			if err != nil {
				t.Fatalf("mrwlBuild(%s): %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, tc.style)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s: expected at least %d submeshes, got %d (%v)", tc.style, tc.minSubmeshes, rep.Submeshes, rep.Materials)
			}
			if !slices.Contains(rep.Materials, tc.wantMaterial) {
				t.Fatalf("%s: expected material %q in %v", tc.style, tc.wantMaterial, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", tc.style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", tc.style, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s: expected positive wall height, got maxY=%v", tc.style, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s: empty mesh", tc.style, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: attribute length mismatch", tc.style, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3", tc.style, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d", tc.style, part.Material.Name, i)
						}
					}
					for i, n := range m.Normals {
						l := mrwlLen(n)
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", tc.style, part.Material.Name, i, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV at %d", tc.style, part.Material.Name, i)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", tc.style, part.Material.Name, idx, i, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshRuinedWallDamageLevels(t *testing.T) {
	for _, style := range []string{"castle", "concrete", "temple"} {
		t.Run(style, func(t *testing.T) {
			_, intactRep, err := mrwlBuild(mrwlOptions{
				Style:  style,
				Width:  6.0,
				Depth:  0.7,
				Height: 3.6,
				Damage: 0.0,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("%s damage=0: %v", style, err)
			}
			_, heavyRep, err := mrwlBuild(mrwlOptions{
				Style:  style,
				Width:  6.0,
				Depth:  0.7,
				Height: 3.6,
				Damage: 0.95,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("%s damage=0.95: %v", style, err)
			}
			if intactRep.Triangles == heavyRep.Triangles && intactRep.Vertices == heavyRep.Vertices {
				t.Fatalf("%s: expected damage=0 and damage=0.95 to produce distinct geometry", style)
			}
			if math.Abs(intactRep.BoundsMin[1]) > 1e-5 || math.Abs(heavyRep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0 at both damage levels", style)
			}
		})
	}
}

func TestMeshRuinedWallDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts1 := mrwlOptions{Style: "castle", Width: 6.0, Depth: 0.7, Height: 3.6, Damage: 0.6, Seed: 99}
	opts2 := mrwlOptions{Style: "castle", Width: 6.0, Depth: 0.7, Height: 3.6, Damage: 0.6, Seed: 100}

	if _, err := mrwlWriteGLB(outA, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mrwlWriteGLB(outB, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	if _, err := mrwlWriteGLB(outC, opts2); err != nil {
		t.Fatalf("write c: %v", err)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}

	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic identical GLB bytes for same seed")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected distinct GLB bytes for different seeds")
	}
}

func TestMeshRuinedWallCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outConcrete := filepath.Join(dir, "concrete.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ruinedwall",
		"-style", "concrete",
		"-width", "7.0",
		"-depth", "0.8",
		"-height", "4.0",
		"-damage", "0.7",
		"-seed", "11",
		"-json",
		"-o", outConcrete,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ruinedwall concrete exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrwlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outConcrete ||
		doc.Style != "concrete" || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outConcrete)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for temple style.
	outTemple := filepath.Join(dir, "temple.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ruinedwall",
		"-style", "temple",
		"-o", outTemple,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ruinedwall temple exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTemple) ||
		!strings.Contains(stdout.String(), "style=temple") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRuinedWallCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ruinedwall"},
		{"gen", "mesh", "ruinedwall", "extra.glb", "-o", outPath},
		{"gen", "mesh", "ruinedwall", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "ruinedwall", "-width", "0", "-o", outPath},
		{"gen", "mesh", "ruinedwall", "-width", "999", "-o", outPath},
		{"gen", "mesh", "ruinedwall", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "ruinedwall", "-height", "0", "-o", outPath},
		{"gen", "mesh", "ruinedwall", "-damage", "-0.1", "-o", outPath},
		{"gen", "mesh", "ruinedwall", "-damage", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
