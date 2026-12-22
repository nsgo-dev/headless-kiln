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

func TestMeshFuseboxWallAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name        string
		wantDefault string
		minMats     int
	}{
		{name: "industrial", wantDefault: "enamel", minMats: 14},
		{name: "residential", wantDefault: "steel", minMats: 14},
		{name: "rusty", wantDefault: "rust", minMats: 14},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "fuseboxwall",
				"-style", tc.name,
				"-width", "0.52",
				"-depth", "0.24",
				"-height", "0.72",
				"-open", "0.65",
				"-lit",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("style %s failed (exit %d): stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mfsbwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Material != tc.wantDefault || !doc.Lit {
				t.Fatalf("unexpected options in report: %+v", doc)
			}
			if math.Abs(doc.Open-0.65) > 1e-6 {
				t.Fatalf("open = %v, want 0.65", doc.Open)
			}
			if doc.Submeshes < tc.minMats || len(doc.Materials) < tc.minMats {
				t.Fatalf("style=%s submeshes=%d mats=%v, want >= %d", doc.Style, doc.Submeshes, doc.Materials, tc.minMats)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s bottom conduit not grounded on y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 0.90 {
				t.Fatalf("style %s unexpectedly short: bounds_max=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("gltf materials = %d, want %d", len(g.Materials), doc.Submeshes)
			}

			built, _, err := mfsbwBuildScene(mfsbwOptions{
				Style:    tc.name,
				Material: "auto",
				Width:    0.52,
				Depth:    0.24,
				Height:   0.72,
				Open:     0.65,
				Lit:      true,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mfsbwBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("part %s attribute length mismatch", p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s has non-finite position %v", p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s has non-finite uv %v", p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshFuseboxWallOpenLitMaterialAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "fuseboxwall",
			"-style", "industrial",
			"-material", "olive",
			"-open", "0.5",
			"-seed", "77",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) ||
			!strings.Contains(stdout.String(), "style=industrial") ||
			!strings.Contains(stdout.String(), "material=olive") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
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
		t.Fatalf("identical runs produced different GLB bytes (%d vs %d)", len(bytesA), len(bytesB))
	}

	// Verify -open swings the hinged door outward (+Z and -X).
	_, repClosed, err := mfsbwBuildScene(mfsbwOptions{
		Style:    "industrial",
		Material: "auto",
		Width:    mfsbwDefaultWidth,
		Depth:    mfsbwDefaultDepth,
		Height:   mfsbwDefaultHeight,
		Open:     0.0,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("mfsbwBuildScene closed: %v", err)
	}
	_, repOpen, err := mfsbwBuildScene(mfsbwOptions{
		Style:    "industrial",
		Material: "auto",
		Width:    mfsbwDefaultWidth,
		Depth:    mfsbwDefaultDepth,
		Height:   mfsbwDefaultHeight,
		Open:     1.0,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("mfsbwBuildScene open: %v", err)
	}
	if repOpen.BoundsMax[2] <= repClosed.BoundsMax[2]+0.20 {
		t.Fatalf("expected open door to extend +Z bounds: closed=%.3f open=%.3f", repClosed.BoundsMax[2], repOpen.BoundsMax[2])
	}
	if repOpen.BoundsMin[0] >= repClosed.BoundsMin[0]-0.10 {
		t.Fatalf("expected open door to swing into -X bounds: closed=%.3f open=%.3f", repClosed.BoundsMin[0], repOpen.BoundsMin[0])
	}

	// Verify -lit toggles emissive lighting on the live-power pilot lamp.
	builtUnlit, _, err := mfsbwBuildScene(mfsbwOptions{
		Style:    "residential",
		Material: "auto",
		Width:    mfsbwDefaultWidth,
		Depth:    mfsbwDefaultDepth,
		Height:   mfsbwDefaultHeight,
		Open:     0.25,
		Lit:      false,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("mfsbwBuildScene unlit: %v", err)
	}
	builtLit, _, err := mfsbwBuildScene(mfsbwOptions{
		Style:    "residential",
		Material: "auto",
		Width:    mfsbwDefaultWidth,
		Depth:    mfsbwDefaultDepth,
		Height:   mfsbwDefaultHeight,
		Open:     0.25,
		Lit:      true,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("mfsbwBuildScene lit: %v", err)
	}

	mfsbwCountEmissive := func(partsLen int, sumAt func(i int) float32) int {
		n := 0
		for i := 0; i < partsLen; i++ {
			if sumAt(i) > 0.1 {
				n++
			}
		}
		return n
	}
	unlitParts := builtUnlit.Drawables[0].Parts
	litParts := builtLit.Drawables[0].Parts
	nUnlit := mfsbwCountEmissive(len(unlitParts), func(i int) float32 {
		e := unlitParts[i].Material.Emissive
		return e.X + e.Y + e.Z
	})
	nLit := mfsbwCountEmissive(len(litParts), func(i int) float32 {
		e := litParts[i].Material.Emissive
		return e.X + e.Y + e.Z
	})
	if nUnlit != 0 {
		t.Fatalf("expected 0 emissive materials when -lit=false, got %d", nUnlit)
	}
	if nLit != 1 {
		t.Fatalf("expected 1 emissive material (fusebox_pilot_lamp) when -lit=true, got %d", nLit)
	}

	// Verify material presets alter enclosure BaseColor.
	builtSteel, _, err := mfsbwBuildScene(mfsbwOptions{
		Style: "industrial", Material: "steel", Width: mfsbwDefaultWidth, Depth: mfsbwDefaultDepth, Height: mfsbwDefaultHeight, Seed: 1,
	})
	if err != nil {
		t.Fatalf("steel preset: %v", err)
	}
	builtRust, _, err := mfsbwBuildScene(mfsbwOptions{
		Style: "industrial", Material: "rust", Width: mfsbwDefaultWidth, Depth: mfsbwDefaultDepth, Height: mfsbwDefaultHeight, Seed: 1,
	})
	if err != nil {
		t.Fatalf("rust preset: %v", err)
	}
	if builtSteel.Drawables[0].Parts[0].Material.BaseColor == builtRust.Drawables[0].Parts[0].Material.BaseColor {
		t.Fatalf("expected steel and rust material presets to differ in enclosure BaseColor")
	}
}

func TestMeshFuseboxWallUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "fuseboxwall"},
		{"gen", "mesh", "fuseboxwall", "extra.glb", "-out", outPath},
		{"gen", "mesh", "fuseboxwall", "-style", "nuclear", "-out", outPath},
		{"gen", "mesh", "fuseboxwall", "-material", "gold", "-out", outPath},
		{"gen", "mesh", "fuseboxwall", "-width", "0", "-out", outPath},
		{"gen", "mesh", "fuseboxwall", "-width", "-0.5", "-out", outPath},
		{"gen", "mesh", "fuseboxwall", "-depth", "0", "-out", outPath},
		{"gen", "mesh", "fuseboxwall", "-height", "-1", "-out", outPath},
		{"gen", "mesh", "fuseboxwall", "-open", "-0.1", "-out", outPath},
		{"gen", "mesh", "fuseboxwall", "-open", "1.2", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
