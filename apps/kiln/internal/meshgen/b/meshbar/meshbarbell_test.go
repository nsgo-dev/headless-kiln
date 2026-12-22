package meshbar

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

func TestMeshBarbellAllPresets(t *testing.T) {
	presets := []string{"olympic", "platform", "dumbbellrack", "kettlebell", "platetree", "curlbar"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mbrbDefaultOptions()
			opts.Preset = preset
			built, rep, err := mbrbBuild(opts)
			if err != nil {
				t.Fatalf("mbrbBuild(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
				t.Fatalf("unexpected report for %s: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded on y=0: BoundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.1 {
				t.Fatalf("%s height too small: BoundsMax=%v", preset, rep.BoundsMax)
			}

			if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) != rep.Submeshes {
				t.Fatalf("%s unexpected drawable parts count", preset)
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("%s invalid mesh part %s", preset, part.Material.Name)
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("%s mismatched vertex attribute lengths in %s", preset, part.Material.Name)
				}
				for i, p := range m.Positions {
					if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
						math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
						math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
						t.Fatalf("%s non-finite position at %d in %s", preset, i, part.Material.Name)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("%s non-unit normal at %d in %s: len=%v", preset, i, part.Material.Name, l)
					}
				}
				vCount := uint32(len(m.Positions))
				for _, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("%s index %d out of range (%d) in %s", preset, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshBarbellFlagsAndMaterials(t *testing.T) {
	// Bumper styles produce expected material slots.
	for _, tc := range []struct {
		bumper  string
		wantMat string
	}{
		{"competition", "barbell_red"},
		{"black", "barbell_rubber"},
		{"iron", "barbell_iron"},
		{"chrome", "barbell_chrome"},
	} {
		opts := mbrbDefaultOptions()
		opts.Preset = "olympic"
		opts.Bumper = tc.bumper
		_, rep, err := mbrbBuild(opts)
		if err != nil {
			t.Fatalf("bumper %s failed: %v", tc.bumper, err)
		}
		if !slices.Contains(rep.Materials, tc.wantMat) {
			t.Fatalf("bumper %s missing expected material %s (got %v)", tc.bumper, tc.wantMat, rep.Materials)
		}
	}

	// Plates flag increases geometry.
	o1 := mbrbDefaultOptions()
	o1.Plates = 1
	_, r1, err := mbrbBuild(o1)
	if err != nil {
		t.Fatalf("plates=1: %v", err)
	}
	o6 := mbrbDefaultOptions()
	o6.Plates = 6
	_, r6, err := mbrbBuild(o6)
	if err != nil {
		t.Fatalf("plates=6: %v", err)
	}
	if r6.Triangles <= r1.Triangles {
		t.Fatalf("expected plates=6 (%d tris) > plates=1 (%d tris)", r6.Triangles, r1.Triangles)
	}

	// Scale flag scales dimensions while staying grounded on y=0.
	oScale := mbrbDefaultOptions()
	oScale.Scale = 2.0
	_, rBase, _ := mbrbBuild(mbrbDefaultOptions())
	_, rScaled, err := mbrbBuild(oScale)
	if err != nil {
		t.Fatalf("scale=2: %v", err)
	}
	if math.Abs(rScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", rScaled.BoundsMin)
	}
	if math.Abs(rScaled.BoundsMax[1]-rBase.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", rBase.BoundsMax[1]*2.0, rScaled.BoundsMax[1])
	}

	// Chalk flag adds chalk stand and barbell_chalk material.
	oChalk := mbrbDefaultOptions()
	oChalk.Chalk = true
	_, rChalk, err := mbrbBuild(oChalk)
	if err != nil {
		t.Fatalf("chalk=true: %v", err)
	}
	if !rChalk.Chalk || !slices.Contains(rChalk.Materials, "barbell_chalk") {
		t.Fatalf("expected barbell_chalk material when -chalk is true: %+v", rChalk)
	}
	if rChalk.Triangles <= rBase.Triangles {
		t.Fatalf("expected chalk stand to add triangles: base=%d chalk=%d", rBase.Triangles, rChalk.Triangles)
	}

	// Dumbbells count scales geometry on dumbbellrack.
	d2 := mbrbDefaultOptions()
	d2.Preset = "dumbbellrack"
	d2.Dumbbells = 2
	_, rd2, _ := mbrbBuild(d2)
	d8 := mbrbDefaultOptions()
	d8.Preset = "dumbbellrack"
	d8.Dumbbells = 8
	_, rd8, _ := mbrbBuild(d8)
	if rd8.Triangles <= rd2.Triangles {
		t.Fatalf("expected dumbbells=8 (%d) > dumbbells=2 (%d)", rd8.Triangles, rd2.Triangles)
	}

	// Kettlebells count scales geometry on kettlebell.
	k2 := mbrbDefaultOptions()
	k2.Preset = "kettlebell"
	k2.Kettlebells = 2
	_, rk2, _ := mbrbBuild(k2)
	k10 := mbrbDefaultOptions()
	k10.Preset = "kettlebell"
	k10.Kettlebells = 10
	_, rk10, _ := mbrbBuild(k10)
	if rk10.Triangles <= rk2.Triangles {
		t.Fatalf("expected kettlebells=10 (%d) > kettlebells=2 (%d)", rk10.Triangles, rk2.Triangles)
	}
}

func TestMeshBarbellDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mbrbDefaultOptions()
	opts.Preset = "platform"
	opts.Plates = 4
	opts.Seed = 42

	if _, err := mbrbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mbrbWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output, got differing bytes (%d vs %d)", len(bytesA), len(bytesB))
	}
}

func TestMeshBarbellCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPlatform := filepath.Join(dir, "platform.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "barbell",
		"-preset", "platform",
		"-scale", "1.0",
		"-plates", "4",
		"-bumper", "competition",
		"-chalk",
		"-seed", "7",
		"-json",
		"-out", outPlatform,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbarbell platform exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbrbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPlatform ||
		doc.Preset != "platform" || doc.Bumper != "competition" || doc.Plates != 4 ||
		!doc.Chalk || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outPlatform)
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

	// Plain text run for curlbar preset.
	outCurl := filepath.Join(dir, "curlbar.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "barbell",
		"-preset", "curlbar",
		"-bumper", "iron",
		"-plates", "2",
		"-out", outCurl,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbarbell curlbar exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCurl) || !strings.Contains(stdout.String(), "preset=curlbar") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBarbellCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "barbell"},
		{"gen", "mesh", "barbell", "extra.glb", "-out", outPath},
		{"gen", "mesh", "barbell", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "barbell", "-bumper", "gold", "-out", outPath},
		{"gen", "mesh", "barbell", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "barbell", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "barbell", "-plates", "0", "-out", outPath},
		{"gen", "mesh", "barbell", "-plates", "7", "-out", outPath},
		{"gen", "mesh", "barbell", "-dumbbells", "0", "-out", outPath},
		{"gen", "mesh", "barbell", "-dumbbells", "13", "-out", outPath},
		{"gen", "mesh", "barbell", "-kettlebells", "0", "-out", outPath},
		{"gen", "mesh", "barbell", "-kettlebells", "17", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
