package meshcof

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshCoffinAllStylesAndValidity(t *testing.T) {
	styles := []struct {
		name       string
		minSubmesh int
		wantMats   []string
	}{
		{
			name:       "vampire",
			minSubmesh: 6,
			wantMats:   []string{"coffin_mahogany_wood", "coffin_mahogany_molding", "coffin_gilded_brass", "coffin_brass_filigree", "coffin_crimson_velvet", "coffin_gold_braid_trim"},
		},
		{
			name:       "pine",
			minSubmesh: 6,
			wantMats:   []string{"coffin_weathered_pine", "coffin_pine_dark_plank", "coffin_rusted_iron", "coffin_hemp_rope", "coffin_burlap_lining", "coffin_linen_trim"},
		},
		{
			name:       "cursed",
			minSubmesh: 7,
			wantMats:   []string{"coffin_charred_oak", "coffin_charred_molding", "coffin_wrought_iron", "coffin_aged_brass_lock", "coffin_crypt_lining", "coffin_crypt_trim", "coffin_rune_glow"},
		},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "coffin",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh coffin %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcffnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || math.Abs(doc.Open-mcffnDefaultOpen) > 1e-6 || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at Y=0: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}
			if doc.BoundsMax[1] <= 0.4 {
				t.Fatalf("%s height too small: max=%v", tc.name, doc.BoundsMax)
			}

			matSet := make(map[string]bool, len(doc.Materials))
			for _, m := range doc.Materials {
				matSet[m] = true
			}
			for _, want := range tc.wantMats {
				if !matSet[want] {
					t.Fatalf("%s missing expected material %q in %v", tc.name, want, doc.Materials)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mcffnBuild(mcffnOptions{
				Style: tc.name,
				Open:  mcffnDefaultOpen,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mcffnBuild %s: %v", tc.name, err)
			}
			mcffnAssertBuiltValid(t, tc.name, built)
		})
	}
}

func mcffnAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	for _, dr := range built.Drawables {
		for _, part := range dr.Parts {
			nVerts := len(part.Mesh.Positions)
			if nVerts == 0 || len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
				t.Fatalf("%s part %s attribute mismatch: pos=%d norm=%d uv=%d",
					label, part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
			}
			if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s invalid index count %d", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s part %s index %d out of range (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for i, p := range part.Mesh.Positions {
				if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
					math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
					t.Fatalf("%s part %s non-finite position at %d: %+v", label, part.Material.Name, i, p)
				}
			}
			for i, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal at %d: %+v (len=%v)", label, part.Material.Name, i, n, nLen)
				}
			}
			for i, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s non-finite UV at %d: %+v", label, part.Material.Name, i, uv)
				}
			}
		}
	}
}

