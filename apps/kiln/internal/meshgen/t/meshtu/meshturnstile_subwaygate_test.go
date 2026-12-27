package meshtu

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func msbgAssertValidParts(t *testing.T, label string, parts []scenemodel.Part) {
	t.Helper()
	if len(parts) == 0 {
		t.Fatalf("%s: expected non-empty parts", label)
	}
	for _, p := range parts {
		nVerts := uint32(len(p.Mesh.Positions))
		if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
			t.Fatalf("%s part %s attribute length mismatch", label, p.Material.Name)
		}
		if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
			t.Fatalf("%s part %s invalid index count %d", label, p.Material.Name, len(p.Mesh.Indices))
		}
		for _, pos := range p.Mesh.Positions {
			if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
				math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
				t.Fatalf("%s part %s has non-finite position %v", label, p.Material.Name, pos)
			}
		}
		for _, n := range p.Mesh.Normals {
			l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
				t.Fatalf("%s part %s has non-unit normal %v (len=%v)", label, p.Material.Name, n, l)
			}
		}
		for _, idx := range p.Mesh.Indices {
			if idx >= nVerts {
				t.Fatalf("%s part %s index %d out of range [0,%d)", label, p.Material.Name, idx, nVerts)
			}
		}
	}
}

func TestMeshSubwayGateStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minMaterials int
		minHeight    float64
	}{
		{name: "metro", minMaterials: 8, minHeight: 0.90},
		{name: "nyc", minMaterials: 8, minHeight: 0.90},
		{name: "cyber", minMaterials: 8, minHeight: 2.20},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{msbgCommand}, []string{
				"gen", "mesh", "turnstile",
				"-style", tc.name,
				"-lanes", "2",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh turnstile %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msbgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Lanes != 2 || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("style %s unexpectedly short: bounds_max=%v (want >= %.2f)", tc.name, doc.BoundsMax, tc.minHeight)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("style %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}

			built, _, err := msbgBuildScene(msbgOptions{
				Style: tc.name,
				Lanes: 2,
				Open:  0.25,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("msbgBuildScene %s: %v", tc.name, err)
			}
			msbgAssertValidParts(t, tc.name, built.Drawables[0].Parts)
		})
	}
}

func TestMeshSubwayGateFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{msbgCommand}, []string{
			"gen", "mesh", "turnstile",
			"-style", "cyber",
			"-lanes", "3",
			"-open", "0.6",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=cyber") || !strings.Contains(stdout.String(), "lanes=3") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read det_a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read det_b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical GLB output")
	}

	// -lanes increases overall bank width and vertex count.
	_, oneLane, err := msbgBuildScene(msbgOptions{Style: "metro", Lanes: 1, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("1-lane build: %v", err)
	}
	_, fourLanes, err := msbgBuildScene(msbgOptions{Style: "metro", Lanes: 4, Lit: true, Seed: 7})
	if err != nil {
		t.Fatalf("4-lane build: %v", err)
	}
	if fourLanes.Width <= oneLane.Width*2.5 || fourLanes.Vertices <= oneLane.Vertices*2 {
		t.Fatalf("expected 4 lanes to significantly increase width and verts: 1-lane=%+v 4-lane=%+v", oneLane, fourLanes)
	}

	// -open changes barrier/rotor geometry across all 3 styles.
	for _, style := range []string{"metro", "nyc", "cyber"} {
		closedPath := filepath.Join(dir, style+"_closed.glb")
		openPath := filepath.Join(dir, style+"_open.glb")
		if _, err := msbgWriteGLB(closedPath, msbgOptions{Style: style, Lanes: 2, Open: 0.0, Lit: true, Seed: 5}); err != nil {
			t.Fatalf("%s closed write: %v", style, err)
		}
		if _, err := msbgWriteGLB(openPath, msbgOptions{Style: style, Lanes: 2, Open: 1.0, Lit: true, Seed: 5}); err != nil {
			t.Fatalf("%s open write: %v", style, err)
		}
		b0, _ := os.ReadFile(closedPath)
		b1, _ := os.ReadFile(openPath)
		if bytes.Equal(b0, b1) {
			t.Fatalf("style %s: expected -open 1.0 to alter barrier/rotor geometry", style)
		}
	}

	// Custom -width, -depth, -height overrides produce exact requested dimensions and valid unit normals.
	builtScaled, repScaled, err := msbgBuildScene(msbgOptions{
		Style:  "metro",
		Lanes:  2,
		Open:   0.3,
		Width:  3.2,
		Depth:  1.9,
		Height: 1.15,
		Lit:    false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("custom dimension build: %v", err)
	}
	if math.Abs(repScaled.Width-3.2) > 1e-3 || math.Abs(repScaled.Depth-1.9) > 1e-3 || math.Abs(repScaled.Height-1.15) > 1e-3 {
		t.Fatalf("unexpected custom dimensions: got %.4fx%.4fx%.4f, want 3.2x1.9x1.15", repScaled.Width, repScaled.Depth, repScaled.Height)
	}
	msbgAssertValidParts(t, "custom_scaled", builtScaled.Drawables[0].Parts)
}

func TestMeshSubwayGateUsageErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "err.glb")
	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_o", args: []string{"gen", "mesh", "turnstile"}},
		{name: "positional_arg", args: []string{"gen", "mesh", "turnstile", "-o", validOut, "extra"}},
		{name: "bad_style", args: []string{"gen", "mesh", "turnstile", "-o", validOut, "-style", "medieval"}},
		{name: "lanes_zero", args: []string{"gen", "mesh", "turnstile", "-o", validOut, "-lanes", "0"}},
		{name: "lanes_too_many", args: []string{"gen", "mesh", "turnstile", "-o", validOut, "-lanes", "9"}},
		{name: "open_negative", args: []string{"gen", "mesh", "turnstile", "-o", validOut, "-open", "-0.1"}},
		{name: "open_gt_one", args: []string{"gen", "mesh", "turnstile", "-o", validOut, "-open", "1.2"}},
		{name: "neg_width", args: []string{"gen", "mesh", "turnstile", "-o", validOut, "-width", "-1"}},
		{name: "neg_depth", args: []string{"gen", "mesh", "turnstile", "-o", validOut, "-depth", "-1"}},
		{name: "neg_height", args: []string{"gen", "mesh", "turnstile", "-o", validOut, "-height", "-1"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := clikit.Run([]*clikit.Command{msbgCommand}, tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
