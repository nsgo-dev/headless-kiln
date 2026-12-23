package meshcy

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

func TestMeshCyberBikeAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"street", "lightcycle", "hover"}
	wantMats := []string{
		"cyberbike_body",
		"cyberbike_chassis",
		"cyberbike_chrome",
		"cyberbike_rubber",
		"cyberbike_glass",
		"cyberbike_neon_primary",
		"cyberbike_neon_accent",
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cyberbike",
				"-o", outPath,
				"-style", style,
				"-seed", "17",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh cyberbike %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mcybkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices < 500 || doc.Triangles < 300 || doc.Submeshes != len(wantMats) {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded bike (boundsMin[1]==0), got %v", doc.BoundsMin)
			}
			if doc.Depth < 1.5 || doc.Height < 0.7 || doc.Width < 0.5 {
				t.Fatalf("unexpected dimensions: w=%.3f h=%.3f d=%.3f", doc.Width, doc.Height, doc.Depth)
			}
			for _, m := range wantMats {
				if !slices.Contains(doc.Materials, m) {
					t.Fatalf("missing material %q in %v", m, doc.Materials)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB material count = %d, want %d", len(g.Materials), doc.Submeshes)
			}

			// Verify finite vertices, unit normals, and valid UVs on built geometry.
			built, _, err := mcybkBuild(mcybkOptions{
				Style:     style,
				Lit:       true,
				Kickstand: true,
				Seed:      17,
			})
			if err != nil {
				t.Fatalf("mcybkBuild(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Positions) != len(p.Mesh.Normals) || len(p.Mesh.Positions) != len(p.Mesh.UVs) {
						t.Fatalf("part %s attribute length mismatch", p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite vertex in %s[%d]: %v", p.Material.Name, i, pos)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal in %s[%d]: %v (len=%.5f)", p.Material.Name, i, n, nl)
						}
					}
				}
			}
		})
	}
}

func TestMeshCyberBikeFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Neon theme variations.
	for _, neon := range []string{"cyan", "magenta", "red", "amber", "lime"} {
		outPath := filepath.Join(dir, "neon-"+neon+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "cyberbike",
			"-o", outPath,
			"-style", "lightcycle",
			"-neon", neon,
			"-json",
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("neon %s exit %d, stderr=%s", neon, code, stderr.String())
		}
		var doc mcybkResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if doc.Neon != neon {
			t.Fatalf("neon = %q, want %q", doc.Neon, neon)
		}
	}

	// Verify -lit=false zeros emissive channels and -kickstand=false removes kickstand geometry.
	builtLit, repLit, err := mcybkBuild(mcybkOptions{
		Style:     "street",
		Neon:      "cyan",
		Lit:       true,
		Kickstand: true,
		Seed:      5,
	})
	if err != nil {
		t.Fatalf("mcybkBuild lit: %v", err)
	}
	builtDark, repDark, err := mcybkBuild(mcybkOptions{
		Style:     "street",
		Neon:      "cyan",
		Lit:       false,
		Kickstand: false,
		Seed:      5,
	})
	if err != nil {
		t.Fatalf("mcybkBuild dark: %v", err)
	}
	if repDark.Triangles >= repLit.Triangles {
		t.Fatalf("expected fewer triangles without kickstand: dark=%d lit=%d", repDark.Triangles, repLit.Triangles)
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive when -lit=false on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}
	hasEmissive := false
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			hasEmissive = true
		}
	}
	if !hasEmissive {
		t.Fatalf("expected emissive neon materials when -lit=true")
	}

	// Custom dimensions match reported bounds.
	_, repSized, err := mcybkBuild(mcybkOptions{
		Style:     "hover",
		Width:     1.30,
		Depth:     3.20,
		Height:    1.45,
		Lit:       true,
		Kickstand: true,
		Seed:      9,
	})
	if err != nil {
		t.Fatalf("mcybkBuild sized: %v", err)
	}
	if math.Abs(repSized.Width-1.30) > 1e-3 || math.Abs(repSized.Depth-3.20) > 1e-3 || math.Abs(repSized.Height-1.45) > 1e-3 {
		t.Fatalf("sized bounds mismatch: got %.4fx%.4fx%.4f, want 1.30x1.45x3.20", repSized.Width, repSized.Height, repSized.Depth)
	}

	// Deterministic GLB output across runs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "cyberbike", "-o", out, "-style", "street", "-seed", "42"}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("deterministic run failed: %s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=street") || !strings.Contains(stdout.String(), out) {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLB outputs")
	}
}

func TestMeshCyberBikeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cyberbike"},
		{"gen", "mesh", "cyberbike", "extra.glb", "-o", outPath},
		{"gen", "mesh", "cyberbike", "-style", "chopper", "-o", outPath},
		{"gen", "mesh", "cyberbike", "-neon", "ultraviolet", "-o", outPath},
		{"gen", "mesh", "cyberbike", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "cyberbike", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "cyberbike", "-width", "4.0", "-o", outPath},
		{"gen", "mesh", "cyberbike", "-depth", "0.5", "-o", outPath},
		{"gen", "mesh", "cyberbike", "-depth", "7.5", "-o", outPath},
		{"gen", "mesh", "cyberbike", "-height", "0.3", "-o", outPath},
		{"gen", "mesh", "cyberbike", "-height", "4.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
