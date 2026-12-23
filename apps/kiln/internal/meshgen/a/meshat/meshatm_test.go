package meshat

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshATMAllPresetsAndMeshValidity(t *testing.T) {
	presets := []string{
		matmPresetBank,
		matmPresetStore,
		matmPresetWalkup,
		matmPresetCyber,
		matmPresetHeist,
		matmPresetDriveup,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			canopy := preset == matmPresetWalkup || preset == matmPresetDriveup
			opts := matmOptions{
				Preset: preset,
				Scale:  1.0,
				Lit:    true,
				Canopy: canopy,
				Color:  matmDefaultColorForPreset(preset),
				Seed:   42,
			}
			built, rep, err := matmBuildScene(opts)
			if err != nil {
				t.Fatalf("matmBuildScene(%s) error: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s has empty geometry: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 5 {
				t.Fatalf("preset %s expected at least 5 material submeshes, got %d (%v)", preset, rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.2 {
				t.Fatalf("preset %s unexpectedly short: boundsMax=%v", preset, rep.BoundsMax)
			}

			// Validate every part's vertex/normal/UV/index integrity.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("preset %s material %s has 0 vertices", preset, p.Material.Name)
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s material %s attribute mismatch: pos=%d norm=%d uv=%d",
							preset, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s material %s invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s material %s index %d out of range [0,%d)", preset, p.Material.Name, idx, nVerts)
						}
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("preset %s material %s non-finite vertex[%d]=%v", preset, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s material %s non-unit normal[%d]=%v (len=%.4f)", preset, p.Material.Name, i, n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshATMFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-for-byte identical GLBs.
	outA := filepath.Join(dir, "heist_a.glb")
	outB := filepath.Join(dir, "heist_b.glb")
	opts := matmOptions{
		Preset: matmPresetHeist,
		Scale:  1.25,
		Lit:    true,
		Canopy: true,
		Color:  matmColorNavy,
		Seed:   99,
	}
	if _, err := matmWriteGLB(outA, opts); err != nil {
		t.Fatalf("matmWriteGLB A: %v", err)
	}
	if _, err := matmWriteGLB(outB, opts); err != nil {
		t.Fatalf("matmWriteGLB B: %v", err)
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
		t.Fatalf("gen mesh atm GLB output is not deterministic")
	}

	// Scale doubles height linearly and keeps grounded at y=0.
	_, rep1, err := matmBuildScene(matmOptions{Preset: matmPresetBank, Scale: 1.0, Lit: true, Color: matmColorNavy, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := matmBuildScene(matmOptions{Preset: matmPresetBank, Scale: 2.0, Lit: true, Color: matmColorNavy, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected height to double with scale=2: h1=%.4f h2=%.4f", rep1.BoundsMax[1], rep2.BoundsMax[1])
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: boundsMin=%v", rep2.BoundsMin)
	}

	// Canopy toggle adds geometry to bank preset.
	_, repNoCanopy, err := matmBuildScene(matmOptions{Preset: matmPresetBank, Scale: 1.0, Lit: true, Canopy: false, Color: matmColorNavy, Seed: 1})
	if err != nil {
		t.Fatalf("bank without canopy: %v", err)
	}
	_, repCanopy, err := matmBuildScene(matmOptions{Preset: matmPresetBank, Scale: 1.0, Lit: true, Canopy: true, Color: matmColorNavy, Seed: 1})
	if err != nil {
		t.Fatalf("bank with canopy: %v", err)
	}
	if repCanopy.Triangles <= repNoCanopy.Triangles {
		t.Fatalf("expected canopy=true to increase triangles: no=%d yes=%d", repNoCanopy.Triangles, repCanopy.Triangles)
	}

	// Lit toggle switches emissive on screen & marquee materials.
	builtLit, _, err := matmBuildScene(matmOptions{Preset: matmPresetCyber, Scale: 1.0, Lit: true, Color: matmColorCyber, Seed: 1})
	if err != nil {
		t.Fatalf("cyber lit: %v", err)
	}
	builtUnlit, _, err := matmBuildScene(matmOptions{Preset: matmPresetCyber, Scale: 1.0, Lit: false, Color: matmColorCyber, Seed: 1})
	if err != nil {
		t.Fatalf("cyber unlit: %v", err)
	}
	litEmissive := false
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			litEmissive = true
		}
	}
	if !litEmissive {
		t.Fatalf("expected lit=true to produce emissive materials")
	}
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected lit=false to have zero emissive on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}

	// All color schemes succeed.
	for _, col := range []string{matmColorNavy, matmColorSilver, matmColorBlack, matmColorGreen, matmColorCyber} {
		if _, _, err := matmBuildScene(matmOptions{Preset: matmPresetBank, Scale: 1.0, Lit: true, Color: col, Seed: 1}); err != nil {
			t.Fatalf("color %s failed: %v", col, err)
		}
	}
}

func TestMeshATMCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBank := filepath.Join(dir, "bank.glb")

	// JSON run with explicit flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "atm",
		"-preset", "bank",
		"-scale", "1.1",
		"-lit=true",
		"-canopy=true",
		"-color", "green",
		"-seed", "7",
		"-json",
		"-o", outBank,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh atm bank exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc matmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBank ||
		doc.Preset != "bank" || doc.Color != "green" || !doc.Lit || !doc.Canopy ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("ATM not grounded on y=0: boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outBank)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for driveup (canopy defaults true) and store (canopy defaults false).
	outDriveup := filepath.Join(dir, "driveup.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "atm", "-preset", "driveup", "-o", outDriveup}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh atm driveup exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDriveup) || !strings.Contains(stdout.String(), "preset=driveup") || !strings.Contains(stdout.String(), "canopy=true") {
		t.Fatalf("unexpected driveup stdout: %q", stdout.String())
	}

	// Verify all remaining presets via CLI.
	for _, preset := range []string{"store", "walkup", "cyber", "heist"} {
		out := filepath.Join(dir, preset+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{"gen", "mesh", "atm", "-preset", preset, "-lit=false", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh atm %s exit %d, stderr=%s", preset, code, stderr.String())
		}
		if _, err := os.Stat(out); err != nil {
			t.Fatalf("missing output for %s: %v", preset, err)
		}
	}
}

func TestMeshATMCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "atm"},
		{"gen", "mesh", "atm", "extra.glb", "-o", outPath},
		{"gen", "mesh", "atm", "-preset", "vault", "-o", outPath},
		{"gen", "mesh", "atm", "-scale", "0", "-o", outPath},
		{"gen", "mesh", "atm", "-scale", "-1.5", "-o", outPath},
		{"gen", "mesh", "atm", "-color", "purple", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