func TestMeshCoffinOpenVariationAndCustomDimensions(t *testing.T) {
	// Opening the lid changes bounds cleanly while keeping the coffin grounded at Y=0.
	for _, style := range []string{"vampire", "pine", "cursed"} {
		_, repClosed, err := mcffnBuild(mcffnOptions{Style: style, Open: 0.0, Seed: 7})
		if err != nil {
			t.Fatalf("%s open=0: %v", style, err)
		}
		builtOpen, repOpen, err := mcffnBuild(mcffnOptions{Style: style, Open: 1.0, Seed: 7})
		if err != nil {
			t.Fatalf("%s open=1: %v", style, err)
		}
		mcffnAssertBuiltValid(t, style+"-open1", builtOpen)

		if math.Abs(repClosed.BoundsMin[1]) > 1e-4 || math.Abs(repOpen.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s not grounded: closedMinY=%v openMinY=%v", style, repClosed.BoundsMin[1], repOpen.BoundsMin[1])
		}

		closedW := repClosed.BoundsMax[0] - repClosed.BoundsMin[0]
		openW := repOpen.BoundsMax[0] - repOpen.BoundsMin[0]
		closedH := repClosed.BoundsMax[1] - repClosed.BoundsMin[1]
		openH := repOpen.BoundsMax[1] - repOpen.BoundsMin[1]
		if math.Abs(openW-closedW) < 0.02 && math.Abs(openH-closedH) < 0.02 {
			t.Fatalf("%s expected -open=1 to alter bounds: closed=(%.3f,%.3f) open=(%.3f,%.3f)",
				style, closedW, closedH, openW, openH)
		}
	}

	// Custom dimensions override bounds accurately while remaining grounded.
	builtScaled, repDim, err := mcffnBuild(mcffnOptions{
		Style:  "vampire",
		Width:  0.90,
		Depth:  2.40,
		Height: 0.72,
		Open:   0.25,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("custom dims build: %v", err)
	}
	mcffnAssertBuiltValid(t, "vampire-scaled", builtScaled)

	gotW := repDim.BoundsMax[0] - repDim.BoundsMin[0]
	gotH := repDim.BoundsMax[1] - repDim.BoundsMin[1]
	gotD := repDim.BoundsMax[2] - repDim.BoundsMin[2]
	if math.Abs(repDim.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled coffin not grounded: minY=%v", repDim.BoundsMin[1])
	}
	if math.Abs(gotW-0.90) > 1e-3 || math.Abs(gotD-2.40) > 1e-3 || math.Abs(gotH-0.72) > 1e-3 {
		t.Fatalf("custom dims mismatch: got (%.4f, %.4f, %.4f) want (0.90, 2.40, 0.72)", gotW, gotD, gotH)
	}

	// Plain text CLI output sanity check.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "coffin", "-style", "cursed", "-open", "0.4", "-o", outPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run failed (%d): stderr=%s", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, outPath) || !strings.Contains(outStr, "style=cursed") || !strings.Contains(outStr, "open=0.40") {
		t.Fatalf("unexpected plain output: %q", outStr)
	}
}

func TestMeshCoffinDeterminism(t *testing.T) {
	dir := t.TempDir()
	for _, style := range []string{"vampire", "pine", "cursed"} {
		outA := filepath.Join(dir, style+"-a.glb")
		outB := filepath.Join(dir, style+"-b.glb")
		for _, out := range []string{outA, outB} {
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "coffin",
				"-style", style,
				"-open", "0.35",
				"-seed", "99",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("determinism run %s failed (%d): %s", style, code, stderr.String())
			}
		}
		bytesA, err := os.ReadFile(outA)
		if err != nil {
			t.Fatalf("read %s: %v", outA, err)
		}
		bytesB, err := os.ReadFile(outB)
		if err != nil {
			t.Fatalf("read %s: %v", outB, err)
		}
		if !bytes.Equal(bytesA, bytesB) {
			t.Fatalf("gen mesh coffin %s output not byte-for-byte deterministic (lenA=%d lenB=%d)", style, len(bytesA), len(bytesB))
		}
	}
}

func TestMeshCoffinUsageErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "coffin"}},
		{"positional arg", []string{"gen", "mesh", "coffin", "-o", validOut, "extra"}},
		{"bad style", []string{"gen", "mesh", "coffin", "-o", validOut, "-style", "crystal"}},
		{"negative width", []string{"gen", "mesh", "coffin", "-o", validOut, "-width", "-0.5"}},
		{"negative depth", []string{"gen", "mesh", "coffin", "-o", validOut, "-depth", "-1"}},
		{"negative height", []string{"gen", "mesh", "coffin", "-o", validOut, "-height", "-0.2"}},
		{"open below 0", []string{"gen", "mesh", "coffin", "-o", validOut, "-open", "-0.1"}},
		{"open above 1", []string{"gen", "mesh", "coffin", "-o", validOut, "-open", "1.2"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %q: got exit %d, want ExitUsage (%d); stdout=%s stderr=%s",
					tc.name, code, ExitUsage, stdout.String(), stderr.String())
			}
		})
	}
}
