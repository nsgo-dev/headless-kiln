package meshwo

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

func TestMeshWoodstoveAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"potbelly", "range", "nordic"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mwdsOptions{
				Style: style,
				Lit:   true,
				Seed:  42,
			}
			built, rep, err := mwdsBuild(opts)
			if err != nil {
				t.Fatalf("mwdsBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, style)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit", style)
			}
			if rep.Submeshes != 8 {
				t.Fatalf("%s: expected 8 submeshes when lit, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
			}

			defW, defD, defH := mwdsDefaultDims(style)
			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-defW) > 1e-3 || math.Abs(gotH-defH) > 1e-3 || math.Abs(gotD-defD) > 1e-3 {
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
						l := mwdsLen(n)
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

func TestMeshWoodstoveLitAndDimensions(t *testing.T) {
	// Unlit omits firebox_glow emissive submesh.
	_, unlitRep, err := mwdsBuild(mwdsOptions{
		Style: "nordic",
		Lit:   false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mwdsBuild unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when unlit")
	}
	if unlitRep.Submeshes != 7 {
		t.Fatalf("expected 7 submeshes when unlit, got %d (%v)", unlitRep.Submeshes, unlitRep.Materials)
	}

	// Non-uniform custom dimensions preserve grounding and unit normals.
	built, scaledRep, err := mwdsBuild(mwdsOptions{
		Style:  "range",
		Width:  1.80,
		Depth:  0.95,
		Height: 2.20,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("mwdsBuild scaled: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled stove not grounded: minY=%v", scaledRep.BoundsMin[1])
	}
	gotW := scaledRep.BoundsMax[0] - scaledRep.BoundsMin[0]
	gotH := scaledRep.BoundsMax[1] - scaledRep.BoundsMin[1]
	gotD := scaledRep.BoundsMax[2] - scaledRep.BoundsMin[2]
	if math.Abs(gotW-1.80) > 1e-3 || math.Abs(gotD-0.95) > 1e-3 || math.Abs(gotH-2.20) > 1e-3 {
		t.Fatalf("scaled dims mismatch: got (%.4f, %.4f, %.4f) want (1.80, 0.95, 2.20)", gotW, gotD, gotH)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for i, n := range part.Mesh.Normals {
				l := mwdsLen(n)
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("scaled part %s non-unit normal at %d (len=%v)", part.Material.Name, i, l)
				}
			}
		}
	}
}

func TestMeshWoodstoveDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts1 := mwdsOptions{Style: "potbelly", Lit: true, Seed: 99}
	opts2 := mwdsOptions{Style: "potbelly", Lit: true, Seed: 100}

	if _, err := mwdsWriteGLB(outA, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mwdsWriteGLB(outB, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	if _, err := mwdsWriteGLB(outC, opts2); err != nil {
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

func TestMeshWoodstoveCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outNordic := filepath.Join(dir, "nordic.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "woodstove",
		"-style", "nordic",
		"-width", "0.85",
		"-depth", "0.72",
		"-height", "2.15",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outNordic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh woodstove nordic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwdsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outNordic ||
		doc.Style != "nordic" || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outNordic)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 8 {
		t.Fatalf("expected 8 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for range style.
	outRange := filepath.Join(dir, "range.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "woodstove",
		"-style", "range",
		"-lit=false",
		"-o", outRange,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh woodstove range exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRange) ||
		!strings.Contains(stdout.String(), "style=range") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWoodstoveCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "woodstove"},
		{"gen", "mesh", "woodstove", "extra.glb", "-o", outPath},
		{"gen", "mesh", "woodstove", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "woodstove", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "woodstove", "-depth", "0.01", "-o", outPath},
		{"gen", "mesh", "woodstove", "-height", "999", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
