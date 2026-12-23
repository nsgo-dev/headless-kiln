package meshwa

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

func TestMeshWaterCraneAllStylesValidAndGrounded(t *testing.T) {
	styles := []string{"column", "american", "depot"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mwcrBuildScene(mwcrOptions{
				Style:  style,
				Width:  mwcrDefaultWidth,
				Depth:  mwcrDefaultDepth,
				Height: mwcrDefaultHeight,
				Swing:  25,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mwcrBuildScene(%s) failed: %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: empty mesh: verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 7 {
				t.Fatalf("%s: expected 7 PBR material submeshes, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded mesh on y=0, boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] < 3.5 {
				t.Fatalf("%s: expected tall water crane structure, boundsMax=%v", style, rep.BoundsMax)
			}

			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s has empty geometry", style, part.Material.Name)
					}
					if len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s part %s attribute count mismatch: pos=%d norm=%d uv=%d",
							style, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s index count %d not divisible by 3", style, part.Material.Name, len(m.Indices))
					}
					for i, p := range m.Positions {
						if !mwcrIsFinite(float64(p.X)) || !mwcrIsFinite(float64(p.Y)) || !mwcrIsFinite(float64(p.Z)) {
							t.Fatalf("%s part %s vertex %d non-finite position %v", style, part.Material.Name, i, p)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mwcrIsFinite(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s part %s normal %d not unit length: %v (len=%v)", style, part.Material.Name, i, n, nl)
						}
					}
					for i, uv := range m.UVs {
						if !mwcrIsFinite(float64(uv.X)) || !mwcrIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s uv %d non-finite: %v", style, part.Material.Name, i, uv)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("%s part %s index %d out of range (%d >= %d)", style, part.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshWaterCraneSwingLitAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two identical runs must produce byte-identical GLB files.
	outA := filepath.Join(dir, "column_a.glb")
	outB := filepath.Join(dir, "column_b.glb")
	opts := mwcrOptions{
		Style:  "column",
		Width:  2.4,
		Depth:  2.8,
		Height: 5.0,
		Swing:  45,
		Lit:    true,
		Seed:   1337,
	}
	if _, err := mwcrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mwcrWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("GLB output is not deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Swing rotates spout arm cleanly along X when swung +90 degrees.
	for _, style := range []string{"column", "american", "depot"} {
		_, rep0, err := mwcrBuildScene(mwcrOptions{
			Style: style, Width: 2.2, Depth: 2.8, Height: 4.8, Swing: 0, Lit: true, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s swing=0: %v", style, err)
		}
		_, rep90, err := mwcrBuildScene(mwcrOptions{
			Style: style, Width: 2.2, Depth: 2.8, Height: 4.8, Swing: 90, Lit: true, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s swing=90: %v", style, err)
		}
		if rep90.BoundsMax[0] <= rep0.BoundsMax[0]+0.25 {
			t.Fatalf("%s: expected swing=90 to extend spout along +X: swing0=%.3f swing90=%.3f",
				style, rep0.BoundsMax[0], rep90.BoundsMax[0])
		}
	}

	// Lit toggle switches emissive material radiance on/off.
	builtLit, _, err := mwcrBuildScene(mwcrOptions{
		Style: "american", Width: 2.2, Depth: 2.6, Height: 4.8, Swing: 0, Lit: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("lit=true: %v", err)
	}
	builtDark, _, err := mwcrBuildScene(mwcrOptions{
		Style: "american", Width: 2.2, Depth: 2.6, Height: 4.8, Swing: 0, Lit: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("lit=false: %v", err)
	}
	var litEm, darkEm float32
	for _, part := range builtLit.Drawables[0].Parts {
		if part.Material.Name == "watercrane_emissive" {
			litEm = part.Material.Emissive.X + part.Material.Emissive.Y + part.Material.Emissive.Z
		}
	}
	for _, part := range builtDark.Drawables[0].Parts {
		if part.Material.Name == "watercrane_emissive" {
			darkEm = part.Material.Emissive.X + part.Material.Emissive.Y + part.Material.Emissive.Z
		}
	}
	if litEm <= 0 || darkEm != 0 {
		t.Fatalf("expected emissive > 0 when lit=true and 0 when lit=false, got lit=%v dark=%v", litEm, darkEm)
	}
}

func TestMeshWaterCraneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCol := filepath.Join(dir, "watercrane_column.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "watercrane",
		"-style", "column",
		"-width", "2.4",
		"-depth", "2.8",
		"-height", "5.0",
		"-swing", "35",
		"-lit=true",
		"-seed", "9",
		"-json",
		"-o", outCol,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh watercrane column exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwcrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCol ||
		doc.Style != "column" || doc.Swing != 35 || !doc.Lit ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded crane, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCol)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for depot booster tank.
	outDepot := filepath.Join(dir, "watercrane_depot.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "watercrane",
		"-style", "depot",
		"-swing", "-30",
		"-lit=false",
		"-o", outDepot,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh watercrane depot exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDepot) ||
		!strings.Contains(stdout.String(), "style=depot") ||
		!strings.Contains(stdout.String(), "swing=-30.0") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWaterCraneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "watercrane"},
		{"gen", "mesh", "watercrane", "extra.glb", "-o", outPath},
		{"gen", "mesh", "watercrane", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "watercrane", "-width", "0", "-o", outPath},
		{"gen", "mesh", "watercrane", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "watercrane", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "watercrane", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "watercrane", "-swing", "NaN", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
