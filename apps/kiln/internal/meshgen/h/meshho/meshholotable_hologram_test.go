package meshho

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
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshHologramTableAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name       string
		defaultMat string
	}{
		{"starmap", "titanium"},
		{"terrain", "military"},
		{"citygrid", "cyber"},
	}
	wantMats := []string{
		"holotable_hull",
		"holotable_frame",
		"holotable_trim",
		"holotable_lens_glass",
		"holotable_console",
		"holotable_accent",
		"holotable_holo_primary",
		"holotable_holo_secondary",
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "holotable",
				"-o", outPath,
				"-preset", tc.name,
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh holotable %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhlgtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != tc.name || doc.Material != tc.defaultMat || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != len(wantMats) {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded mesh (boundsMin[1]==0), got %v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.25 {
				t.Fatalf("expected floating hologram height > 1.25m, got boundsMax=%v", doc.BoundsMax)
			}
			for _, m := range wantMats {
				if !slices.Contains(doc.Materials, m) {
					t.Fatalf("style %s missing expected material %q in %v", tc.name, m, doc.Materials)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB material count = %d, want %d", len(g.Materials), doc.Submeshes)
			}
		})
	}
}

func TestMeshHologramTableFlagsDimensionsAndMaterials(t *testing.T) {
	// Verify custom width/depth/height fit bounds accurately.
	_, repSized, err := mhlgtBuild(mhlgtOptions{
		Style:    "terrain",
		Width:    3.2,
		Depth:    2.2,
		Height:   1.8,
		Material: "obsidian",
		Lit:      true,
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("mhlgtBuild sized: %v", err)
	}
	if repSized.Material != "obsidian" {
		t.Fatalf("material = %q, want obsidian", repSized.Material)
	}
	if math.Abs(repSized.Width-3.2) > 1e-2 {
		t.Fatalf("width = %.4f, want 3.2", repSized.Width)
	}
	if math.Abs(repSized.Depth-2.2) > 1e-2 {
		t.Fatalf("depth = %.4f, want 2.2", repSized.Depth)
	}
	if math.Abs(repSized.Height-1.8) > 1e-2 {
		t.Fatalf("height = %.4f, want 1.8", repSized.Height)
	}

	// Verify all material presets build cleanly.
	for _, mat := range []string{"titanium", "obsidian", "military", "cyber", "brass"} {
		_, rep, err := mhlgtBuild(mhlgtOptions{Style: "starmap", Material: mat, Lit: true, Seed: 1})
		if err != nil {
			t.Fatalf("mhlgtBuild material %s: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("material = %q, want %q", rep.Material, mat)
		}
	}

	// Verify -lit=false omits floating hologram geometry and disables emissive factors across all styles.
	for _, style := range []string{"starmap", "terrain", "citygrid"} {
		builtOff, repOff, err := mhlgtBuild(mhlgtOptions{Style: style, Lit: false, Seed: 2})
		if err != nil {
			t.Fatalf("mhlgtBuild %s lit=false: %v", style, err)
		}
		builtOn, repOn, err := mhlgtBuild(mhlgtOptions{Style: style, Lit: true, Seed: 2})
		if err != nil {
			t.Fatalf("mhlgtBuild %s lit=true: %v", style, err)
		}
		if repOff.Height >= repOn.Height-0.25 {
			t.Fatalf("expected -lit=false to omit floating hologram on %s: off=%.3f on=%.3f", style, repOff.Height, repOn.Height)
		}
		if repOff.Submeshes != repOn.Submeshes-2 {
			t.Fatalf("expected -lit=false to omit 2 hologram submeshes on %s: off=%d on=%d", style, repOff.Submeshes, repOn.Submeshes)
		}
		for _, p := range builtOff.Drawables[0].Parts {
			em := p.Material.Emissive
			if em.X != 0 || em.Y != 0 || em.Z != 0 {
				t.Fatalf("expected zero emissive when Lit=false on %s/%s, got %+v", style, p.Material.Name, em)
			}
		}

		holoBlendCount := 0
		emissiveCount := 0
		for _, p := range builtOn.Drawables[0].Parts {
			em := p.Material.Emissive
			if em.X > 0 || em.Y > 0 || em.Z > 0 {
				emissiveCount++
			}
			if strings.HasPrefix(p.Material.Name, "holotable_holo_") && p.Material.AlphaMode == render3d.AlphaBlend {
				holoBlendCount++
			}
		}
		if emissiveCount != 4 {
			t.Fatalf("expected 4 emissive materials when Lit=true on %s, got %d", style, emissiveCount)
		}
		if holoBlendCount != 2 {
			t.Fatalf("expected 2 translucent AlphaBlend hologram submeshes on %s, got %d", style, holoBlendCount)
		}
	}

	// Verify non-JSON text output.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "citygrid.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "holotable",
		"-o", outPath,
		"-preset", "citygrid",
		"-finish", "brass",
		"-lit=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("non-json exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=citygrid") ||
		!strings.Contains(stdout.String(), "material=brass") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestMeshHologramTableDeterminismAndMeshValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mhlgtOptions{
		Style:    "citygrid",
		Width:    2.7,
		Depth:    1.8,
		Height:   1.7,
		Material: "cyber",
		Lit:      true,
		Seed:     42,
	}
	if _, err := mhlgtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhlgtWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("non-deterministic GLB output for identical seed/options")
	}

	// Validate finite positions, unit normals, and valid triangle indices across all styles.
	for _, style := range []string{"starmap", "terrain", "citygrid"} {
		built, _, err := mhlgtBuild(mhlgtOptions{Style: style, Lit: true, Seed: 11})
		if err != nil {
			t.Fatalf("build %s: %v", style, err)
		}
		for _, p := range built.Drawables[0].Parts {
			nVerts := len(p.Mesh.Positions)
			if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s/%s: attribute length mismatch pos=%d norm=%d uv=%d",
					style, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s/%s: index count %d not divisible by 3", style, p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s/%s: non-finite vertex[%d]=%+v", style, p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(nl) || math.Abs(nl-1.0) > 1e-3 {
					t.Fatalf("%s/%s: non-unit normal[%d]=%+v (len=%v)", style, p.Material.Name, i, n, nl)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s/%s: index[%d]=%d out of range (%d)", style, p.Material.Name, i, idx, nVerts)
				}
			}
		}
	}
}

