package meshv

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

func TestMeshVRMachineStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"chair", "treadmill", "simulator"}
	wantMats := []string{
		"vrmachine_shell",
		"vrmachine_chassis",
		"vrmachine_metal",
		"vrmachine_leather",
		"vrmachine_rubber",
		"vrmachine_visor",
		"vrmachine_led_primary",
		"vrmachine_led_accent",
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "vrmachine",
				"-style", style,
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh vrmachine %s exit %d: stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mvrmResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != len(wantMats) {
				t.Fatalf("expected valid 8-material mesh, got verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			for _, m := range wantMats {
				if !slices.Contains(doc.Materials, m) {
					t.Fatalf("style %s missing material %q in %v", style, m, doc.Materials)
				}
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.Height < 1.5 || doc.Width < 0.8 || doc.Depth < 0.8 {
				t.Fatalf("style %s dimensions out of expected range: %.2fx%.2fx%.2fm", style, doc.Width, doc.Depth, doc.Height)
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
				t.Fatalf("glb materials=%d, want %d", len(g.Materials), doc.Submeshes)
			}

			// Verify geometry integrity directly via mvrmBuild.
			built, _, err := mvrmBuild(mvrmOptions{
				style: style,
				theme: mvrmDefaultTheme,
				seed:  7,
			})
			if err != nil {
				t.Fatalf("mvrmBuild(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts verts=%d indices=%d", style, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s attribute length mismatch", style, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if !mvrmIsFinite(float64(v.X)) || !mvrmIsFinite(float64(v.Y)) || !mvrmIsFinite(float64(v.Z)) {
							t.Fatalf("style %s part %s vertex %d non-finite: %v", style, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-2 {
							t.Fatalf("style %s part %s normal %d not unit-length (mag=%v): %v", style, p.Material.Name, i, mag, n)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if !mvrmIsFinite(float64(uv.X)) || !mvrmIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %s uv %d non-finite: %v", style, p.Material.Name, i, uv)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s index %d out of bounds (%d >= %d)", style, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshVRMachineThemesDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	for _, theme := range []string{"obsidian", "ivory", "arcade"} {
		t.Run("theme_"+theme, func(t *testing.T) {
			outPath := filepath.Join(dir, "theme_"+theme+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "vrmachine",
				"-style", "chair",
				"-theme", theme,
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("theme %s exit %d: stderr=%s", theme, code, stderr.String())
			}
			if !strings.Contains(stdout.String(), "theme="+theme) || !strings.Contains(stdout.String(), outPath) {
				t.Fatalf("unexpected plain stdout: %q", stdout.String())
			}
		})
	}

	// Verify explicit dimension scaling.
	scaledPath := filepath.Join(dir, "scaled.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "vrmachine",
		"-style", "simulator",
		"-width", "1.80",
		"-depth", "2.40",
		"-height", "2.10",
		"-json",
		"-o", scaledPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("scaled run exit %d: stderr=%s", code, stderr.String())
	}
	var scaledDoc mvrmResult
	if err := json.Unmarshal(stdout.Bytes(), &scaledDoc); err != nil {
		t.Fatalf("unmarshal scaled: %v", err)
	}
	if math.Abs(scaledDoc.Width-1.80) > 1e-3 || math.Abs(scaledDoc.Depth-2.40) > 1e-3 || math.Abs(scaledDoc.Height-2.10) > 1e-3 {
		t.Fatalf("scaled dimensions mismatch: got %.4fx%.4fx%.4f, want 1.80x2.40x2.10",
			scaledDoc.Width, scaledDoc.Depth, scaledDoc.Height)
	}

	// Verify byte-for-byte determinism for identical seeds and variation across seeds.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")
	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "42"},
		{outB, "42"},
		{outC, "99"},
	} {
		var so, se bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "vrmachine",
			"-style", "treadmill",
			"-seed", tc.seed,
			"-o", tc.out,
		}, nil, &so, &se); code != ExitOK {
			t.Fatalf("det run seed=%s exit %d: %s", tc.seed, code, se.String())
		}
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("identical seed produced non-deterministic GLB output")
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("different seeds produced identical GLB output")
	}
}

func TestMeshVRMachineUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_o", args: []string{"gen", "mesh", "vrmachine"}},
		{name: "bad_style", args: []string{"gen", "mesh", "vrmachine", "-style", "unknown", "-o", outPath}},
		{name: "bad_theme", args: []string{"gen", "mesh", "vrmachine", "-theme", "neon", "-o", outPath}},
		{name: "neg_width", args: []string{"gen", "mesh", "vrmachine", "-width", "-1", "-o", outPath}},
		{name: "neg_depth", args: []string{"gen", "mesh", "vrmachine", "-depth", "-0.5", "-o", outPath}},
		{name: "neg_height", args: []string{"gen", "mesh", "vrmachine", "-height", "-2", "-o", outPath}},
		{name: "positional", args: []string{"gen", "mesh", "vrmachine", "-o", outPath, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
