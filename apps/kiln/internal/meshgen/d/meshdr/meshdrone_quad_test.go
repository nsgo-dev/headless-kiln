package meshdr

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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshDroneQuadAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name       string
		wantRotors int
		wantMats   []string
		minTris    int
	}{
		{
			name:       "cinema",
			wantRotors: 4,
			wantMats: []string{
				"carbon_matte",
				"canopy_shell",
				"motor_copper",
				"aluminum_machined",
				"lens_glass",
				"led_nav_red",
				"led_nav_green",
				"led_beacon",
			},
			minTris: 1500,
		},
		{
			name:       "recon",
			wantRotors: 4,
			wantMats: []string{
				"carbon_matte",
				"canopy_shell",
				"motor_copper",
				"aluminum_machined",
				"lens_glass",
				"led_nav_red",
				"led_nav_green",
				"led_beacon",
			},
			minTris: 2500,
		},
		{
			name:       "cargo",
			wantRotors: 6,
			wantMats: []string{
				"carbon_matte",
				"canopy_shell",
				"motor_copper",
				"aluminum_machined",
				"lens_glass",
				"cargo_parcel",
				"led_nav_red",
				"led_nav_green",
				"led_beacon",
			},
			minTris: 2000,
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "drone",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh drone %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdrnqResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Rotors != tc.wantRotors || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Triangles < tc.minTris || doc.Vertices == 0 || !doc.HasUVs || !doc.HasTangents {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d uvs=%t tans=%t",
					tc.name, doc.Vertices, doc.Triangles, doc.HasUVs, doc.HasTangents)
			}
			if !slices.Equal(doc.Materials, tc.wantMats) {
				t.Fatalf("%s materials = %v, want %v", tc.name, doc.Materials, tc.wantMats)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: bounds=%+v", tc.name, doc.Bounds)
			}
			if doc.Width <= 0.4 || doc.Depth <= 0.4 || doc.Height <= 0.15 {
				t.Fatalf("%s dimensions too small: %.3fx%.3fx%.3f", tc.name, doc.Width, doc.Depth, doc.Height)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != len(tc.wantMats) {
				t.Fatalf("%s glTF material count %d != %d", tc.name, len(g.Materials), len(tc.wantMats))
			}

			built, _, err := mdrnqBuildScene(mdrnqOptions{
				Style: tc.name,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mdrnqBuildScene %s: %v", tc.name, err)
			}
			mdrnqAssertBuiltValid(t, tc.name, built)
		})
	}
}

func mdrnqAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
	t.Helper()
	if len(built.Drawables) == 0 {
		t.Fatalf("%s: no drawables", label)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			nVerts := uint32(len(part.Mesh.Positions))
			if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) || len(part.Mesh.Tangents) != int(nVerts) {
				t.Fatalf("%s part %s attribute count mismatch (pos=%d nrm=%d uv=%d tan=%d)",
					label, part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs), len(part.Mesh.Tangents))
			}
			if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s part %s invalid index count %d", label, part.Material.Name, len(part.Mesh.Indices))
			}
			for _, idx := range part.Mesh.Indices {
				if idx >= nVerts {
					t.Fatalf("%s part %s index %d out of bounds (%d)", label, part.Material.Name, idx, nVerts)
				}
			}
			for _, v := range part.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
					math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s part %s has non-finite vertex %v", label, part.Material.Name, v)
				}
			}
			for _, uv := range part.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
					math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s part %s has non-finite UV %v", label, part.Material.Name, uv)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
		}
	}
}

func TestMeshDroneQuadSpinAndLitVariations(t *testing.T) {
	dir := t.TempDir()
	outSpin0 := filepath.Join(dir, "spin0.glb")
	outSpin45 := filepath.Join(dir, "spin45.glb")

	for _, tc := range []struct {
		out  string
		spin string
	}{
		{outSpin0, "0"},
		{outSpin45, "45"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "drone",
			"-style", "cinema",
			"-rotor-angle", tc.spin,
			"-seed", "7",
			"-o", tc.out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("spin=%s exit %d stderr=%s", tc.spin, code, stderr.String())
		}
	}

	b0, err := os.ReadFile(outSpin0)
	if err != nil {
		t.Fatalf("read spin0: %v", err)
	}
	b45, err := os.ReadFile(outSpin45)
	if err != nil {
		t.Fatalf("read spin45: %v", err)
	}
	if bytes.Equal(b0, b45) {
		t.Fatalf("expected -spin 45 to produce rotated propeller geometry distinct from -spin 0")
	}

	builtLit, _, err := mdrnqBuildScene(mdrnqOptions{Style: "recon", Lit: true, Seed: 3})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := mdrnqBuildScene(mdrnqOptions{Style: "recon", Lit: false, Seed: 3})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}

	litGlow := false
	for _, part := range builtLit.Drawables[0].Parts {
		if strings.HasPrefix(part.Material.Name, "led_") {
			e := part.Material.Emissive
			if e.X > 0.5 || e.Y > 0.5 || e.Z > 0.5 {
				litGlow = true
			}
		}
	}
	if !litGlow {
		t.Fatalf("expected emissive glow on LED materials when -lit=true")
	}

	for _, part := range builtDark.Drawables[0].Parts {
		if strings.HasPrefix(part.Material.Name, "led_") {
			e := part.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected zero emissive on %s when -lit=false, got %+v", part.Material.Name, e)
			}
		}
	}
}

func TestMeshDroneQuadDimensionsAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "custom_cargo.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "drone",
		"-style", "cargo",
		"-width", "1.6",
		"-depth", "1.5",
		"-height", "0.7",
		"-rotor-angle", "22.5",
		"-glow=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom cargo exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=cargo") ||
		!strings.Contains(outText, "rotors=6") || !strings.Contains(outText, "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}

	built, rep, err := mdrnqBuildScene(mdrnqOptions{
		Style:  "cargo",
		Width:  1.6,
		Depth:  1.5,
		Height: 0.7,
		Spin:   22.5,
		Lit:    false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("dim cargo: %v", err)
	}
	mdrnqAssertBuiltValid(t, "cargo-scaled", built)
	if math.Abs(rep.Width-1.6) > 1e-3 || math.Abs(rep.Depth-1.5) > 1e-3 || math.Abs(rep.Height-0.7) > 1e-3 {
		t.Fatalf("expected 1.6x1.5x0.7, got %.4fx%.4fx%.4f", rep.Width, rep.Depth, rep.Height)
	}
	if math.Abs(rep.Bounds.Min[1]) > 1e-5 {
		t.Fatalf("custom cargo not grounded: %+v", rep.Bounds)
	}
}

func TestMeshDroneQuadDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "123"},
		{outB, "123"},
		{outC, "456"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "drone",
			"-style", "cinema",
			"-rotor-angle", "15",
			"-seed", tc.seed,
			"-o", tc.out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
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
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("identical seed produced non-deterministic GLB output")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("different seeds produced identical GLB output")
	}
}

func TestMeshDroneQuadCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "drone", "-style", "cinema"},
		{"gen", "mesh", "drone", "-style", "cinema", "extra.glb", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "octocopter", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "cinema", "-width", "0.05", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "cinema", "-width", "10", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "cinema", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "cinema", "-height", "0.02", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "cinema", "-height", "4.0", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "cinema", "-rotor-angle", "NaN", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "cinema", "-rotor-angle", "Inf", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "recon", "-span", "1", "-o", outPath},
		{"gen", "mesh", "drone", "-style", "quad", "-width", "1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