func TestMeshHologramTableUsageErrorsAndHelp(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "x.glb")

	cases := [][]string{
		{"gen", "mesh", "holotable"},
		{"gen", "mesh", "holotable", "-o", out, "extra-arg"},
		{"gen", "mesh", "holotable", "-o", out, "-preset", "unknown"},
		{"gen", "mesh", "holotable", "-o", out, "-preset", "starmap", "-finish", "wood"},
		{"gen", "mesh", "holotable", "-o", out, "-preset", "starmap", "-width", "0.5"},
		{"gen", "mesh", "holotable", "-o", out, "-preset", "starmap", "-depth", "9.0"},
		{"gen", "mesh", "holotable", "-o", out, "-preset", "starmap", "-height", "0.2"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args=%v: exit=%d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Ensure -h displays help rather than being shadowed by a custom flag.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "holotable", "-h"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen mesh holotable -h exit=%d, want ExitOK; stderr=%s", code, stderr.String())
	}
}

func TestMeshHologramTableFlagsRejectedElsewhere(t *testing.T) {
	out := filepath.Join(t.TempDir(), "x.glb")
	for _, args := range [][]string{
		{"gen", "mesh", "holotable", "-preset", "terrain", "-scale", "2", "-o", out},
		{"gen", "mesh", "holotable", "-preset", "citygrid", "-rings=false", "-o", out},
		{"gen", "mesh", "holotable", "-preset", "starmap", "-finish", "gold", "-o", out},
		{"gen", "mesh", "holotable", "-preset", "planet", "-width", "2", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage error; stderr=%s", args, code, stderr.String())
		}
	}
}
