package meshwe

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

func TestMeshWeldingCartStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name        string
		expectedMat string
		minMats     int
	}{
		{"mig", "blue", 12},
		{"oxy", "red", 12},
		{"plasma", "scifi", 12},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "weldingcart",
				"-style", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwldcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Material != tc.expectedMat || !doc.Lit || !doc.Helmet ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Meshes < tc.minMats ||
				!doc.HasUVs || !doc.HasTangents {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.Bounds.Min)
			}
			if doc.Bounds.Max[0] <= doc.Bounds.Min[0] || doc.Bounds.Max[1] <= doc.Bounds.Min[1] || doc.Bounds.Max[2] <= doc.Bounds.Min[2] {
				t.Fatalf("style %s degenerate bounds: min=%v max=%v", tc.name, doc.Bounds.Min, doc.Bounds.Max)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Meshes {
				t.Fatalf("style %s: GLB materials=%d, report meshes=%d", tc.name, len(g.Materials), doc.Meshes)
			}

			built, _, err := mwldcBuildScene(mwldcOptions{
				Style:    tc.name,
				Material: mwldcMatAuto,
				Lit:      true,
				Helmet:   true,
				Seed:     1,
			})
			if err != nil {
				t.Fatalf("mwldcBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) || len(part.Mesh.Tangents) != int(nVerts) {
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

func TestMeshWeldingCartHelmetLitAndMaterials(t *testing.T) {
	// Toggle -helmet and verify triangle count increases when helmet is present.
	_, repNoHelmet, err := mwldcBuildScene(mwldcOptions{Style: "mig", Material: "blue", Lit: true, Helmet: false, Seed: 5})
	if err != nil {
		t.Fatalf("no-helmet build failed: %v", err)
	}
	_, repWithHelmet, err := mwldcBuildScene(mwldcOptions{Style: "mig", Material: "blue", Lit: true, Helmet: true, Seed: 5})
	if err != nil {
		t.Fatalf("with-helmet build failed: %v", err)
	}
	if repWithHelmet.Triangles <= repNoHelmet.Triangles {
		t.Fatalf("expected helmet=true to add triangles: without=%d with=%d", repNoHelmet.Triangles, repWithHelmet.Triangles)
	}
	if math.Abs(repNoHelmet.Bounds.Min[1]) > 1e-4 || math.Abs(repWithHelmet.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("helmet toggle broke grounding: noHelmet=%v withHelmet=%v", repNoHelmet.Bounds.Min, repWithHelmet.Bounds.Min)
	}

	// Verify -lit toggles emissive materials cleanly.
	builtLit, _, err := mwldcBuildScene(mwldcOptions{Style: "plasma", Material: "scifi", Lit: true, Helmet: true, Seed: 3})
	if err != nil {
		t.Fatalf("lit build failed: %v", err)
	}
	builtOff, _, err := mwldcBuildScene(mwldcOptions{Style: "plasma", Material: "scifi", Lit: false, Helmet: true, Seed: 3})
	if err != nil {
		t.Fatalf("unlit build failed: %v", err)
	}

	litEmissiveCount := 0
	for _, part := range builtLit.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X > 0 || e.Y > 0 || e.Z > 0 {
			litEmissiveCount++
		}
	}
	if litEmissiveCount < 2 {
		t.Fatalf("expected at least 2 emissive materials when lit=true, got %d", litEmissiveCount)
	}

	for _, part := range builtOff.Drawables[0].Parts {
		e := part.Material.Emissive
		if e.X != 0 || e.Y != 0 || e.Z != 0 {
			t.Fatalf("expected zero emissive when lit=false, got %+v on %s", e, part.Material.Name)
		}
	}

	// Verify all explicit material presets build cleanly.
	for _, preset := range []string{"blue", "red", "steel", "weathered", "scifi"} {
		_, rep, err := mwldcBuildScene(mwldcOptions{Style: "mig", Material: preset, Lit: true, Helmet: true, Seed: 2})
		if err != nil {
			t.Fatalf("material preset %s failed: %v", preset, err)
		}
		if rep.Material != preset {
			t.Fatalf("expected resolved material %s, got %s", preset, rep.Material)
		}
	}
}

func TestMeshWeldingCartFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "weldingcart",
			"-style", "oxy",
			"-length", "0.75",
			"-width", "0.68",
			"-height", "1.30",
			"-material", "weathered",
			"-lit=false",
			"-helmet=true",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=oxy") || !strings.Contains(stdout.String(), "mat=weathered") {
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

func TestMeshWeldingCartValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "weldingcart"}},
		{"positional arg", []string{"gen", "mesh", "weldingcart", "-out", out, "extra"}},
		{"invalid style", []string{"gen", "mesh", "weldingcart", "-style", "arc", "-out", out}},
		{"invalid material", []string{"gen", "mesh", "weldingcart", "-material", "neon", "-out", out}},
		{"length too small", []string{"gen", "mesh", "weldingcart", "-length", "0.1", "-out", out}},
		{"length too large", []string{"gen", "mesh", "weldingcart", "-length", "5.0", "-out", out}},
		{"width too small", []string{"gen", "mesh", "weldingcart", "-width", "0.1", "-out", out}},
		{"height too small", []string{"gen", "mesh", "weldingcart", "-height", "0.2", "-out", out}},
		{"negative height", []string{"gen", "mesh", "weldingcart", "-height", "-1", "-out", out}},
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
