package meshpr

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

func TestMeshPrinterOfficeAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"copier", "copier-jammed", "plotter", "dotmatrix", "desktop", "shredder"}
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
					for i := 0; i < len(idx); i += 3 {
						a, b, c := pos[idx[i]], pos[idx[i+1]], pos[idx[i+2]]
						ux, uy, uz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
						vx, vy, vz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
						cx, cy, cz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
						if math.Sqrt(cx*cx+cy*cy+cz*cz)*0.5 < 1e-12 {
							t.Fatalf("%s/%s: degenerate triangle %d", name, part.Material.Name, i/3)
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
		"gen", "mesh", "printeroffice",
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
	if !doc.OK || doc.Command != "gen" || doc.Output != outCopier ||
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
		"gen", "mesh", "printeroffice",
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
	if code := Run([]string{"gen", "mesh", "printeroffice", "-h"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshprinteroffice -h exit %d, stderr=%s", code, stderr.String())
	}
}

func TestMeshPrinterOfficeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "printeroffice"},
		{"gen", "mesh", "printeroffice", "extra.glb", "-out", outPath},
		{"gen", "mesh", "printeroffice", "-style", "laserjet", "-out", outPath},
		{"gen", "mesh", "printeroffice", "-style", "jammed", "-out", outPath},
		{"gen", "mesh", "printeroffice", "-style", "copier_jammed", "-out", outPath},
		{"gen", "mesh", "printeroffice", "-material", "marble", "-out", outPath},
		{"gen", "mesh", "printeroffice", "-width", "0", "-out", outPath},
		{"gen", "mesh", "printeroffice", "-depth", "-0.5", "-out", outPath},
		{"gen", "mesh", "printeroffice", "-height", "99", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%q)", args, ExitUsage, code, stderr.String())
		}
	}
}

// mprntOpenParts names the parts whose welded edges are not all shared by an even number of triangles.
func mprntOpenParts(t *testing.T, opts mprntOptions) map[string]bool {
	t.Helper()
	built, _, err := mprntBuild(opts)
	if err != nil {
		t.Fatalf("mprntBuild(%+v): %v", opts, err)
	}
	type key [3]int64
	q := func(v float32) int64 { return int64(math.Round(float64(v) * 1e5)) }
	open := map[string]bool{}
	for _, part := range built.Drawables[0].Parts {
		pos := part.Mesh.Positions
		weld := func(i uint32) key { return key{q(pos[i].X), q(pos[i].Y), q(pos[i].Z)} }
		edges := map[[2]key]int{}
		idx := part.Mesh.Indices
		for i := 0; i < len(idx); i += 3 {
			for e := 0; e < 3; e++ {
				a, b := weld(idx[i+e]), weld(idx[i+(e+1)%3])
				if b[0] < a[0] || (b[0] == a[0] && (b[1] < a[1] || (b[1] == a[1] && b[2] < a[2]))) {
					a, b = b, a
				}
				edges[[2]key{a, b}]++
			}
		}
		for _, n := range edges {
			if n%2 != 0 {
				open[part.Material.Name] = true
				break
			}
		}
	}
	return open
}

func TestMeshPrinterOfficeNewStylesClosedParts(t *testing.T) {
	for _, open := range []bool{false, true} {
		for _, style := range []string{"desktop", "shredder"} {
			if parts := mprntOpenParts(t, mprntOptions{Style: style, Open: open, Lit: true, Paper: true, Seed: 4}); len(parts) != 0 {
				t.Fatalf("%s open=%t: expected every part closed, open parts %v", style, open, parts)
			}
		}
		// The jammed copier reuses the copier chassis, so it must stay closed wherever the copier is.
		base := mprntOpenParts(t, mprntOptions{Style: "copier", Open: open, Lit: true, Paper: true, Seed: 4})
		jam := mprntOpenParts(t, mprntOptions{Style: "copier-jammed", Open: open, Lit: true, Paper: true, Seed: 4})
		for name := range jam {
			if !base[name] {
				t.Fatalf("copier-jammed open=%t: part %s is open but closed on the copier", open, name)
			}
		}
	}
}

