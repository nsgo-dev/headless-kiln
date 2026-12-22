package meshgo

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

func mgpdVerifyParts(t *testing.T, label string, parts []scenemodel.Part) {
	t.Helper()
	if len(parts) == 0 {
		t.Fatalf("%s: expected non-empty parts", label)
	}
	for _, part := range parts {
		nVerts := uint32(len(part.Mesh.Positions))
		if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
			t.Fatalf("%s part %d mismatched attribute counts", label, part.MeshID)
		}
		if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
			t.Fatalf("%s part %d invalid index count %d", label, part.MeshID, len(part.Mesh.Indices))
		}
		for _, p := range part.Mesh.Positions {
			if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
				math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
				t.Fatalf("%s non-finite position: %+v", label, p)
			}
		}
		for _, n := range part.Mesh.Normals {
			mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
				t.Fatalf("%s non-unit normal %+v (len=%v)", label, n, mag)
			}
		}
		for _, uv := range part.Mesh.UVs {
			if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
				math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
				t.Fatalf("%s non-finite UV: %+v", label, uv)
			}
		}
		for _, idx := range part.Mesh.Indices {
			if idx >= nVerts {
				t.Fatalf("%s index %d out of range [0, %d)", label, idx, nVerts)
			}
		}
	}
}

func TestMeshGolemPedestalStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"stone", 5},
		{"clockwork", 5},
		{"arcane", 5},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "golempedestal",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgpdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Tiers != mgpdDefaultTiers ||
				doc.Pillars != mgpdDefaultPillars || !doc.Awakened ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("style %s degenerate bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mgpdBuildScene(mgpdOptions{
				style:    tc.name,
				width:    mgpdDefaultWidth,
				depth:    mgpdDefaultDepth,
				height:   mgpdDefaultHeight,
				tiers:    mgpdDefaultTiers,
				pillars:  mgpdDefaultPillars,
				awakened: true,
				seed:     1,
			})
			if err != nil {
				t.Fatalf("mgpdBuildScene(%s): %v", tc.name, err)
			}
			mgpdVerifyParts(t, tc.name, built.Drawables[0].Parts)
		})
	}
}

func TestMeshGolemPedestalFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical flags produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "golempedestal",
			"-style", "clockwork",
			"-width", "4.0",
			"-depth", "3.6",
			"-height", "4.4",
			"-tiers", "4",
			"-pillars", "6",
			"-awakened=true",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=clockwork") {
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
		t.Fatalf("expected deterministic byte-identical GLBs, got different outputs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Pillars 0 vs 4 vs 8 monotonically increases triangle count.
	_, repP0, err := mgpdBuildScene(mgpdOptions{style: "stone", tiers: 3, pillars: 0, awakened: true, seed: 1})
	if err != nil {
		t.Fatalf("build pillars=0: %v", err)
	}
	_, repP4, err := mgpdBuildScene(mgpdOptions{style: "stone", tiers: 3, pillars: 4, awakened: true, seed: 1})
	if err != nil {
		t.Fatalf("build pillars=4: %v", err)
	}
	_, repP8, err := mgpdBuildScene(mgpdOptions{style: "stone", tiers: 3, pillars: 8, awakened: true, seed: 1})
	if err != nil {
		t.Fatalf("build pillars=8: %v", err)
	}
	if !(repP0.Triangles < repP4.Triangles && repP4.Triangles < repP8.Triangles) {
		t.Fatalf("expected tris(0)=%d < tris(4)=%d < tris(8)=%d", repP0.Triangles, repP4.Triangles, repP8.Triangles)
	}

	// Tiers 1 vs 5 increases triangle count.
	_, repT1, err := mgpdBuildScene(mgpdOptions{style: "arcane", tiers: 1, pillars: 4, awakened: true, seed: 2})
	if err != nil {
		t.Fatalf("build tiers=1: %v", err)
	}
	_, repT5, err := mgpdBuildScene(mgpdOptions{style: "arcane", tiers: 5, pillars: 4, awakened: true, seed: 2})
	if err != nil {
		t.Fatalf("build tiers=5: %v", err)
	}
	if repT5.Triangles <= repT1.Triangles {
		t.Fatalf("expected tiers=5 (%d tris) > tiers=1 (%d tris)", repT5.Triangles, repT1.Triangles)
	}

	// Awakened=false dims core emission and lowers arcane monolith levitation height.
	builtAwake, repAwake, err := mgpdBuildScene(mgpdOptions{style: "arcane", tiers: 3, pillars: 0, awakened: true, seed: 3})
	if err != nil {
		t.Fatalf("build awakened: %v", err)
	}
	builtDormant, repDormant, err := mgpdBuildScene(mgpdOptions{style: "arcane", tiers: 3, pillars: 0, awakened: false, seed: 3})
	if err != nil {
		t.Fatalf("build dormant: %v", err)
	}
	if repDormant.BoundsMax[1] >= repAwake.BoundsMax[1] {
		t.Fatalf("expected dormant arcane height (%.4f) < awakened height (%.4f)", repDormant.BoundsMax[1], repAwake.BoundsMax[1])
	}
	awakeCore := builtAwake.Drawables[0].Parts[len(builtAwake.Drawables[0].Parts)-1].Material.Emissive
	dormantCore := builtDormant.Drawables[0].Parts[len(builtDormant.Drawables[0].Parts)-1].Material.Emissive
	if dormantCore.Z >= awakeCore.Z {
		t.Fatalf("expected dormant core emissive (%.3f) < awakened emissive (%.3f)", dormantCore.Z, awakeCore.Z)
	}

	// Non-uniform scaling preserves unit normals and scales bounds proportionally.
	_, rep1x, err := mgpdBuildScene(mgpdOptions{style: "stone", width: mgpdDefaultWidth, depth: mgpdDefaultDepth, height: mgpdDefaultHeight, tiers: 3, pillars: 4, awakened: true, seed: 5})
	if err != nil {
		t.Fatalf("build 1x: %v", err)
	}
	builtScaled, repScaled, err := mgpdBuildScene(mgpdOptions{style: "stone", width: mgpdDefaultWidth * 2, depth: mgpdDefaultDepth * 1.5, height: mgpdDefaultHeight * 1.25, tiers: 3, pillars: 4, awakened: true, seed: 5})
	if err != nil {
		t.Fatalf("build scaled: %v", err)
	}
	mgpdVerifyParts(t, "scaled", builtScaled.Drawables[0].Parts)
	if math.Abs(repScaled.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", repScaled.BoundsMin)
	}
	spanX1 := rep1x.BoundsMax[0] - rep1x.BoundsMin[0]
	spanX2 := repScaled.BoundsMax[0] - repScaled.BoundsMin[0]
	if math.Abs(spanX2-2*spanX1) > 1e-3 {
		t.Fatalf("expected 2x width span %.4f, got %.4f", 2*spanX1, spanX2)
	}
	spanY1 := rep1x.BoundsMax[1] - rep1x.BoundsMin[1]
	spanY2 := repScaled.BoundsMax[1] - repScaled.BoundsMin[1]
	if math.Abs(spanY2-1.25*spanY1) > 1e-3 {
		t.Fatalf("expected 1.25x height span %.4f, got %.4f", 1.25*spanY1, spanY2)
	}
}

func TestMeshGolemPedestalInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "golempedestal"}},
		{"positional_arg", []string{"gen", "mesh", "golempedestal", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "golempedestal", "-o", out, "-style", "wood"}},
		{"bad_width", []string{"gen", "mesh", "golempedestal", "-o", out, "-width", "0"}},
		{"bad_depth", []string{"gen", "mesh", "golempedestal", "-o", out, "-depth", "-1"}},
		{"bad_height", []string{"gen", "mesh", "golempedestal", "-o", out, "-height", "0"}},
		{"tiers_low", []string{"gen", "mesh", "golempedestal", "-o", out, "-tiers", "0"}},
		{"tiers_high", []string{"gen", "mesh", "golempedestal", "-o", out, "-tiers", "7"}},
		{"pillars_low", []string{"gen", "mesh", "golempedestal", "-o", out, "-pillars", "-1"}},
		{"pillars_high", []string{"gen", "mesh", "golempedestal", "-o", out, "-pillars", "9"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
