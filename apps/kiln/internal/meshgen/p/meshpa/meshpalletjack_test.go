package meshpa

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

func TestMeshPalletJackAllStylesJSON(t *testing.T) {
	cases := []struct {
		style        string
		wantMaterial string
		wantMats     int
		wantEmissive bool
	}{
		{"manual", "yellow", 5, false},
		{"electric", "blue", 7, true},
		{"scissor", "orange", 5, false},
	}
	dir := t.TempDir()

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "palletjack",
				"-out", outPath,
				"-style", tc.style,
				"-length", "1.75",
				"-width", "0.72",
				"-height", "1.28",
				"-lift", "0.45",
				"-lit=true",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("meshpalletjack %s exit %d, stderr=%s stdout=%s", tc.style, code, stderr.String(), stdout.String())
			}

			var doc mpljkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.style || doc.Material != tc.wantMaterial || math.Abs(doc.Lift-0.45) > 1e-6 || !doc.Lit || doc.HasEmissive != tc.wantEmissive || doc.Seed != 7 {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Materials != tc.wantMats || doc.Submeshes != tc.wantMats {
				t.Fatalf("expected %d material slots, got materials=%d submeshes=%d", tc.wantMats, doc.Materials, doc.Submeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d bytes=%d", doc.Vertices, doc.Triangles, doc.Bytes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("mesh not grounded at y=0: boundsMin=%v", doc.BoundsMin)
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotL := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-0.72) > 1e-3 || math.Abs(gotH-1.28) > 1e-3 || math.Abs(gotL-1.75) > 1e-3 {
				t.Fatalf("unexpected bounds size (%.4f, %.4f, %.4f), want (0.72, 1.28, 1.75)", gotW, gotH, gotL)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != tc.wantMats {
				t.Fatalf("decoded materials = %d, want %d", len(g.Materials), tc.wantMats)
			}
		})
	}
}

func TestMeshPalletJackLiftLitAndMaterialVariations(t *testing.T) {
	dir := t.TempDir()
	outLow := filepath.Join(dir, "scissor_low.glb")
	outHigh := filepath.Join(dir, "scissor_high.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "palletjack",
		"-out", outLow,
		"-style", "scissor",
		"-material", "galvanized",
		"-lift", "0.0",
		"-lit=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("low scissor run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=scissor") ||
		!strings.Contains(stdout.String(), "mat=galvanized") ||
		!strings.Contains(stdout.String(), "lift=0.00") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "palletjack",
		"-out", outHigh,
		"-style", "scissor",
		"-material", "galvanized",
		"-lift", "1.0",
		"-lit=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("high scissor run exit %d, stderr=%s", code, stderr.String())
	}

	bLow, err := os.ReadFile(outLow)
	if err != nil {
		t.Fatalf("read low glb: %v", err)
	}
	bHigh, err := os.ReadFile(outHigh)
	if err != nil {
		t.Fatalf("read high glb: %v", err)
	}
	if bytes.Equal(bLow, bHigh) {
		t.Fatalf("expected different GLB geometry for -lift 0.0 vs -lift 1.0")
	}

	// Electric style battery gauge & status LED emissive toggle.
	litBuilt, _, err := mpljkBuild(mpljkOptions{
		style: "electric", material: "red", length: 2.05, width: 0.78, height: 1.32, lift: 0.5, lit: true, seed: 3,
	})
	if err != nil {
		t.Fatalf("mpljkBuild electric lit: %v", err)
	}
	unlitBuilt, _, err := mpljkBuild(mpljkOptions{
		style: "electric", material: "red", length: 2.05, width: 0.78, height: 1.32, lift: 0.5, lit: false, seed: 3,
	})
	if err != nil {
		t.Fatalf("mpljkBuild electric unlit: %v", err)
	}

	var litEmissiveCount, unlitEmissiveCount int
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.1 || p.Material.Emissive.Y > 0.1 || p.Material.Emissive.Z > 0.1 {
			litEmissiveCount++
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.001 || p.Material.Emissive.Y > 0.001 || p.Material.Emissive.Z > 0.001 {
			unlitEmissiveCount++
		}
	}
	if litEmissiveCount != 1 {
		t.Fatalf("expected 1 emissive material (battery gauge + status LED) when electric -lit=true, got %d", litEmissiveCount)
	}
	if unlitEmissiveCount != 0 {
		t.Fatalf("expected zero emissive materials when electric -lit=false, got %d", unlitEmissiveCount)
	}
}

func TestMeshPalletJackDeterminismAndValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	argsA := []string{"gen", "mesh", "palletjack", "-out", outA, "-style", "manual", "-lift", "0.5", "-seed", "42", "-json"}
	argsB := []string{"gen", "mesh", "palletjack", "-out", outB, "-style", "manual", "-lift", "0.5", "-seed", "42", "-json"}
	argsC := []string{"gen", "mesh", "palletjack", "-out", outC, "-style", "manual", "-lift", "0.5", "-seed", "99", "-json"}

	for _, args := range [][]string{argsA, argsB, argsC} {
		var outBuf, errBuf bytes.Buffer
		if code := Run(args, nil, &outBuf, &errBuf); code != ExitOK {
			t.Fatalf("run %v failed (%d): %s", args, code, errBuf.String())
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
		t.Fatalf("expected deterministic GLB bytes for identical seed and options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}

	// Validate mesh invariants across all styles, lift extremes, and material presets.
	materials := []string{"yellow", "orange", "blue", "red", "galvanized"}
	for si, style := range []string{"manual", "electric", "scissor"} {
		defL, defW, defH := mpljkStyleDefaults(style)
		for _, lift := range []float64{0.0, 0.5, 1.0} {
			mat := materials[si%len(materials)]
			built, stats, err := mpljkBuild(mpljkOptions{
				style: style, material: mat, length: defL, width: defW, height: defH, lift: lift, lit: true, seed: 13,
			})
			if err != nil {
				t.Fatalf("mpljkBuild %s lift=%.1f: %v", style, lift, err)
			}
			if math.Abs(stats.boundsMin[1]) > 1e-4 {
				t.Fatalf("%s lift=%.1f: not grounded at y=0 (minY=%.6f)", style, lift, stats.boundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3 (%d)", style, p.Material.Name, len(p.Mesh.Indices))
					}
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s: mismatched attribute counts", style, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d >= %d", style, p.Material.Name, idx, nVerts)
						}
					}
					for i, v := range p.Mesh.Positions {
						if !mpljkIsFinite(float64(v.X)) || !mpljkIsFinite(float64(v.Y)) || !mpljkIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s: non-finite position %v", style, p.Material.Name, v)
						}
						n := p.Mesh.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal %v (len=%.4f)", style, p.Material.Name, n, nLen)
						}
						uv := p.Mesh.UVs[i]
						if !mpljkIsFinite(float64(uv.X)) || !mpljkIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s: non-finite UV %v", style, p.Material.Name, uv)
						}
					}
				}
			}
		}
	}
}

func TestMeshPalletJackValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "palletjack"}},
		{"bad_ext", []string{"gen", "mesh", "palletjack", "-out", filepath.Join(dir, "out.obj")}},
		{"bad_style", []string{"gen", "mesh", "palletjack", "-out", validOut, "-style", "forklift"}},
		{"bad_material", []string{"gen", "mesh", "palletjack", "-out", validOut, "-material", "neon"}},
		{"bad_length", []string{"gen", "mesh", "palletjack", "-out", validOut, "-length", "-1"}},
		{"bad_width", []string{"gen", "mesh", "palletjack", "-out", validOut, "-width", "-0.5"}},
		{"bad_height", []string{"gen", "mesh", "palletjack", "-out", validOut, "-height", "-0.2"}},
		{"bad_lift_low", []string{"gen", "mesh", "palletjack", "-out", validOut, "-lift", "-0.1"}},
		{"bad_lift_high", []string{"gen", "mesh", "palletjack", "-out", validOut, "-lift", "1.2"}},
		{"extra_arg", []string{"gen", "mesh", "palletjack", "-out", validOut, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d", tc.name, ExitUsage, code)
			}
		})
	}
}
