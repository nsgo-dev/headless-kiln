package meshdh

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

func TestMeshDhowSailAllStylesJSON(t *testing.T) {
	cases := []struct {
		style        string
		minMaterials int
	}{
		{"sambuk", 11},
		{"jalboot", 11},
		{"baghlah", 11},
	}

	dir := t.TempDir()
	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "dhowsail",
				"-o", outPath,
				"-style", tc.style,
				"-width", "4.4",
				"-depth", "14.0",
				"-height", "12.0",
				"-sail", "0.85",
				"-lit=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh dhowsail %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mdhwsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.style || !doc.Lit || doc.Seed != 42 || math.Abs(doc.Sail-0.85) > 1e-6 {
				t.Fatalf("unexpected report fields: %+v", doc)
			}
			if len(doc.Materials) < tc.minMaterials || doc.Submeshes != len(doc.Materials) || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected mesh stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("BoundsMin[1] = %v, want 0 (grounded on y=0)", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < 8.0 {
				t.Fatalf("BoundsMax[1] = %v, expected tall rigged dhow", doc.BoundsMax[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != len(doc.Materials) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), len(doc.Materials))
			}
		})
	}
}

func TestMeshDhowSailMeshValidity(t *testing.T) {
	for _, style := range mdhwsStyles() {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mdhwsBuildScene(mdhwsOptions{
				Style:  style,
				Width:  mdhwsDefaultWidth,
				Depth:  mdhwsDefaultDepth,
				Height: mdhwsDefaultHeight,
				Sail:   mdhwsDefaultSail,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mdhwsBuildScene(%s): %v", style, err)
			}
			if rep.Vertices == 0 || rep.Triangles == 0 {
				t.Fatalf("empty mesh for %s", style)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("ungrounded mesh for %s: BoundsMin[1]=%v", style, rep.BoundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s: pos=%d norm=%d uv=%d",
							style, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("indices not multiple of 3 in %s/%s", style, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %d in %s/%s: %v", i, style, p.Material.Name, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %d in %s/%s: %v (len=%v)", i, style, p.Material.Name, n, l)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite uv at %d in %s/%s: %v", i, style, p.Material.Name, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("index %d out of range (%d >= %d) in %s/%s", i, idx, nPos, style, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func mdhwsLanternEmitSum(built *scenemodel.Built) (float32, bool) {
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			if p.Material.Name == "dhow_lantern_glow" {
				return p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z, true
			}
		}
	}
	return 0, false
}

func TestMeshDhowSailDeterminismSailAndLit(t *testing.T) {
	dir := t.TempDir()

	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, p := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "dhowsail", "-o", p, "-style", "baghlah", "-width", "5.0", "-depth", "16.5", "-height", "14.0", "-sail", "0.9", "-seed", "99",
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=baghlah") || !strings.Contains(stdout.String(), "sail=0.90") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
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
		t.Fatalf("non-deterministic GLB output (lenA=%d, lenB=%d)", len(bytesA), len(bytesB))
	}

	// Verify -lit=true sets non-zero emissive on dhow_lantern_glow while -lit=false clears it.
	builtLit, _, err := mdhwsBuildScene(mdhwsOptions{Style: "baghlah", Width: 4.2, Depth: 13.5, Height: 11.5, Sail: 0.8, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("build lit: %v", err)
	}
	builtDark, _, err := mdhwsBuildScene(mdhwsOptions{Style: "baghlah", Width: 4.2, Depth: 13.5, Height: 11.5, Sail: 0.8, Lit: false, Seed: 1})
	if err != nil {
		t.Fatalf("build dark: %v", err)
	}
	litSum, okLit := mdhwsLanternEmitSum(builtLit)
	darkSum, okDark := mdhwsLanternEmitSum(builtDark)
	if !okLit || !okDark {
		t.Fatalf("dhow_lantern_glow material missing (lit=%v, dark=%v)", okLit, okDark)
	}
	if litSum <= 1.0 || darkSum != 0 {
		t.Fatalf("unexpected lantern emissive sums: lit=%v dark=%v", litSum, darkSum)
	}

	// Verify -sail=0.0 (furled) vs -sail=1.0 (full billow) changes sail geometry and leeward X span.
	_, repFurled, err := mdhwsBuildScene(mdhwsOptions{Style: "sambuk", Width: 4.2, Depth: 13.5, Height: 11.5, Sail: 0.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build furled: %v", err)
	}
	_, repFull, err := mdhwsBuildScene(mdhwsOptions{Style: "sambuk", Width: 4.2, Depth: 13.5, Height: 11.5, Sail: 1.0, Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("build full sail: %v", err)
	}
	if repFull.Triangles <= repFurled.Triangles {
		t.Fatalf("expected billowing sail to have more triangles than furled sail: full=%d furled=%d", repFull.Triangles, repFurled.Triangles)
	}
	if repFull.BoundsMax[0] <= repFurled.BoundsMax[0]+0.2 {
		t.Fatalf("expected billowing sail to extend further leeward (+X): full=%v furled=%v", repFull.BoundsMax[0], repFurled.BoundsMax[0])
	}

	// Verify baghlah (two masts + stern gallery) has more geometry than jalboot at the same dimensions.
	_, repJalboot, err := mdhwsBuildScene(mdhwsOptions{Style: "jalboot", Width: 4.2, Depth: 13.5, Height: 11.5, Sail: 0.8, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("build jalboot: %v", err)
	}
	_, repBaghlah, err := mdhwsBuildScene(mdhwsOptions{Style: "baghlah", Width: 4.2, Depth: 13.5, Height: 11.5, Sail: 0.8, Lit: true, Seed: 5})
	if err != nil {
		t.Fatalf("build baghlah: %v", err)
	}
	if repBaghlah.Triangles <= repJalboot.Triangles {
		t.Fatalf("expected two-masted baghlah to have more triangles than jalboot: baghlah=%d jalboot=%d", repBaghlah.Triangles, repJalboot.Triangles)
	}
}

func TestMeshDhowSailCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "dhowsail"},
		{"gen", "mesh", "dhowsail", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "dhowsail", "-o", outPath, "extra"},
		{"gen", "mesh", "dhowsail", "-o", outPath, "-style", "unknown"},
		{"gen", "mesh", "dhowsail", "-o", outPath, "-width", "0.5"},
		{"gen", "mesh", "dhowsail", "-o", outPath, "-depth", "99"},
		{"gen", "mesh", "dhowsail", "-o", outPath, "-height", "0"},
		{"gen", "mesh", "dhowsail", "-o", outPath, "-sail", "-0.1"},
		{"gen", "mesh", "dhowsail", "-o", outPath, "-sail", "1.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
