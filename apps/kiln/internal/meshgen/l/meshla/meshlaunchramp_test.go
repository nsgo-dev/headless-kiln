package meshla

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshLaunchRampStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mlncrStyleStunt, 7},
		{mlncrStyleMotocross, 7},
		{mlncrStyleSciFi, 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "launchramp",
				"-style", tc.name,
				"-length", "14",
				"-width", "6.5",
				"-height", "3.8",
				"-curve", "0.6",
				"-guardrails=true",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlncrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive || !doc.Guardrails {
				t.Fatalf("style %s expected lit=true, hasEmissive=true, guardrails=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.name)
			}

			// Verify mesh buffers directly via mlncrBuildScene.
			built, _, err := mlncrBuildScene(mlncrOptions{
				Style:      tc.name,
				Length:     14,
				Width:      6.5,
				Height:     3.8,
				Curve:      0.6,
				Guardrails: true,
				Lit:        true,
				Material:   mlncrDefaultMaterialForStyle(tc.name),
				Seed:       7,
			})
			if err != nil {
				t.Fatalf("mlncrBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if !mlncrIsFinite(float64(v.X)) || !mlncrIsFinite(float64(v.Y)) || !mlncrIsFinite(float64(v.Z)) {
							t.Fatalf("style %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("style %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if !mlncrIsFinite(float64(uv.X)) || !mlncrIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshLaunchRampDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "launchramp",
			"-style", "motocross",
			"-curve", "0.75",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("motocross run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=motocross") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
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
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	// -curve variation: straight wedge (0.0) vs steep kicker (1.0) produces distinct geometry.
	for _, style := range []string{mlncrStyleStunt, mlncrStyleMotocross, mlncrStyleSciFi} {
		outFlat := filepath.Join(dir, style+"_flat.glb")
		outSteep := filepath.Join(dir, style+"_steep.glb")
		defL, defW, defH := mlncrDefaultDims(style)
		mat := mlncrDefaultMaterialForStyle(style)
		if _, err := mlncrWriteGLB(outFlat, mlncrOptions{
			Style: style, Length: defL, Width: defW, Height: defH, Curve: 0.0, Guardrails: true, Lit: true, Material: mat, Seed: 3,
		}); err != nil {
			t.Fatalf("mlncrWriteGLB(%s flat): %v", style, err)
		}
		if _, err := mlncrWriteGLB(outSteep, mlncrOptions{
			Style: style, Length: defL, Width: defW, Height: defH, Curve: 1.0, Guardrails: true, Lit: true, Material: mat, Seed: 3,
		}); err != nil {
			t.Fatalf("mlncrWriteGLB(%s steep): %v", style, err)
		}
		bFlat, err := os.ReadFile(outFlat)
		if err != nil {
			t.Fatalf("read %s flat: %v", style, err)
		}
		bSteep, err := os.ReadFile(outSteep)
		if err != nil {
			t.Fatalf("read %s steep: %v", style, err)
		}
		if bytes.Equal(bFlat, bSteep) {
			t.Fatalf("style %s: expected -curve=0.0 and -curve=1.0 to produce distinct geometry", style)
		}
	}

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	_, repLit, err := mlncrBuildScene(mlncrOptions{
		Style: mlncrStyleSciFi, Length: 16, Width: 7.5, Height: 4.4, Curve: 0.55, Guardrails: true, Lit: true, Material: mlncrMatAlloy, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mlncrBuildScene lit: %v", err)
	}
	_, repUnlit, err := mlncrBuildScene(mlncrOptions{
		Style: mlncrStyleSciFi, Length: 16, Width: 7.5, Height: 4.4, Curve: 0.55, Guardrails: true, Lit: false, Material: mlncrMatAlloy, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mlncrBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%t unlit=%t", repLit.HasEmissive, repUnlit.HasEmissive)
	}

	// -guardrails toggle: disabling guardrails reduces triangle count cleanly.
	_, repRails, err := mlncrBuildScene(mlncrOptions{
		Style: mlncrStyleStunt, Length: 12, Width: 6, Height: 3.6, Curve: 0.55, Guardrails: true, Lit: true, Material: mlncrMatSteel, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mlncrBuildScene rails: %v", err)
	}
	_, repNoRails, err := mlncrBuildScene(mlncrOptions{
		Style: mlncrStyleStunt, Length: 12, Width: 6, Height: 3.6, Curve: 0.55, Guardrails: false, Lit: true, Material: mlncrMatSteel, Seed: 1,
	})
	if err != nil {
		t.Fatalf("mlncrBuildScene no rails: %v", err)
	}
	if repNoRails.Triangles >= repRails.Triangles {
		t.Fatalf("expected -guardrails=false to have fewer triangles (%d vs %d)", repNoRails.Triangles, repRails.Triangles)
	}

	// Material presets: steel vs neon produce distinct GLB bytes.
	outSteel := filepath.Join(dir, "mat_steel.glb")
	outNeon := filepath.Join(dir, "mat_neon.glb")
	if _, err := mlncrWriteGLB(outSteel, mlncrOptions{
		Style: mlncrStyleStunt, Length: 12, Width: 6, Height: 3.6, Curve: 0.55, Guardrails: true, Lit: true, Material: mlncrMatSteel, Seed: 1,
	}); err != nil {
		t.Fatalf("write steel: %v", err)
	}
	if _, err := mlncrWriteGLB(outNeon, mlncrOptions{
		Style: mlncrStyleStunt, Length: 12, Width: 6, Height: 3.6, Curve: 0.55, Guardrails: true, Lit: true, Material: mlncrMatNeon, Seed: 1,
	}); err != nil {
		t.Fatalf("write neon: %v", err)
	}
	bSteel, _ := os.ReadFile(outSteel)
	bNeon, _ := os.ReadFile(outNeon)
	if bytes.Equal(bSteel, bNeon) {
		t.Fatalf("expected steel and neon material presets to produce distinct GLBs")
	}
}

func TestMeshLaunchRampValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "launchramp", "-style", "stunt"}},
		{"bad_style", []string{"gen", "mesh", "launchramp", "-out", out, "-style", "unknown"}},
		{"bad_material", []string{"gen", "mesh", "launchramp", "-out", out, "-material", "glass"}},
		{"bad_length", []string{"gen", "mesh", "launchramp", "-out", out, "-length", "2.0"}},
		{"bad_width", []string{"gen", "mesh", "launchramp", "-out", out, "-width", "30.0"}},
		{"bad_height", []string{"gen", "mesh", "launchramp", "-out", out, "-height", "0.2"}},
		{"bad_curve", []string{"gen", "mesh", "launchramp", "-out", out, "-curve", "1.5"}},
		{"extra_arg", []string{"gen", "mesh", "launchramp", "-out", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			args := append([]string{}, tc.args...)
			args = append(args, "-json")
			code := Run(args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stdout=%s stderr=%s)", tc.name, ExitUsage, code, stdout.String(), stderr.String())
			}
			var res clikit.Result
			if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
				t.Fatalf("%s: expected JSON error envelope: %v\n%s", tc.name, err, stdout.String())
			}
			if res.OK || res.Error == "" {
				t.Fatalf("%s: expected ok=false with error message, got %+v", tc.name, res)
			}
		})
	}
}
