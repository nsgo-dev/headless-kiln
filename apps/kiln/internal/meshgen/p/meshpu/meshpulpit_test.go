package meshpu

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

func TestMeshPulpitAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"cathedral", "gothic", "rostrum"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mplptOptions{
				Style: style,
				Book:  true,
				Lit:   true,
				Seed:  42,
			}
			built, rep, err := mplptBuild(opts)
			if err != nil {
				t.Fatalf("mplptBuild(%s): %v", style, err)
			}
			if rep.Style != style {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, style)
			}
			if !rep.Book || !rep.Lit || !rep.HasEmissive {
				t.Fatalf("%s: expected Book=true, Lit=true, HasEmissive=true, got %+v", style, rep)
			}
			if rep.Submeshes != 8 {
				t.Fatalf("%s: expected 8 submeshes when book & lit enabled, got %d (%v)", style, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", style, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s: expected grounded minY=0, got %v", style, rep.BoundsMin[1])
			}

			defW, defD, defH := mplptDefaultDims(style)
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
						l := mplptLen(n)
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

func TestMeshPulpitBookLitAndDimensions(t *testing.T) {
	// Disabling -lit omits wax/diffuser and emissive glow submeshes.
	_, unlitRep, err := mplptBuild(mplptOptions{
		Style: "gothic",
		Book:  true,
		Lit:   false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mplptBuild unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}
	if unlitRep.Submeshes != 6 {
		t.Fatalf("expected 6 submeshes when book=true lit=false, got %d (%v)", unlitRep.Submeshes, unlitRep.Materials)
	}

	// Disabling -book omits leather and parchment submeshes.
	_, noBookRep, err := mplptBuild(mplptOptions{
		Style: "cathedral",
		Book:  false,
		Lit:   true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mplptBuild no-book: %v", err)
	}
	if !noBookRep.HasEmissive {
		t.Fatalf("expected HasEmissive=true when -lit=true")
	}
	if noBookRep.Submeshes != 6 {
		t.Fatalf("expected 6 submeshes when book=false lit=true, got %d (%v)", noBookRep.Submeshes, noBookRep.Materials)
	}

	// Disabling both -book and -lit keeps the 4 architectural materials.
	_, bareRep, err := mplptBuild(mplptOptions{
		Style: "rostrum",
		Book:  false,
		Lit:   false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mplptBuild bare: %v", err)
	}
	if bareRep.HasEmissive || bareRep.Submeshes != 4 {
		t.Fatalf("expected 4 non-emissive submeshes when book=false lit=false, got %d emissive=%t (%v)",
			bareRep.Submeshes, bareRep.HasEmissive, bareRep.Materials)
	}

	// Non-uniform custom dimensions preserve grounding and unit normals.
	built, scaledRep, err := mplptBuild(mplptOptions{
		Style:  "rostrum",
		Width:  2.20,
		Depth:  1.65,
		Height: 2.05,
		Book:   true,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("mplptBuild scaled: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled pulpit not grounded: minY=%v", scaledRep.BoundsMin[1])
	}
	gotW := scaledRep.BoundsMax[0] - scaledRep.BoundsMin[0]
	gotH := scaledRep.BoundsMax[1] - scaledRep.BoundsMin[1]
	gotD := scaledRep.BoundsMax[2] - scaledRep.BoundsMin[2]
	if math.Abs(gotW-2.20) > 1e-3 || math.Abs(gotD-1.65) > 1e-3 || math.Abs(gotH-2.05) > 1e-3 {
		t.Fatalf("scaled dims mismatch: got (%.4f, %.4f, %.4f) want (2.20, 1.65, 2.05)", gotW, gotD, gotH)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			for i, n := range part.Mesh.Normals {
				l := mplptLen(n)
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("scaled part %s non-unit normal at %d (len=%v)", part.Material.Name, i, l)
				}
			}
		}
	}
}

func TestMeshPulpitDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts1 := mplptOptions{Style: "cathedral", Book: true, Lit: true, Seed: 99}
	opts2 := mplptOptions{Style: "cathedral", Book: true, Lit: true, Seed: 100}

	if _, err := mplptWriteGLB(outA, opts1); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if _, err := mplptWriteGLB(outB, opts1); err != nil {
		t.Fatalf("write b: %v", err)
	}
	if _, err := mplptWriteGLB(outC, opts2); err != nil {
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

func TestMeshPulpitCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCathedral := filepath.Join(dir, "cathedral.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pulpit",
		"-style", "cathedral",
		"-width", "2.25",
		"-depth", "2.05",
		"-height", "4.00",
		"-book=true",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outCathedral,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pulpit cathedral exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mplptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCathedral ||
		doc.Style != "cathedral" || !doc.Book || !doc.Lit || !doc.HasEmissive ||
		doc.Submeshes != 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outCathedral)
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

	// Plain text run for gothic style.
	outGothic := filepath.Join(dir, "gothic.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pulpit",
		"-style", "gothic",
		"-book=false",
		"-lit=false",
		"-o", outGothic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pulpit gothic exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGothic) ||
		!strings.Contains(stdout.String(), "style=gothic") ||
		!strings.Contains(stdout.String(), "book=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify rostrum GLB loads cleanly as well.
	outRostrum := filepath.Join(dir, "rostrum.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pulpit",
		"-style", "rostrum",
		"-o", outRostrum,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pulpit rostrum exit %d, stderr=%s", code, stderr.String())
	}
	rostrumData, err := os.ReadFile(outRostrum)
	if err != nil {
		t.Fatalf("read rostrum glb: %v", err)
	}
	if _, err := gltf.Load(rostrumData, nil); err != nil {
		t.Fatalf("gltf.Load rostrum failed: %v", err)
	}
}

func TestMeshPulpitCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pulpit"},
		{"gen", "mesh", "pulpit", "-o", outPath, "extra"},
		{"gen", "mesh", "pulpit", "-o", outPath, "-style", "baroque"},
		{"gen", "mesh", "pulpit", "-o", outPath, "-width", "-1"},
		{"gen", "mesh", "pulpit", "-o", outPath, "-depth", "0.05"},
		{"gen", "mesh", "pulpit", "-o", outPath, "-height", "99"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
