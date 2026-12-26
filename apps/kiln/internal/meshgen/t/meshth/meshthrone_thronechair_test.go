package meshth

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

func TestMeshThroneChairAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"royal", "iron", "dwarven"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mthrcOptions{
				Style: style,
				Dais:  true,
				Seed:  42,
			}
			built, rep, err := mthrcBuild(opts)
			if err != nil {
				t.Fatalf("mthrcBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, style)
			}
			if !rep.Dais {
				t.Fatalf("%s: expected Dais=true", style)
			}
			if rep.Submeshes != 7 {
				t.Fatalf("%s: expected 7 submeshes with dais, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
			}

			defW, defD, defH := mthrcDefaultDims(style, true)
			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-defW) > 1e-3 || math.Abs(gotD-defD) > 1e-3 || math.Abs(gotH-defH) > 1e-3 {
				t.Fatalf("%s: bounds dims=(%.4f, %.4f, %.4f) want (%.4f, %.4f, %.4f)",
					style, gotW, gotD, gotH, defW, defD, defH)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s: empty mesh", style, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: attribute length mismatch", style, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3", style, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d", style, part.Material.Name, i)
						}
					}
					for i, n := range m.Normals {
						l := mthrcLen(n)
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", style, part.Material.Name, i, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV at %d", style, part.Material.Name, i)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", style, part.Material.Name, idx, i, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshThroneChairDaisToggleAndDimensions(t *testing.T) {
	// Without dais: omits dais stone and runner carpet submeshes, still grounded at y=0.
	for _, style := range []string{"royal", "iron", "dwarven"} {
		_, noDaisRep, err := mthrcBuild(mthrcOptions{
			Style: style,
			Dais:  false,
			Seed:  7,
		})
		if err != nil {
			t.Fatalf("mthrcBuild(%s, dais=false): %v", style, err)
		}
		if noDaisRep.Dais {
			t.Fatalf("%s: expected Dais=false", style)
		}
		if noDaisRep.Submeshes != 5 {
			t.Fatalf("%s: expected 5 submeshes without dais, got %d (%v)", style, noDaisRep.Submeshes, noDaisRep.Materials)
		}
		if math.Abs(noDaisRep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s: no-dais throne not grounded: minY=%v", style, noDaisRep.BoundsMin[1])
		}
		defW, defD, defH := mthrcDefaultDims(style, false)
		gotW := noDaisRep.BoundsMax[0] - noDaisRep.BoundsMin[0]
		gotH := noDaisRep.BoundsMax[1] - noDaisRep.BoundsMin[1]
		gotD := noDaisRep.BoundsMax[2] - noDaisRep.BoundsMin[2]
		if math.Abs(gotW-defW) > 1e-3 || math.Abs(gotD-defD) > 1e-3 || math.Abs(gotH-defH) > 1e-3 {
			t.Fatalf("%s no-dais dims=(%.4f, %.4f, %.4f) want (%.4f, %.4f, %.4f)",
				style, gotW, gotD, gotH, defW, defD, defH)
		}
	}

	// Non-uniform custom dimensions preserve grounding and unit normals.
	built, scaledRep, err := mthrcBuild(mthrcOptions{
		Style:  "dwarven",
		Width:  3.40,
		Depth:  2.10,
		Height: 3.80,
		Dais:   true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("mthrcBuild scaled: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled throne not grounded: minY=%v", scaledRep.BoundsMin[1])
	}
	gotW := scaledRep.BoundsMax[0] - scaledRep.BoundsMin[0]
	gotH := scaledRep.BoundsMax[1] - scaledRep.BoundsMin[1]
	gotD := scaledRep.BoundsMax[2] - scaledRep.BoundsMin[2]
	if math.Abs(gotW-3.40) > 1e-3 || math.Abs(gotD-2.10) > 1e-3 || math.Abs(gotH-3.80) > 1e-3 {
		t.Fatalf("scaled dims mismatch: got (%.4f, %.4f, %.4f) want (3.40, 2.10, 3.80)", gotW, gotD, gotH)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for i, n := range part.Mesh.Normals {
				l := mthrcLen(n)
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("scaled part %s non-unit normal at %d (len=%v)", part.Material.Name, i, l)
				}
			}
		}
	}
}

func TestMeshThroneChairDeterminism(t *testing.T) {
	for _, style := range []string{"royal", "iron", "dwarven"} {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			outA := filepath.Join(dir, "a.glb")
			outB := filepath.Join(dir, "b.glb")
			outC := filepath.Join(dir, "c.glb")

			opts1 := mthrcOptions{Style: style, Dais: true, Seed: 99}
			opts2 := mthrcOptions{Style: style, Dais: true, Seed: 100}

			if _, err := mthrcWriteGLB(outA, opts1); err != nil {
				t.Fatalf("write a: %v", err)
			}
			if _, err := mthrcWriteGLB(outB, opts1); err != nil {
				t.Fatalf("write b: %v", err)
			}
			if _, err := mthrcWriteGLB(outC, opts2); err != nil {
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
				t.Fatalf("%s: expected deterministic identical GLB bytes for same seed", style)
			}
			if bytes.Equal(bytesA, bytesC) {
				t.Fatalf("%s: expected distinct GLB bytes for different seeds", style)
			}
		})
	}
}

func TestMeshThroneChairCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outIron := filepath.Join(dir, "iron.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "throne",
		"-style", "iron",
		"-width", "2.90",
		"-depth", "2.60",
		"-height", "3.50",
		"-dais=true",
		"-seed", "17",
		"-json",
		"-o", outIron,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh throne iron exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mthrcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outIron ||
		doc.Style != "iron" || !doc.Dais ||
		doc.Submeshes != 7 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outIron)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for royal style without dais.
	outRoyal := filepath.Join(dir, "royal.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "throne",
		"-style", "tufted-royal",
		"-dais=false",
		"-o", outRoyal,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh throne royal exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRoyal) ||
		!strings.Contains(stdout.String(), "style=tufted-royal") ||
		!strings.Contains(stdout.String(), "dais=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshThroneChairCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "throne", "-style", "tufted-royal"},
		{"gen", "mesh", "throne", "-style", "tufted-royal", "-o", outPath, "extra"},
		{"gen", "mesh", "throne", "-o", outPath, "-style", "elven"},
		{"gen", "mesh", "throne", "-style", "tufted-royal", "-o", outPath, "-width", "-1"},
		{"gen", "mesh", "throne", "-style", "tufted-royal", "-o", outPath, "-width", "0.05"},
		{"gen", "mesh", "throne", "-style", "tufted-royal", "-o", outPath, "-depth", "99"},
		{"gen", "mesh", "throne", "-style", "tufted-royal", "-o", outPath, "-height", "0.05"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (stderr=%s)", args, code, stderr.String())
		}
	}
}
