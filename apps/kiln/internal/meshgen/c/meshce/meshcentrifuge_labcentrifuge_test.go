package meshce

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

func TestMeshLabCentrifugeAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name    string
		wantMat string
		minMats int
		minMaxY float64
	}{
		{name: "benchtop", wantMat: "clinical", minMats: 11, minMaxY: 0.25},
		{name: "floor-cabinet", wantMat: "steel", minMats: 11, minMaxY: 0.85},
		{name: "domed-scifi", wantMat: "scifi", minMats: 11, minMaxY: 0.55},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "centrifuge",
				"-style", tc.name,
				"-open", "0.5",
				"-tubes", "8",
				"-lit",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("style %s failed (exit %d): stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlbcfResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Material != tc.wantMat || doc.Tubes != 8 || !doc.Lit {
				t.Fatalf("unexpected options in report: %+v", doc)
			}
			if doc.Submeshes < tc.minMats || len(doc.Materials) < tc.minMats {
				t.Fatalf("style=%s submeshes=%d mats=%v, want >= %d", doc.Style, doc.Submeshes, doc.Materials, tc.minMats)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minMaxY {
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

			built, _, err := mlbcfBuildScene(mlbcfOptions{
				Style: map[string]string{"benchtop": "benchtop", "floor-cabinet": "floor", "domed-scifi": "scifi"}[tc.name], // the builder has its own names
				Open:  0.5,
				Tubes: 8,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mlbcfBuildScene: %v", err)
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

func TestMeshLabCentrifugeOpenTubesLitMaterialsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "centrifuge",
			"-style", "benchtop",
			"-material", "biohazard",
			"-open", "0.65",
			"-tubes", "10",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) ||
			!strings.Contains(stdout.String(), "style=benchtop") ||
			!strings.Contains(stdout.String(), "material=biohazard") ||
			!strings.Contains(stdout.String(), "tubes=10") {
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

	// Opening the hinged lid increases overall height on every style.
	for _, style := range []string{"benchtop", "floor", "scifi"} {
		_, repClosed, err := mlbcfBuildScene(mlbcfOptions{Style: style, Open: 0, Tubes: 8, Seed: 7})
		if err != nil {
			t.Fatalf("mlbcfBuildScene(%s, open=0): %v", style, err)
		}
		_, repOpen, err := mlbcfBuildScene(mlbcfOptions{Style: style, Open: 1, Tubes: 8, Seed: 7})
		if err != nil {
			t.Fatalf("mlbcfBuildScene(%s, open=1): %v", style, err)
		}
		if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.05 {
			t.Fatalf("style %s: open=1 maxY (%.3f) should exceed open=0 maxY (%.3f)", style, repOpen.BoundsMax[1], repClosed.BoundsMax[1])
		}
	}

	// Increasing -tubes increases triangle count.
	_, rep4, err := mlbcfBuildScene(mlbcfOptions{Style: "benchtop", Open: 0.5, Tubes: 4, Seed: 3})
	if err != nil {
		t.Fatalf("mlbcfBuildScene tubes=4: %v", err)
	}
	_, rep12, err := mlbcfBuildScene(mlbcfOptions{Style: "benchtop", Open: 0.5, Tubes: 12, Seed: 3})
	if err != nil {
		t.Fatalf("mlbcfBuildScene tubes=12: %v", err)
	}
	if rep12.Triangles <= rep4.Triangles {
		t.Fatalf("tubes=12 tris (%d) should exceed tubes=4 tris (%d)", rep12.Triangles, rep4.Triangles)
	}

	// Verify -lit toggles emissive materials on display and status LEDs.
	builtUnlit, _, err := mlbcfBuildScene(mlbcfOptions{Style: "scifi", Open: 0.5, Tubes: 8, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("mlbcfBuildScene unlit: %v", err)
	}
	builtLit, _, err := mlbcfBuildScene(mlbcfOptions{Style: "scifi", Open: 0.5, Tubes: 8, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("mlbcfBuildScene lit: %v", err)
	}
	mlbcfCountEmissive := func(builtParts int, get func(i int) float32) int {
		n := 0
		for i := 0; i < builtParts; i++ {
			if get(i) > 0.1 {
				n++
			}
		}
		return n
	}
	unlitParts := builtUnlit.Drawables[0].Parts
	litParts := builtLit.Drawables[0].Parts
	nUnlit := mlbcfCountEmissive(len(unlitParts), func(i int) float32 {
		e := unlitParts[i].Material.Emissive
		return e.X + e.Y + e.Z
	})
	nLit := mlbcfCountEmissive(len(litParts), func(i int) float32 {
		e := litParts[i].Material.Emissive
		return e.X + e.Y + e.Z
	})
	if nUnlit != 0 {
		t.Fatalf("expected 0 emissive materials when -lit=false, got %d", nUnlit)
	}
	if nLit != 3 {
		t.Fatalf("expected 3 emissive materials (display + green LED + amber LED) when -lit=true, got %d", nLit)
	}

	// Custom dimensions and material presets.
	_, repCustom, err := mlbcfBuildScene(mlbcfOptions{
		Style:    "benchtop",
		Width:    0.50,
		Depth:    0.60,
		Height:   0.40,
		Open:     0.2,
		Tubes:    6,
		Material: "steel",
		Seed:     2,
	})
	if err != nil {
		t.Fatalf("mlbcfBuildScene custom: %v", err)
	}
	if repCustom.Width != 0.50 || repCustom.Depth != 0.60 || repCustom.Height != 0.40 || repCustom.Material != "steel" {
		t.Fatalf("custom report mismatch: %+v", repCustom)
	}
}

func TestMeshLabCentrifugeUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "centrifuge", "-style", "benchtop"},
		{"gen", "mesh", "centrifuge", "-style", "benchtop", "extra.glb", "-o", outPath},
		{"gen", "mesh", "centrifuge", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "centrifuge", "-style", "benchtop", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "centrifuge", "-style", "benchtop", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "centrifuge", "-style", "benchtop", "-height", "-0.2", "-o", outPath},
		{"gen", "mesh", "centrifuge", "-style", "benchtop", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "centrifuge", "-style", "benchtop", "-open", "1.1", "-o", outPath},
		{"gen", "mesh", "centrifuge", "-style", "benchtop", "-tubes", "3", "-o", outPath},
		{"gen", "mesh", "centrifuge", "-style", "benchtop", "-tubes", "13", "-o", outPath},
		{"gen", "mesh", "centrifuge", "-style", "benchtop", "-material", "wood", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