func TestMeshPrinterOfficeNewStylesFlags(t *testing.T) {
	dir := t.TempDir()
	glb := func(name string, opts mprntOptions) []byte {
		t.Helper()
		out := filepath.Join(dir, name+".glb")
		if _, err := mprntWriteGLB(out, opts); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := gltf.Load(data, nil); err != nil {
			t.Fatalf("%s: gltf.Load: %v", name, err)
		}
		return data
	}
	build := func(opts mprntOptions) mprntReport {
		t.Helper()
		_, rep, err := mprntBuild(opts)
		if err != nil {
			t.Fatalf("mprntBuild(%+v): %v", opts, err)
		}
		return rep
	}

	for _, style := range []string{"copier-jammed", "desktop", "shredder"} {
		opts := mprntOptions{Style: style, Open: true, Lit: true, Paper: true, Seed: 11}
		a := glb(style+"_a", opts)
		if !bytes.Equal(a, glb(style+"_b", opts)) {
			t.Fatalf("%s: expected deterministic GLB for identical options", style)
		}
		opts.Seed = 12
		if bytes.Equal(a, glb(style+"_seed", opts)) {
			t.Fatalf("%s: expected -seed to vary the paper layout", style)
		}

		if build(mprntOptions{Style: style, Lit: false, Paper: true, Seed: 1}).HasEmissive {
			t.Fatalf("%s: expected HasEmissive=false when lit=false", style)
		}
		noPaper := build(mprntOptions{Style: style, Lit: true, Paper: false, Seed: 5})
		withPaper := build(mprntOptions{Style: style, Lit: true, Paper: true, Seed: 5})
		if withPaper.Triangles <= noPaper.Triangles {
			t.Fatalf("%s: expected paper=true to add triangles: without=%d with=%d", style, noPaper.Triangles, withPaper.Triangles)
		}

		small := build(mprntOptions{Style: style, Width: 0.4, Depth: 0.4, Height: 0.6, Seed: 1})
		large := build(mprntOptions{Style: style, Width: 1.0, Depth: 0.8, Height: 1.4, Seed: 1})
		if large.BoundsMax[0]-large.BoundsMin[0] <= (small.BoundsMax[0]-small.BoundsMin[0])*1.5 || math.Abs(large.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s: expected scaled grounded bounds: small=%+v large=%+v", style, small, large)
		}
	}

	// Open lifts the desktop and jammed copier lids and slides the shredder bin forward.
	for _, style := range []string{"copier-jammed", "desktop"} {
		closed := build(mprntOptions{Style: style, Lit: true, Paper: true, Seed: 3})
		opened := build(mprntOptions{Style: style, Open: true, Lit: true, Paper: true, Seed: 3})
		if opened.BoundsMax[1] <= closed.BoundsMax[1] {
			t.Fatalf("%s: expected open lid to raise maxY: closed=%.4f open=%.4f", style, closed.BoundsMax[1], opened.BoundsMax[1])
		}
	}
	closed := build(mprntOptions{Style: "shredder", Lit: true, Paper: false, Seed: 3})
	opened := build(mprntOptions{Style: "shredder", Open: true, Lit: true, Paper: false, Seed: 3})
	if opened.Vertices != closed.Vertices || opened.BoundsMax[2] <= closed.BoundsMax[2] {
		t.Fatalf("shredder: expected open to slide the bin forward: closed=%+v open=%+v", closed, opened)
	}

	// The jam adds geometry to the copier it is built from.
	copier := build(mprntOptions{Style: "copier", Lit: true, Paper: true, Seed: 8})
	jammed := build(mprntOptions{Style: "copier-jammed", Lit: true, Paper: true, Seed: 8})
	if jammed.Triangles <= copier.Triangles || jammed.Material != "office" {
		t.Fatalf("copier-jammed: expected extra jam geometry on the office copier: copier=%+v jammed=%+v", copier, jammed)
	}
	if rep := build(mprntOptions{Style: "shredder", Seed: 1}); rep.Material != "charcoal" {
		t.Fatalf("shredder: expected charcoal default material, got %s", rep.Material)
	}

	var stdout, stderr bytes.Buffer
	out := filepath.Join(dir, "cli_desktop.glb")
	if code := Run([]string{"gen", "mesh", "printeroffice", "-style", "desktop", "-out", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshprinteroffice desktop exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=desktop") || !strings.Contains(stdout.String(), "material=office") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}
