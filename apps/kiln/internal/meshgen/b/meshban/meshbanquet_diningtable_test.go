package meshban

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshDiningTableAllStylesAndValidity(t *testing.T) {
	styles := []string{"medieval", "victorian", "tavern"}
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			w, d, h := mdnngDefaultDims(style)
			built, rep, err := mdnngBuild(mdnngOptions{
				Style:    style,
				Width:    w,
				Depth:    d,
				Height:   h,
				Settings: true,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mdnngBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected report for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded BoundsMin[1]=0, got %v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= h {
				t.Fatalf("%s: expected BoundsMax[1] > tabletop height %.2f with candelabra, got %.3f", style, h, rep.BoundsMax[1])
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when settings=true and lit=true", style)
			}
			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s: drawable/parts mismatch", style)
			}

			for _, part := range built.Drawables[0].Parts {
				pos := part.Mesh.Positions
				nrm := part.Mesh.Normals
				uvs := part.Mesh.UVs
				idx := part.Mesh.Indices
				if len(pos) == 0 || len(pos) != len(nrm) || len(pos) != len(uvs) {
					t.Fatalf("%s/%s: attribute length mismatch pos=%d nrm=%d uvs=%d",
						style, part.Material.Name, len(pos), len(nrm), len(uvs))
				}
				if len(idx) == 0 || len(idx)%3 != 0 {
					t.Fatalf("%s/%s: invalid index count %d", style, part.Material.Name, len(idx))
				}
				for i, p := range pos {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s/%s: non-finite position at %d: %+v", style, part.Material.Name, i, p)
					}
					n := nrm[i]
					nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
						t.Fatalf("%s/%s: non-unit normal at %d: len=%v (%+v)", style, part.Material.Name, i, nl, n)
					}
					uv := uvs[i]
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, part.Material.Name, i, uv)
					}
				}
				for _, k := range idx {
					if int(k) >= len(pos) {
						t.Fatalf("%s/%s: index %d out of range %d", style, part.Material.Name, k, len(pos))
					}
				}
			}
		})
	}
}

func TestMeshDiningTableSettingsLitDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-for-byte identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	w, d, h := mdnngDefaultDims("medieval")
	opts := mdnngOptions{
		Style:    "medieval",
		Width:    w,
		Depth:    d,
		Height:   h,
		Settings: true,
		Lit:      true,
		Seed:     99,
	}
	if _, err := mdnngWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdnngWriteGLB(outB, opts); err != nil {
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

	// Verify -settings=false and -lit=false behavior across all 3 styles.
	for _, style := range []string{"medieval", "victorian", "tavern"} {
		sw, sd, sh := mdnngDefaultDims(style)

		_, repFull, err := mdnngBuild(mdnngOptions{
			Style: style, Width: sw, Depth: sd, Height: sh,
			Settings: true, Lit: true, Seed: 7,
		})
		if err != nil {
			t.Fatalf("mdnngBuild(%s, full): %v", style, err)
		}

		_, repUnlit, err := mdnngBuild(mdnngOptions{
			Style: style, Width: sw, Depth: sd, Height: sh,
			Settings: true, Lit: false, Seed: 7,
		})
		if err != nil {
			t.Fatalf("mdnngBuild(%s, unlit): %v", style, err)
		}
		if repUnlit.HasEmissive {
			t.Fatalf("%s: expected HasEmissive=false when lit=false", style)
		}

		_, repBare, err := mdnngBuild(mdnngOptions{
			Style: style, Width: sw, Depth: sd, Height: sh,
			Settings: false, Lit: true, Seed: 7,
		})
		if err != nil {
			t.Fatalf("mdnngBuild(%s, bare): %v", style, err)
		}
		if repBare.HasEmissive {
			t.Fatalf("%s: expected HasEmissive=false when settings=false", style)
		}
		if repBare.Triangles >= repFull.Triangles {
			t.Fatalf("%s: expected bare table tris (%d) < dressed table tris (%d)", style, repBare.Triangles, repFull.Triangles)
		}
		if math.Abs(repBare.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s: expected bare table grounded at y=0, got %v", style, repBare.BoundsMin)
		}
	}

	// Custom dimensions expand the resulting geometry bounds.
	_, repCustom, err := mdnngBuild(mdnngOptions{
		Style: "medieval", Width: 4.0, Depth: 1.4, Height: 0.90,
		Settings: false, Lit: false, Seed: 3,
	})
	if err != nil {
		t.Fatalf("mdnngBuild custom: %v", err)
	}
	gotW := repCustom.BoundsMax[0] - repCustom.BoundsMin[0]
	gotD := repCustom.BoundsMax[2] - repCustom.BoundsMin[2]
	if gotW < 3.9 || gotD < 1.35 || repCustom.BoundsMax[1] < 0.88 {
		t.Fatalf("custom dimensions not reflected in bounds: min=%v max=%v", repCustom.BoundsMin, repCustom.BoundsMax)
	}
}

func TestMeshDiningTableCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMedieval := filepath.Join(dir, "medieval.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mdnngCommand}, []string{
		"gen", "mesh", "banquet",
		"-style", "medieval",
		"-width", "3.0",
		"-depth", "1.1",
		"-height", "0.80",
		"-settings=true",
		"-lit=true",
		"-seed", "11",
		"-json",
		"-o", outMedieval,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh banquet medieval exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdnngResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMedieval ||
		doc.Style != "medieval" || !doc.Settings || !doc.Lit || !doc.HasEmissive ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 8 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outMedieval)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for Victorian formal mahogany table.
	outVictorian := filepath.Join(dir, "victorian.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mdnngCommand}, []string{
		"gen", "mesh", "banquet",
		"-style", "victorian",
		"-o", outVictorian,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh banquet victorian exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outVictorian) || !strings.Contains(stdout.String(), "style=victorian") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Plain text run for Tavern table with benches & tankards, unlit.
	outTavern := filepath.Join(dir, "tavern.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mdnngCommand}, []string{
		"gen", "mesh", "banquet",
		"-style", "tavern",
		"-lit=false",
		"-o", outTavern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh banquet tavern exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outTavern) || !strings.Contains(stdout.String(), "style=tavern") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDiningTableCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "banquet"},
		{"gen", "mesh", "banquet", "extra.glb", "-o", outPath},
		{"gen", "mesh", "banquet", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "banquet", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "banquet", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "banquet", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mdnngCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
