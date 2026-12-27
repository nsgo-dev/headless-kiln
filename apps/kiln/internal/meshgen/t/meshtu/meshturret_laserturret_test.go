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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshLaserTurretStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mlsrtStyleSentry, 10},
		{mlsrtStyleCeiling, 10},
		{mlsrtStyleOrbital, 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mlsrtCommand}, []string{
				"gen", "mesh", "turret",
				"-type", tc.name,
				"-yaw", "25",
				"-elev", "15",
				"-lit=true",
				"-material", "military",
				"-seed", "7",
				"-json",
				"-o", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mlsrtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive {
				t.Fatalf("style %s expected lit=true and hasEmissive=true, got %+v", tc.name, doc)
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

			defW, defD, defH := mlsrtStyleDefaults(tc.name)
			built, _, err := mlsrtBuildScene(mlsrtOptions{
				Style:    tc.name,
				Width:    defW,
				Depth:    defD,
				Height:   defH,
				Yaw:      25,
				Elev:     15,
				Lit:      true,
				Material: mlsrtMatMilitary,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mlsrtBuildScene(%s): %v", tc.name, err)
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
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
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
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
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

func TestMeshLaserTurretDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mlsrtCommand}, []string{
			"gen", "mesh", "turret",
			"-type", "orbital",
			"-width", "4.0",
			"-depth", "4.8",
			"-height", "4.2",
			"-yaw", "-35",
			"-elev", "30",
			"-material", "orbital",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("orbital run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "type=orbital") {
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

	// -yaw and -elev variation: changing aim alters generated geometry in every style.
	for _, style := range []string{mlsrtStyleSentry, mlsrtStyleCeiling, mlsrtStyleOrbital} {
		defW, defD, defH := mlsrtStyleDefaults(style)
		outZero := filepath.Join(dir, style+"_zero.glb")
		outAimed := filepath.Join(dir, style+"_aimed.glb")
		if _, err := mlsrtWriteGLB(outZero, mlsrtOptions{
			Style: style, Width: defW, Depth: defD, Height: defH,
			Yaw: 0, Elev: 0, Lit: true, Material: mlsrtMatMilitary, Seed: 3,
		}); err != nil {
			t.Fatalf("mlsrtWriteGLB(%s zero): %v", style, err)
		}
		if _, err := mlsrtWriteGLB(outAimed, mlsrtOptions{
			Style: style, Width: defW, Depth: defD, Height: defH,
			Yaw: 65, Elev: -20, Lit: true, Material: mlsrtMatMilitary, Seed: 3,
		}); err != nil {
			t.Fatalf("mlsrtWriteGLB(%s aimed): %v", style, err)
		}
		bZero, err := os.ReadFile(outZero)
		if err != nil {
			t.Fatalf("read %s zero: %v", style, err)
		}
		bAimed, err := os.ReadFile(outAimed)
		if err != nil {
			t.Fatalf("read %s aimed: %v", style, err)
		}
		if bytes.Equal(bZero, bAimed) {
			t.Fatalf("style %s: expected -yaw/-elev change to produce distinct geometry", style)
		}
	}

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	_, repLit, err := mlsrtBuildScene(mlsrtOptions{
		Style: mlsrtStyleSentry, Width: 1.15, Depth: 1.45, Height: 1.55,
		Yaw: 0, Elev: 10, Lit: true, Material: mlsrtMatCeramic, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mlsrtBuildScene lit: %v", err)
	}
	_, repUnlit, err := mlsrtBuildScene(mlsrtOptions{
		Style: mlsrtStyleSentry, Width: 1.15, Depth: 1.45, Height: 1.55,
		Yaw: 0, Elev: 10, Lit: false, Material: mlsrtMatCeramic, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mlsrtBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%t unlit=%t", repLit.HasEmissive, repUnlit.HasEmissive)
	}

	// Material presets: all 5 presets produce distinct valid GLB outputs.
	presets := []string{mlsrtMatMilitary, mlsrtMatStealth, mlsrtMatCeramic, mlsrtMatIndustrial, mlsrtMatOrbital}
	seen := make(map[string][]byte, len(presets))
	for _, preset := range presets {
		pOut := filepath.Join(dir, "mat_"+preset+".glb")
		if _, err := mlsrtWriteGLB(pOut, mlsrtOptions{
			Style: mlsrtStyleCeiling, Width: 0.95, Depth: 1.10, Height: 1.15,
			Yaw: 15, Elev: -15, Lit: true, Material: preset, Seed: 2,
		}); err != nil {
			t.Fatalf("material preset %s failed: %v", preset, err)
		}
		raw, err := os.ReadFile(pOut)
		if err != nil {
			t.Fatalf("read preset %s: %v", preset, err)
		}
		for prev, prevRaw := range seen {
			if bytes.Equal(raw, prevRaw) {
				t.Fatalf("material presets %s and %s produced identical GLBs", prev, preset)
			}
		}
		seen[preset] = raw
	}
}

func TestMeshLaserTurretUsageErrorsAndHelp(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "turret"}},
		{"bad_style", []string{"gen", "mesh", "turret", "-o", out, "-type", "unknown"}},
		{"bad_material", []string{"gen", "mesh", "turret", "-o", out, "-material", "wood"}},
		{"width_low", []string{"gen", "mesh", "turret", "-o", out, "-width", "0.1"}},
		{"depth_high", []string{"gen", "mesh", "turret", "-o", out, "-depth", "99"}},
		{"height_zero", []string{"gen", "mesh", "turret", "-o", out, "-height", "0"}},
		{"yaw_out_of_range", []string{"gen", "mesh", "turret", "-o", out, "-yaw", "200"}},
		{"elev_too_low", []string{"gen", "mesh", "turret", "-o", out, "-elev", "-60"}},
		{"elev_too_high", []string{"gen", "mesh", "turret", "-o", out, "-elev", "85"}},
		{"extra_positional", []string{"gen", "mesh", "turret", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mlsrtCommand}, tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -h displays help cleanly (never overridden).
	var stdout, stderr bytes.Buffer
	code := clikit.Run([]*clikit.Command{mlsrtCommand}, []string{"gen", "mesh", "turret", "-h"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("-h failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "usage: kiln gen mesh turret") {
		t.Fatalf("expected usage in stderr for -h, got: %q", stderr.String())
	}
}
