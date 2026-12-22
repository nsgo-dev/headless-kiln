package meshfu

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

func TestMeshFuelPumpAllStylesAndGeometry(t *testing.T) {
	styles := []string{mflpmStyleRetro, mflpmStyleModern, mflpmStyleEV}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := mflpmOptions{
				style: style,
				lit:   true,
				base:  true,
				seed:  42,
			}
			built, rep, err := mflpmBuild(opts)
			if err != nil {
				t.Fatalf("mflpmBuild(%s): %v", style, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 8 {
				t.Fatalf("unexpected mesh stats for %s: %+v", style, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: boundsMin=%v", style, rep.BoundsMin)
			}
			if rep.BoundsMax[0] <= rep.BoundsMin[0] || rep.BoundsMax[1] <= rep.BoundsMin[1] || rep.BoundsMax[2] <= rep.BoundsMin[2] {
				t.Fatalf("%s degenerate bounds: min=%v max=%v", style, rep.BoundsMin, rep.BoundsMax)
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Positions) != len(m.Normals) || len(m.Positions) != len(m.UVs) {
						t.Fatalf("%s mismatched attribute lengths in %s", style, p.Material.Name)
					}
					if len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("%s invalid index count %d in %s", style, len(m.Indices), p.Material.Name)
					}
					for i, pos := range m.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s non-finite position at %d: %v", style, i, pos)
						}
						if pos.Y < -1e-4 {
							t.Fatalf("%s vertex below Y=0 at %d: %v", style, i, pos)
						}
					}
					for i, n := range m.Normals {
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-2 {
							t.Fatalf("%s non-unit normal at %d: %v (len=%v)", style, i, n, nl)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s non-finite UV at %d: %v", style, i, uv)
						}
					}
					nVerts := uint32(len(m.Positions))
					for _, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s index %d out of range %d", style, idx, nVerts)
						}
					}
				}
			}

			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"gen", "mesh", "fuelpump", "-style", style, "-out", outPath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("CLI style %s failed (exit %d): stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}
			var doc mflpmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected JSON result for %s: %+v", style, doc)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s GLB material count %d != submeshes %d", style, len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshFuelPumpMaterialsLitBaseAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Exercise all material presets.
	for _, preset := range []string{mflpmMatEnamel, mflpmMatIndustrial, mflpmMatCyber, mflpmMatWeathered, mflpmMatClean} {
		t.Run("material_"+preset, func(t *testing.T) {
			outPath := filepath.Join(dir, "mat_"+preset+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"gen", "mesh", "fuelpump", "-style", "modern", "-material", preset, "-out", outPath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("material %s failed: %s", preset, stderr.String())
			}
			var doc mflpmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal %s: %v", preset, err)
			}
			if doc.Material != preset {
				t.Fatalf("material mismatch: got %q want %q", doc.Material, preset)
			}
		})
	}

	// Compare -lit=true vs -lit=false emissive state.
	litBuilt, _, err := mflpmBuild(mflpmOptions{style: mflpmStyleRetro, lit: true, base: true, seed: 7})
	if err != nil {
		t.Fatalf("mflpmBuild lit: %v", err)
	}
	unlitBuilt, _, err := mflpmBuild(mflpmOptions{style: mflpmStyleRetro, lit: false, base: true, seed: 7})
	if err != nil {
		t.Fatalf("mflpmBuild unlit: %v", err)
	}
	litHasEmissive := false
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.5 || p.Material.Emissive.Y > 0.5 || p.Material.Emissive.Z > 0.5 {
			litHasEmissive = true
		}
	}
	if !litHasEmissive {
		t.Fatalf("expected -lit=true to produce positive emissive lights")
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected -lit=false to have zero emissive on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}

	// Compare -base=true vs -base=false (concrete island curb).
	_, withBase, err := mflpmBuild(mflpmOptions{style: mflpmStyleModern, lit: true, base: true, seed: 3})
	if err != nil {
		t.Fatalf("mflpmBuild withBase: %v", err)
	}
	_, noBase, err := mflpmBuild(mflpmOptions{style: mflpmStyleModern, lit: true, base: false, seed: 3})
	if err != nil {
		t.Fatalf("mflpmBuild noBase: %v", err)
	}
	if math.Abs(noBase.BoundsMin[1]) > 1e-4 {
		t.Fatalf("noBase not grounded at Y=0: %v", noBase.BoundsMin)
	}
	if withBase.Height <= noBase.Height+0.1 {
		t.Fatalf("expected concrete base to increase height: withBase=%v noBase=%v", withBase.Height, noBase.Height)
	}
	if withBase.Width <= noBase.Width+0.2 {
		t.Fatalf("expected concrete base to increase width: withBase=%v noBase=%v", withBase.Width, noBase.Width)
	}

	// Custom target dimensions (-width, -depth, -height).
	var dimDoc mflpmResult
	var stdout, stderr bytes.Buffer
	dimOut := filepath.Join(dir, "scaled.glb")
	if code := Run([]string{
		"gen", "mesh", "fuelpump", "-style", "ev",
		"-width", "1.4", "-depth", "0.8", "-height", "2.5",
		"-out", dimOut, "-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("scaled ev failed: %s", stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), &dimDoc); err != nil {
		t.Fatalf("unmarshal scaled: %v", err)
	}
	if math.Abs(dimDoc.Width-1.4) > 1e-3 || math.Abs(dimDoc.Depth-0.8) > 1e-3 || math.Abs(dimDoc.Height-2.5) > 1e-3 {
		t.Fatalf("unexpected scaled dimensions: W=%v D=%v H=%v", dimDoc.Width, dimDoc.Depth, dimDoc.Height)
	}
	if math.Abs(dimDoc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled pump not grounded at Y=0: %v", dimDoc.BoundsMin)
	}

	// Plain text output smoke test.
	stdout.Reset()
	stderr.Reset()
	plainOut := filepath.Join(dir, "plain.glb")
	if code := Run([]string{"gen", "mesh", "fuelpump", "-style", "retro", "-lit=false", "-base=false", "-out", plainOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run failed: %s", stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=retro") || !strings.Contains(stdout.String(), "lit=false") || !strings.Contains(stdout.String(), "base=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshFuelPumpDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	for _, pair := range []struct {
		out  string
		seed string
	}{
		{outA, "101"},
		{outB, "101"},
		{outC, "102"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "fuelpump", "-style", "modern", "-seed", pair.seed, "-out", pair.out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %s", stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatal(err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatal(err)
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("identical seeds produced different GLB bytes")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshFuelPumpCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "fuelpump"},
		{"gen", "mesh", "fuelpump", "extra.glb", "-out", outPath},
		{"gen", "mesh", "fuelpump", "-style", "diesel", "-out", outPath},
		{"gen", "mesh", "fuelpump", "-material", "wood", "-out", outPath},
		{"gen", "mesh", "fuelpump", "-width", "-1", "-out", outPath},
		{"gen", "mesh", "fuelpump", "-depth", "-0.5", "-out", outPath},
		{"gen", "mesh", "fuelpump", "-height", "-2", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
