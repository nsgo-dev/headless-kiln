package meshsp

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

func TestMeshSpinningWheelAllPresets(t *testing.T) {
	presets := []struct {
		name         string
		wantFinish   string
		wantBasket   bool
		wantEmissive bool
		minSubmeshes int
	}{
		{name: "saxony", wantFinish: "oak", wantBasket: false, wantEmissive: false, minSubmeshes: 5},
		{name: "castle", wantFinish: "cherry", wantBasket: false, wantEmissive: false, minSubmeshes: 5},
		{name: "greatwheel", wantFinish: "walnut", wantBasket: false, wantEmissive: false, minSubmeshes: 5},
		{name: "fairytale", wantFinish: "gilded", wantBasket: false, wantEmissive: true, minSubmeshes: 5},
		{name: "cottage", wantFinish: "oak", wantBasket: true, wantEmissive: false, minSubmeshes: 8},
		{name: "weathered", wantFinish: "weathered", wantBasket: false, wantEmissive: false, minSubmeshes: 5},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "spinningwheel",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mspwResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.wantFinish || doc.Basket != tc.wantBasket || doc.HasEmissive != tc.wantEmissive {
				t.Fatalf("unexpected metadata: got preset=%s finish=%s basket=%t emissive=%t, want %+v",
					doc.Preset, doc.Finish, doc.Basket, doc.HasEmissive, tc)
			}
			if doc.Submeshes < tc.minSubmeshes || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected mesh counts: submeshes=%d verts=%d tris=%d", doc.Submeshes, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded mesh at y=0, got boundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.8 {
				t.Fatalf("expected realistic spinning wheel height > 0.8m, got boundsMax=%v", doc.BoundsMax)
			}

			// Validate exported GLB loads cleanly and has finite mesh data.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}
		})
	}
}

func TestMeshSpinningWheelFlagsAndGeometryValidity(t *testing.T) {
	// Test all finishes, spokes bounds, scale, distaff toggle, and basket toggle.
	finishes := []string{"oak", "walnut", "cherry", "weathered", "gilded"}
	for _, fin := range finishes {
		built, rep, err := mspwBuild(mspwOptions{
			Preset:  "saxony",
			Scale:   1.5,
			Spokes:  16,
			Distaff: true,
			Basket:  true,
			Finish:  fin,
			Seed:    42,
		})
		if err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
		if rep.Finish != fin || rep.Spokes != 16 || !rep.Distaff || !rep.Basket {
			t.Fatalf("unexpected report for finish %s: %+v", fin, rep)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("finish %s not grounded: boundsMin=%v", fin, rep.BoundsMin)
		}
		for _, dr := range built.Drawables {
			for _, p := range dr.Parts {
				if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", p.Material.Name, len(p.Mesh.Positions), len(p.Mesh.Indices))
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("mismatched vertex attributes in part %s", p.Material.Name)
				}
				for _, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
						math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("non-finite vertex position in part %s: %+v", p.Material.Name, v)
					}
				}
				vCount := uint32(len(p.Mesh.Positions))
				for _, idx := range p.Mesh.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range [0, %d) in part %s", idx, vCount, p.Material.Name)
					}
				}
			}
		}
	}

	// Verify -distaff=false reduces geometry compared to -distaff=true.
	_, repWithDistaff, err := mspwBuild(mspwOptions{Preset: "saxony", Scale: 1.0, Spokes: 8, Distaff: true, Seed: 1})
	if err != nil {
		t.Fatalf("with distaff: %v", err)
	}
	_, repNoDistaff, err := mspwBuild(mspwOptions{Preset: "saxony", Scale: 1.0, Spokes: 8, Distaff: false, Seed: 1})
	if err != nil {
		t.Fatalf("without distaff: %v", err)
	}
	if repNoDistaff.Triangles >= repWithDistaff.Triangles {
		t.Fatalf("expected fewer triangles without distaff: with=%d without=%d", repWithDistaff.Triangles, repNoDistaff.Triangles)
	}

	// Verify -spokes=16 has more geometry than -spokes=8.
	_, rep16, err := mspwBuild(mspwOptions{Preset: "saxony", Scale: 1.0, Spokes: 16, Distaff: false, Seed: 1})
	if err != nil {
		t.Fatalf("spokes 16: %v", err)
	}
	if rep16.Triangles <= repNoDistaff.Triangles {
		t.Fatalf("expected more triangles with 16 spokes than 8: 16=%d 8=%d", rep16.Triangles, repNoDistaff.Triangles)
	}

	// Verify cottage with explicit -basket=false disables basket.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "cottage_nobasket.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "spinningwheel",
		"-preset", "cottage",
		"-basket=false",
		"-distaff=false",
		"-spokes", "10",
		"-finish", "walnut",
		"-scale", "1.2",
		"-seed", "9",
		"-out", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("cottage -basket=false exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outPath) || !strings.Contains(plain, "preset=cottage") ||
		!strings.Contains(plain, "finish=walnut") || !strings.Contains(plain, "basket=false") ||
		!strings.Contains(plain, "distaff=false") {
		t.Fatalf("unexpected plain stdout: %q", plain)
	}
}

func TestMeshSpinningWheelDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mspwOptions{
		Preset:  "cottage",
		Scale:   1.1,
		Spokes:  14,
		Distaff: true,
		Basket:  true,
		Finish:  "cherry",
		Seed:    77,
	}
	if _, err := mspwWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mspwWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected deterministic GLB bytes for identical options (%d vs %d bytes)", len(dataA), len(dataB))
	}
}

func TestMeshSpinningWheelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "spinningwheel"},
		{"gen", "mesh", "spinningwheel", "extra.glb", "-out", outPath},
		{"gen", "mesh", "spinningwheel", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "spinningwheel", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "spinningwheel", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "spinningwheel", "-spokes", "7", "-out", outPath},
		{"gen", "mesh", "spinningwheel", "-spokes", "17", "-out", outPath},
		{"gen", "mesh", "spinningwheel", "-finish", "mahogany", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
