package meshcoo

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

func TestMeshCoolerAllPresetsGeometryAndGrounding(t *testing.T) {
	presets := []string{"classic", "rotomolded", "vintage", "jug", "wheeled", "cryo"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			closedBuilt, closedRep, err := mclrBuild(mclrOptions{
				Preset: preset,
				Scale:  1.0,
				Open:   false,
				Drinks: 4,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mclrBuild(%s closed): %v", preset, err)
			}
			mclrAssertValidBuilt(t, preset+" closed", closedBuilt, closedRep)

			openBuilt, openRep, err := mclrBuild(mclrOptions{
				Preset: preset,
				Scale:  1.0,
				Open:   true,
				Drinks: 6,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mclrBuild(%s open): %v", preset, err)
			}
			mclrAssertValidBuilt(t, preset+" open", openBuilt, openRep)

			if openRep.Triangles <= closedRep.Triangles {
				t.Fatalf("%s: expected open triangles (%d) > closed triangles (%d)", preset, openRep.Triangles, closedRep.Triangles)
			}
			if !slices.Contains(openRep.Materials, "cooler_ice") {
				t.Fatalf("%s open: expected cooler_ice material, got %v", preset, openRep.Materials)
			}
			if !slices.Contains(openRep.Materials, "cooler_drinks") {
				t.Fatalf("%s open: expected cooler_drinks material, got %v", preset, openRep.Materials)
			}
		})
	}
}

func mclrAssertValidBuilt(t *testing.T, label string, built interface{}, rep mclrReport) {
	t.Helper()
	if built == nil {
		t.Fatalf("%s: built scene is nil", label)
	}
	if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
		t.Fatalf("%s: invalid counts verts=%d tris=%d submeshes=%d", label, rep.Vertices, rep.Triangles, rep.Submeshes)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("%s: expected grounded boundsMin.Y=0, got %v", label, rep.BoundsMin)
	}
	for i := 0; i < 3; i++ {
		if rep.BoundsMax[i] <= rep.BoundsMin[i] {
			t.Fatalf("%s: degenerate bounds axis %d: min=%v max=%v", label, i, rep.BoundsMin, rep.BoundsMax)
		}
	}
}

func TestMeshCoolerScaleDrinksColorAndDeterminism(t *testing.T) {
	// Verify scale multiplier scales bounds linearly.
	_, rep1, err := mclrBuild(mclrOptions{Preset: "classic", Scale: 1.0, Drinks: 4, Seed: 7})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mclrBuild(mclrOptions{Preset: "classic", Scale: 2.0, Drinks: 4, Seed: 7})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	h1 := rep1.BoundsMax[1] - rep1.BoundsMin[1]
	h2 := rep2.BoundsMax[1] - rep2.BoundsMin[1]
	if math.Abs(h2-2.0*h1) > 1e-3 {
		t.Fatalf("expected 2x height (%.4f vs %.4f)", h2, 2.0*h1)
	}

	// Verify drinks=0 omits cooler_drinks, while drinks=10 adds more triangles than drinks=2.
	_, rep0, err := mclrBuild(mclrOptions{Preset: "rotomolded", Scale: 1.0, Open: true, Drinks: 0, Seed: 3})
	if err != nil {
		t.Fatalf("drinks 0: %v", err)
	}
	if slices.Contains(rep0.Materials, "cooler_drinks") {
		t.Fatalf("drinks=0 should not include cooler_drinks material: %v", rep0.Materials)
	}
	_, rep2d, err := mclrBuild(mclrOptions{Preset: "rotomolded", Scale: 1.0, Open: true, Drinks: 2, Seed: 3})
	if err != nil {
		t.Fatalf("drinks 2: %v", err)
	}
	_, rep10d, err := mclrBuild(mclrOptions{Preset: "rotomolded", Scale: 1.0, Open: true, Drinks: 10, Seed: 3})
	if err != nil {
		t.Fatalf("drinks 10: %v", err)
	}
	if rep10d.Triangles <= rep2d.Triangles {
		t.Fatalf("expected drinks=10 triangles (%d) > drinks=2 (%d)", rep10d.Triangles, rep2d.Triangles)
	}

	// Verify all named color overrides work.
	for _, col := range []string{"red", "blue", "tan", "orange", "mint", "white"} {
		_, rep, err := mclrBuild(mclrOptions{Preset: "classic", Scale: 1.0, Color: col, Drinks: 2, Seed: 1})
		if err != nil {
			t.Fatalf("color %s: %v", col, err)
		}
		if rep.Color != col {
			t.Fatalf("color override: got %q, want %q", rep.Color, col)
		}
	}

	// Verify mesh integrity (finite positions/normals/UVs, in-range indices).
	built, _, err := mclrBuild(mclrOptions{Preset: "cryo", Scale: 1.0, Open: true, Drinks: 6, Seed: 42})
	if err != nil {
		t.Fatalf("cryo build: %v", err)
	}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			nVerts := uint32(len(p.Mesh.Positions))
			if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
				t.Fatalf("part %s: mismatched attribute counts", p.Material.Name)
			}
			for _, pos := range p.Mesh.Positions {
				if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) {
					t.Fatalf("part %s: NaN position", p.Material.Name)
				}
			}
			for _, nrm := range p.Mesh.Normals {
				l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
				if math.Abs(l-1.0) > 1e-2 {
					t.Fatalf("part %s: non-unit normal len=%f", p.Material.Name, l)
				}
			}
			for _, idx := range p.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("part %s: index %d out of range %d", p.Material.Name, idx, nVerts)
				}
			}
		}
	}

	// Verify byte-for-byte determinism across two GLB writes.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mclrOptions{Preset: "vintage", Scale: 1.2, Open: true, Drinks: 5, Color: "red", Seed: 99}
	if _, err := mclrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mclrWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-for-byte deterministic GLB output")
	}
}

func TestMeshCoolerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClassic := filepath.Join(dir, "classic.glb")

	// JSON run with open lid & drinks.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "cooler",
		"-preset", "classic",
		"-scale", "1.1",
		"-open",
		"-drinks", "6",
		"-color", "blue",
		"-seed", "11",
		"-json",
		"-out", outClassic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcooler classic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mclrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClassic ||
		doc.Preset != "classic" || doc.Color != "blue" || !doc.Open ||
		doc.Drinks != 6 || doc.Submeshes < 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outClassic)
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

	// Plain text run for cryo preset.
	outCryo := filepath.Join(dir, "cryo.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "cooler",
		"-preset", "cryo",
		"-out", outCryo,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcooler cryo exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCryo) || !strings.Contains(stdout.String(), "preset=cryo") || !strings.Contains(stdout.String(), "color=white") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCoolerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cooler"},
		{"gen", "mesh", "cooler", "extra.glb", "-out", outPath},
		{"gen", "mesh", "cooler", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "cooler", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "cooler", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "cooler", "-drinks", "-1", "-out", outPath},
		{"gen", "mesh", "cooler", "-drinks", "11", "-out", outPath},
		{"gen", "mesh", "cooler", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
