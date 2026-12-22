package meshbo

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

func TestMeshBollardPresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name         string
		wantCount    int
		wantChain    bool
		wantLit      bool
		wantColor    string
		wantMaterial string
	}{
		{name: "urban", wantCount: 1, wantChain: false, wantLit: false, wantColor: "yellow", wantMaterial: "bollard_reflective"},
		{name: "chain", wantCount: 3, wantChain: true, wantLit: false, wantColor: "black", wantMaterial: "bollard_chain"},
		{name: "harbor", wantCount: 1, wantChain: false, wantLit: false, wantColor: "rusted", wantMaterial: "bollard_rope"},
		{name: "light", wantCount: 1, wantChain: false, wantLit: true, wantColor: "steel", wantMaterial: "bollard_led"},
		{name: "hydraulic", wantCount: 1, wantChain: false, wantLit: true, wantColor: "steel", wantMaterial: "bollard_pit"},
		{name: "victorian", wantCount: 1, wantChain: false, wantLit: false, wantColor: "black", wantMaterial: "bollard_post"},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{"gen", "mesh", "bollard", "-preset", tc.name, "-json", "-out", outPath}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshbollard %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mblxResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result envelope: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Count != tc.wantCount || doc.Chain != tc.wantChain ||
				doc.Lit != tc.wantLit || doc.Color != tc.wantColor {
				t.Fatalf("unexpected defaults for %s: got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 2 {
				t.Fatalf("expected non-empty multi-material mesh for %s, got verts=%d tris=%d submeshes=%d",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if !slices.Contains(doc.Materials, tc.wantMaterial) {
				t.Fatalf("preset %s missing expected material %q in %v", tc.name, tc.wantMaterial, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s height unexpectedly small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("material count mismatch: glb=%d report=%d", len(g.Materials), doc.Submeshes)
			}

			// Verify built scene geometry validity directly.
			cfg, err := mblxResolveOptions(mblxOptions{Preset: tc.name, Scale: 1, Count: 1, Spacing: 1.6, Seed: 1})
			if err != nil {
				t.Fatalf("resolve options: %v", err)
			}
			built, _, err := mblxBuildScene(cfg)
			if err != nil {
				t.Fatalf("build scene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("attribute length mismatch in %s", p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid index count %d in %s", len(p.Mesh.Indices), p.Material.Name)
					}
					for _, pos := range p.Mesh.Positions {
						if !mblxIsFinite(float64(pos.X)) || !mblxIsFinite(float64(pos.Y)) || !mblxIsFinite(float64(pos.Z)) {
							t.Fatalf("non-finite position %v in %s", pos, p.Material.Name)
						}
					}
					for _, norm := range p.Mesh.Normals {
						ln := math.Sqrt(float64(norm.X*norm.X + norm.Y*norm.Y + norm.Z*norm.Z))
						if math.Abs(ln-1.0) > 1e-2 {
							t.Fatalf("non-unit normal %v (len=%v) in %s", norm, ln, p.Material.Name)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("out-of-range index %d >= %d in %s", idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshBollardFlagsAndOverrides(t *testing.T) {
	dir := t.TempDir()

	// Test explicit overrides: urban preset with count=4, spacing=2.0, chain=true, lit=true, color=bronze, scale=1.5.
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "bollard",
		"-preset", "urban",
		"-scale", "1.5",
		"-count", "4",
		"-spacing", "2.0",
		"-chain",
		"-lit",
		"-color", "bronze",
		"-seed", "42",
		"-json",
		"-out", outCustom,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom meshbollard exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mblxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Count != 4 || !doc.Chain || !doc.Lit || doc.Color != "bronze" || doc.Scale != 1.5 || doc.Spacing != 2.0 {
		t.Fatalf("unexpected custom report: %+v", doc)
	}
	if !slices.Contains(doc.Materials, "bollard_chain") || !slices.Contains(doc.Materials, "bollard_led") {
		t.Fatalf("expected chain and led materials, got %v", doc.Materials)
	}
	// Width of 4 bollards spaced 2.0m apart at scale 1.5 should exceed 9.0m.
	width := doc.BoundsMax[0] - doc.BoundsMin[0]
	if width < 9.0 {
		t.Fatalf("expected scaled row width >= 9.0, got %.3f", width)
	}

	// Test turning off preset defaults: -preset light -lit=false, -preset chain -chain=false -count 2.
	outUnlit := filepath.Join(dir, "unlit.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "bollard", "-preset", "light", "-lit=false", "-json", "-out", outUnlit}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("unlit light exit %d, stderr=%s", code, stderr.String())
	}
	var unlitDoc mblxResult
	if err := json.Unmarshal(stdout.Bytes(), &unlitDoc); err != nil {
		t.Fatalf("unmarshal unlit: %v", err)
	}
	if unlitDoc.Lit || slices.Contains(unlitDoc.Materials, "bollard_led") {
		t.Fatalf("expected unlit light preset without bollard_led, got %+v", unlitDoc)
	}

	// Test all supported color names and plain text output.
	for _, col := range []string{"yellow", "black", "steel", "rusted", "bronze"} {
		outCol := filepath.Join(dir, "col_"+col+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{"gen", "mesh", "bollard", "-preset", "victorian", "-color", col, "-out", outCol}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("color %s exit %d, stderr=%s", col, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outCol) || !strings.Contains(stdout.String(), "color="+col) {
			t.Fatalf("unexpected plain stdout for %s: %q", col, stdout.String())
		}
	}
}

func TestMeshBollardDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{"gen", "mesh", "bollard", "-preset", "chain", "-count", "3", "-seed", "99", "-out", outA}
	argsB := []string{"gen", "mesh", "bollard", "-preset", "chain", "-count", "3", "-seed", "99", "-out", outB}

	var stdout, stderr bytes.Buffer
	if code := Run(argsA, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run A failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsB, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("run B failed: %d %s", code, stderr.String())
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
		t.Fatalf("expected byte-identical GLB outputs for identical seed, got %d vs %d bytes", len(bytesA), len(bytesB))
	}
}

func TestMeshBollardUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "bollard"},
		{"gen", "mesh", "bollard", "extra.glb", "-out", outPath},
		{"gen", "mesh", "bollard", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "bollard", "-color", "purple", "-out", outPath},
		{"gen", "mesh", "bollard", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "bollard", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "bollard", "-count", "0", "-out", outPath},
		{"gen", "mesh", "bollard", "-count", "6", "-out", outPath},
		{"gen", "mesh", "bollard", "-spacing", "0", "-out", outPath},
		{"gen", "mesh", "bollard", "-spacing", "-0.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
