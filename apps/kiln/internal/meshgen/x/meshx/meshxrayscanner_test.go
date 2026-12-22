package meshx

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

func TestMeshXrayScannerStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"airport", 10},
		{"cargo", 10},
		{"fullbody", 10},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "xrayscanner",
				"-style", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mxrysResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || !doc.HasEmissive ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("style %s degenerate bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mxrysBuildScene(mxrysOptions{
				Style: tc.name,
				Trays: mxrysDefaultTrays,
				Lit:   true,
				Seed:  1,
			})
			if err != nil {
				t.Fatalf("mxrysBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %d mismatched attribute counts", tc.name, part.MeshID)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d invalid index count %d", tc.name, part.MeshID, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s non-finite position: %+v", tc.name, p)
						}
					}
					for _, n := range part.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
							t.Fatalf("style %s non-unit normal %+v (len=%v)", tc.name, n, mag)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s non-finite UV: %+v", tc.name, uv)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s index %d out of range [0, %d)", tc.name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshXrayScannerMaterialsLitAndDimensions(t *testing.T) {
	// Verify all material presets build cleanly and resolve distinct primary material names.
	presets := []string{"tsa", "customs", "industrial", "scifi", "weathered"}
	for _, mat := range presets {
		_, rep, err := mxrysBuildScene(mxrysOptions{
			Style:    "airport",
			Material: mat,
			Trays:    2,
			Lit:      true,
			Seed:     5,
		})
		if err != nil {
			t.Fatalf("material preset %s failed: %v", mat, err)
		}
		if rep.Material != mat {
			t.Fatalf("expected material %s, got %s", mat, rep.Material)
		}
	}

	// Verify -lit toggles emissive materials cleanly.
	builtLit, repLit, err := mxrysBuildScene(mxrysOptions{Style: "cargo", Lit: true, Trays: 2, Seed: 3})
	if err != nil {
		t.Fatalf("lit build failed: %v", err)
	}
	builtOff, repOff, err := mxrysBuildScene(mxrysOptions{Style: "cargo", Lit: false, Trays: 2, Seed: 3})
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}
	if !repLit.HasEmissive {
		t.Fatalf("expected HasEmissive=true when lit=true")
	}
	if repOff.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}

	litEmissiveCount := 0
	for _, part := range builtLit.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			litEmissiveCount++
		}
	}
	if litEmissiveCount < 3 {
		t.Fatalf("expected at least 3 emissive materials when lit=true, got %d", litEmissiveCount)
	}
	for _, part := range builtOff.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X != 0 || e.Y != 0 || e.Z != 0 {
			t.Fatalf("expected zero emissive when lit=false, got %+v on %s", e, part.Material.Name)
		}
	}

	// Verify custom dimensions scale bounds accurately while staying grounded.
	_, repCustom, err := mxrysBuildScene(mxrysOptions{
		Style:  "fullbody",
		Length: 2.60,
		Width:  2.10,
		Height: 2.75,
		Trays:  1,
		Lit:    true,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("custom dimension build failed: %v", err)
	}
	gotL := repCustom.BoundsMax[0] - repCustom.BoundsMin[0]
	gotH := repCustom.BoundsMax[1] - repCustom.BoundsMin[1]
	gotW := repCustom.BoundsMax[2] - repCustom.BoundsMin[2]
	if math.Abs(gotL-2.60) > 1e-3 || math.Abs(gotH-2.75) > 1e-3 || math.Abs(gotW-2.10) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got (%.4f, %.4f, %.4f)", gotL, gotH, gotW)
	}
	if math.Abs(repCustom.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom dimension build not grounded: boundsMin=%v", repCustom.BoundsMin)
	}
}

func TestMeshXrayScannerDeterminismAndPlainOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "xrayscanner",
			"-style", "airport",
			"-material", "customs",
			"-length", "4.50",
			"-width", "1.45",
			"-height", "1.95",
			"-trays", "4",
			"-lit=false",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=airport") || !strings.Contains(stdout.String(), "material=customs") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic byte-identical GLBs, got different outputs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshXrayScannerValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "xrayscanner"}},
		{"positional arg", []string{"gen", "mesh", "xrayscanner", "-out", out, "extra"}},
		{"invalid style", []string{"gen", "mesh", "xrayscanner", "-style", "orbital", "-out", out}},
		{"invalid material", []string{"gen", "mesh", "xrayscanner", "-material", "wood", "-out", out}},
		{"negative length", []string{"gen", "mesh", "xrayscanner", "-length", "-1", "-out", out}},
		{"zero width", []string{"gen", "mesh", "xrayscanner", "-width", "0", "-out", out}},
		{"negative height", []string{"gen", "mesh", "xrayscanner", "-height", "-0.5", "-out", out}},
		{"trays below 0", []string{"gen", "mesh", "xrayscanner", "-trays", "-1", "-out", out}},
		{"trays above 6", []string{"gen", "mesh", "xrayscanner", "-trays", "7", "-out", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
