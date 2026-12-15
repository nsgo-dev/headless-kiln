package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

func TestMeshPrinterOfficeAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"copier", "plotter", "dotmatrix"}
	for _, style := range styles {
		for _, open := range []bool{false, true} {
			name := style
			if open {
				name += "_open"
			}
			t.Run(name, func(t *testing.T) {
				built, rep, err := mprntBuild(mprntOptions{
					Style: style,
					Open:  open,
					Lit:   true,
					Paper: true,
					Seed:  42,
				})
				if err != nil {
					t.Fatalf("mprntBuild(%s): %v", name, err)
				}
				if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 7 {
					t.Fatalf("unexpected report for %s: %+v", name, rep)
				}
				if math.Abs(rep.BoundsMin[1]) > 1e-4 {
					t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", name, rep.BoundsMin)
				}
				if !rep.HasEmissive {
					t.Fatalf("%s: expected HasEmissive=true when lit=true", name)
				}
				if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
					t.Fatalf("%s: drawable/parts mismatch", name)
				}

				for _, part := range built.Drawables[0].Parts {
					pos := part.Mesh.Positions
					nrm := part.Mesh.Normals
					uvs := part.Mesh.UVs
					idx := part.Mesh.Indices
					if len(pos) == 0 || len(pos) != len(nrm) || len(pos) != len(uvs) {
						t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uvs=%d",
							name, part.Material.Name, len(pos), len(nrm), len(uvs))
					}
					if len(idx) == 0 || len(idx)%3 != 0 {
						t.Fatalf("%s/%s: invalid index count %d", name, part.Material.Name, len(idx))
					}
					for i, p := range pos {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s/%s: non-finite position at %d: %+v", name, part.Material.Name, i, p)
						}
						n := nrm[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", name, part.Material.Name, i, nl, n)
						}
					}
					for _, k := range idx {
						if int(k) >= len(pos) {
							t.Fatalf("%s/%s: index %d out of range %d", name, part.Material.Name, k, len(pos))
						}
					}
				}
			})
		}
	}
}

func TestMeshPrinterOfficeFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical options yield byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mprntOptions{
		Style:    "copier",
		Material: "office",
		Width:    0.72,
		Depth:    0.74,
		Height:   1.18,
		Open:     true,
		Lit:      true,
		Paper:    true,
		Seed:     99,
	}
	if _, err := mprntWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mprntWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output for identical options")
	}

	// Unlit disables emissive flag.
	_, unlitRep, err := mprntBuild(mprntOptions{
		Style: "plotter",
		Lit:   false,
		Paper: true,
		Seed:  1,
	})
	if err != nil {
		t.Fatalf("mprntBuild unlit: %v", err)
	}
	if unlitRep.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	// Open lifts the lid/hood upward on copier and plotter.
	for _, style := range []string{"copier", "plotter"} {
		_, closedRep, err := mprntBuild(mprntOptions{Style: style, Open: false, Lit: true, Paper: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s closed: %v", style, err)
		}
		_, openRep, err := mprntBuild(mprntOptions{Style: style, Open: true, Lit: true, Paper: true, Seed: 3})
		if err != nil {
			t.Fatalf("%s open: %v", style, err)
		}
		if openRep.BoundsMax[1] <= closedRep.BoundsMax[1] {
			t.Fatalf("%s: expected open lid to raise maxY: closed=%.4f open=%.4f", style, closedRep.BoundsMax[1], openRep.BoundsMax[1])
		}
	}

	// Paper flag adds triangles for all styles.
	for _, style := range []string{"copier", "plotter", "dotmatrix"} {
		_, noPaper, err := mprntBuild(mprntOptions{Style: style, Paper: false, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s no paper: %v", style, err)
		}
		_, withPaper, err := mprntBuild(mprntOptions{Style: style, Paper: true, Lit: true, Seed: 5})
		if err != nil {
			t.Fatalf("%s with paper: %v", style, err)
		}
		if withPaper.Triangles <= noPaper.Triangles {
			t.Fatalf("%s: expected paper=true to add triangles: without=%d with=%d", style, noPaper.Triangles, withPaper.Triangles)
		}
	}

	// Custom dimensions expand bounds while staying grounded.
	_, repSmall, err := mprntBuild(mprntOptions{Style: "dotmatrix", Width: 0.50, Depth: 0.38, Height: 0.22, Paper: false, Seed: 1})
	if err != nil {
		t.Fatalf("small dotmatrix: %v", err)
	}
	_, repLarge, err := mprntBuild(mprntOptions{Style: "dotmatrix", Width: 0.90, Depth: 0.62, Height: 0.40, Paper: false, Seed: 1})
	if err != nil {
		t.Fatalf("large dotmatrix: %v", err)
	}
	wSmall := repSmall.BoundsMax[0] - repSmall.BoundsMin[0]
	wLarge := repLarge.BoundsMax[0] - repLarge.BoundsMin[0]
	if wLarge <= wSmall*1.5 || math.Abs(repLarge.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected scaled grounded bounds: wSmall=%.4f wLarge=%.4f minY=%.4f", wSmall, wLarge, repLarge.BoundsMin[1])
	}

	// All material presets build cleanly.
	materials := []string{"office", "charcoal", "beige", "industrial", "cleanroom"}
	for _, mat := range materials {
		if _, _, err := mprntBuild(mprntOptions{Style: "copier", Material: mat, Lit: true, Paper: true, Seed: 2}); err != nil {
			t.Fatalf("material %s failed: %v", mat, err)
		}
	}
}

func TestMeshPrinterOfficeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCopier := filepath.Join(dir, "copier.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshprinteroffice",
		"-style", "copier",
		"-material", "cleanroom",
		"-width", "0.70",
		"-depth", "0.72",
		"-height", "1.15",
		"-open=true",
		"-lit=true",
		"-paper=true",
		"-seed", "7",
		"-json",
		"-out", outCopier,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshprinteroffice copier exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mprntResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshprinteroffice" || doc.Output != outCopier ||
		doc.Style != "copier" || doc.Material != "cleanroom" || !doc.Open || !doc.Lit || !doc.Paper ||
		!doc.HasEmissive || doc.Submeshes < 8 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outCopier)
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

	// Plain text run for plotter.
	outPlotter := filepath.Join(dir, "plotter.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshprinteroffice",
		"-style", "plotter",
		"-lit=false",
		"-out", outPlotter,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshprinteroffice plotter exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlotter) || !strings.Contains(stdout.String(), "style=plotter") || !strings.Contains(stdout.String(), "material=charcoal") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Verify -h remains reserved for help.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshprinteroffice", "-h"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshprinteroffice -h exit %d, stderr=%s", code, stderr.String())
	}
}

func TestMeshPrinterOfficeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshprinteroffice"},
		{"meshprinteroffice", "extra.glb", "-out", outPath},
		{"meshprinteroffice", "-style", "laserjet", "-out", outPath},
		{"meshprinteroffice", "-material", "marble", "-out", outPath},
		{"meshprinteroffice", "-width", "0", "-out", outPath},
		{"meshprinteroffice", "-depth", "-0.5", "-out", outPath},
		{"meshprinteroffice", "-height", "99", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%q)", args, ExitUsage, code, stderr.String())
		}
	}
}
