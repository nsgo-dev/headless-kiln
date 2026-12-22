package meshdr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshDrillPressPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		wantColor    string
		wantEmissive bool
		minHeight    float64
		maxHeight    float64
	}{
		{"floor", "gray", false, 1.4, 1.9},
		{"bench", "blue", false, 0.7, 1.1},
		{"radial", "gray", false, 1.9, 2.7},
		{"mill", "green", false, 1.7, 2.3},
		{"vintage", "rusted", false, 1.4, 1.9},
		{"scifi", "scifi", true, 1.6, 2.1},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mdlpBuild(mdlpOptions{
				Preset: tc.name,
				Scale:  1.0,
				Vise:   true,
				Guard:  true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mdlpBuild(%s): %v", tc.name, err)
			}
			if rep.Preset != tc.name {
				t.Fatalf("preset = %q, want %q", rep.Preset, tc.name)
			}
			if rep.Color != tc.wantColor {
				t.Fatalf("default color = %q, want %q", rep.Color, tc.wantColor)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 6 {
				t.Fatalf("expected >= 6 material slots, got %d (%v)", rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("not grounded on y=0: boundsMin=%v", rep.BoundsMin)
			}
			h := rep.BoundsMax[1] - rep.BoundsMin[1]
			if h < tc.minHeight || h > tc.maxHeight {
				t.Fatalf("height %.3f outside [%.2f, %.2f]", h, tc.minHeight, tc.maxHeight)
			}

			hasShield := false
			hasEmissive := false
			for _, dr := range built.Drawables {
				for _, part := range dr.Parts {
					if part.Material.Name == "drillpress_shield" {
						hasShield = true
						if part.Material.AlphaMode != render3d.AlphaBlend || !part.Material.DoubleSided {
							t.Fatalf("shield material must be AlphaBlend + DoubleSided, got %+v", part.Material)
						}
					}
					if part.Material.Name == "drillpress_emissive" {
						hasEmissive = true
					}
					nVerts := len(part.Mesh.Positions)
					if nVerts == 0 || len(part.Mesh.Normals) != nVerts || len(part.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							part.Material.Name, nVerts, len(part.Mesh.Normals), len(part.Mesh.UVs))
					}
					if len(part.Mesh.Indices)%3 != 0 || len(part.Mesh.Indices) == 0 {
						t.Fatalf("part %s invalid index count: %d", part.Material.Name, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsInf(float64(p.X), 0) ||
							math.IsNaN(float64(p.Y)) || math.IsInf(float64(p.Y), 0) ||
							math.IsNaN(float64(p.Z)) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("part %s has non-finite position %v", part.Material.Name, p)
						}
					}
					for _, n := range part.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %s has non-unit normal %v (len=%.4f)", part.Material.Name, n, l)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range [0, %d)", part.Material.Name, idx, nVerts)
						}
					}
				}
			}
			if !hasShield {
				t.Fatalf("expected drillpress_shield material when guard=true")
			}
			if hasEmissive != tc.wantEmissive {
				t.Fatalf("hasEmissive=%v, want %v", hasEmissive, tc.wantEmissive)
			}
		})
	}
}

func TestMeshDrillPressFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	opts := mdlpOptions{Preset: "floor", Scale: 1.0, Vise: true, Guard: true, Color: "red", Seed: 123}
	if _, err := mdlpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mdlpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("non-deterministic GLB output for identical seed/options")
	}

	// Scale doubles height proportionally while staying grounded at y=0.
	_, rep1, err := mdlpBuild(mdlpOptions{Preset: "floor", Scale: 1.0, Vise: true, Guard: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 1: %v", err)
	}
	_, rep2, err := mdlpBuild(mdlpOptions{Preset: "floor", Scale: 2.0, Vise: true, Guard: true, Seed: 1})
	if err != nil {
		t.Fatalf("build scale 2: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-2.0*rep1.BoundsMax[1]) > 1e-3 || math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scale=2 bounds mismatch: scale1=%v..%v scale2=%v..%v",
			rep1.BoundsMin, rep1.BoundsMax, rep2.BoundsMin, rep2.BoundsMax)
	}

	// Vise toggle changes triangle count.
	_, repNoVise, err := mdlpBuild(mdlpOptions{Preset: "floor", Scale: 1.0, Vise: false, Guard: true, Seed: 1})
	if err != nil {
		t.Fatalf("build no vise: %v", err)
	}
	if repNoVise.Triangles >= rep1.Triangles {
		t.Fatalf("expected fewer triangles with -vise=false (%d >= %d)", repNoVise.Triangles, rep1.Triangles)
	}

	// Guard toggle omits transparent shield material.
	_, repNoGuard, err := mdlpBuild(mdlpOptions{Preset: "floor", Scale: 1.0, Vise: true, Guard: false, Seed: 1})
	if err != nil {
		t.Fatalf("build no guard: %v", err)
	}
	for _, m := range repNoGuard.Materials {
		if m == "drillpress_shield" {
			t.Fatalf("unexpected drillpress_shield material when guard=false")
		}
	}

	// All named colors resolve cleanly.
	for _, c := range []string{"gray", "green", "blue", "red", "rusted", "scifi"} {
		_, r, err := mdlpBuild(mdlpOptions{Preset: "bench", Scale: 1.0, Vise: false, Guard: false, Color: c, Seed: 7})
		if err != nil {
			t.Fatalf("color %s: %v", c, err)
		}
		if r.Color != c {
			t.Fatalf("got color %q, want %q", r.Color, c)
		}
	}
}

func TestMeshDrillPressCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outFloor := filepath.Join(dir, "floor_drill.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "drillpress",
		"-preset", "floor",
		"-scale", "1.1",
		"-vise=true",
		"-guard=true",
		"-color", "green",
		"-seed", "9",
		"-json",
		"-out", outFloor,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdrillpress floor exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdlpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outFloor ||
		doc.Preset != "floor" || doc.Color != "green" || !doc.Vise || !doc.Guard ||
		doc.Seed != 9 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outFloor)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected >= 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for scifi preset.
	outSciFi := filepath.Join(dir, "scifi_drill.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "drillpress",
		"-preset", "scifi",
		"-vise=false",
		"-guard=false",
		"-out", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdrillpress scifi exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSciFi) ||
		!strings.Contains(stdout.String(), "preset=scifi") ||
		!strings.Contains(stdout.String(), "vise=false") ||
		!strings.Contains(stdout.String(), "guard=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshDrillPressCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -out", []string{"gen", "mesh", "drillpress"}},
		{"extra positional arg", []string{"gen", "mesh", "drillpress", "-out", out, "extra"}},
		{"invalid preset", []string{"gen", "mesh", "drillpress", "-preset", "laser", "-out", out}},
		{"scale zero", []string{"gen", "mesh", "drillpress", "-scale", "0", "-out", out}},
		{"scale too large", []string{"gen", "mesh", "drillpress", "-scale", "15", "-out", out}},
		{"invalid color", []string{"gen", "mesh", "drillpress", "-color", "purple", "-out", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d) for %s, got %d (stderr=%s)", ExitUsage, tc.name, code, stderr.String())
			}
		})
	}
}
