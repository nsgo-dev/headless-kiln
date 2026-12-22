package meshho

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

func TestMeshHospitalCartAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name       string
		defaultMat string
	}{
		{"crash", "er-red"},
		{"surgical", "stainless"},
		{"scifi", "scifi-white"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "hospitalcart",
				"-style", tc.name,
				"-width", "0.82",
				"-depth", "0.58",
				"-height", "1.42",
				"-open", "0",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshhospitalcart %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhspcResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Material != tc.defaultMat || !doc.Lit ||
				math.Abs(doc.Open) > 1e-6 || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes != 9 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", tc.name, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-1.42) > 1e-2 {
				t.Fatalf("style %s height mismatch: got %f, want 1.42", tc.name, doc.BoundsMax[1])
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-0.82) > 1e-2 || math.Abs(gotD-0.58) > 1e-2 {
				t.Fatalf("style %s closed footprint mismatch: got %.3fx%.3f, want 0.82x0.58", tc.name, gotW, gotD)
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
				t.Fatalf("style %s material count mismatch: glb=%d report=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mhspcBuildScene(mhspcOptions{
				Style:  tc.name,
				Width:  0.82,
				Depth:  0.58,
				Height: 1.42,
				Open:   0.45,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mhspcBuildScene(%s): %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("style %s part %d attribute length mismatch", tc.name, p.MeshID)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d indices not multiple of 3", tc.name, p.MeshID)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %d index %d out of range %d", tc.name, p.MeshID, idx, nVerts)
						}
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %d non-finite position %v", tc.name, p.MeshID, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d non-unit normal %v (len=%f)", tc.name, p.MeshID, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d non-finite UV %v", tc.name, p.MeshID, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshHospitalCartOpenLitAndMaterials(t *testing.T) {
	dir := t.TempDir()

	// Verify -open pulls the active supply drawer forward monotonically.
	var prevMaxZ float64
	for i, openVal := range []float64{0.0, 0.5, 1.0} {
		_, rep, err := mhspcBuildScene(mhspcOptions{
			Style: "crash", Width: 0.78, Depth: 0.56, Height: 1.38, Open: openVal, Lit: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("open=%.1f build: %v", openVal, err)
		}
		if i > 0 && rep.BoundsMax[2] <= prevMaxZ+0.02 {
			t.Fatalf("expected drawer max Z to increase with -open: prev=%.4f cur=%.4f", prevMaxZ, rep.BoundsMax[2])
		}
		prevMaxZ = rep.BoundsMax[2]
	}

	// Verify -lit toggles emissive values on ECG and LED materials.
	builtLit, _, err := mhspcBuildScene(mhspcOptions{
		Style: "scifi", Width: 0.78, Depth: 0.56, Height: 1.38, Open: 0.35, Lit: true, Seed: 2,
	})
	if err != nil {
		t.Fatalf("lit build: %v", err)
	}
	builtDark, _, err := mhspcBuildScene(mhspcOptions{
		Style: "scifi", Width: 0.78, Depth: 0.56, Height: 1.38, Open: 0.35, Lit: false, Seed: 2,
	})
	if err != nil {
		t.Fatalf("dark build: %v", err)
	}
	emissiveCount := 0
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.1 || p.Material.Emissive.Y > 0.1 || p.Material.Emissive.Z > 0.1 {
			emissiveCount++
		}
	}
	if emissiveCount < 2 {
		t.Fatalf("expected at least 2 emissive materials (ECG + LED) when -lit=true, got %d", emissiveCount)
	}
	for _, p := range builtDark.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive when -lit=false, got %v on %s", p.Material.Emissive, p.Material.Name)
		}
	}

	// Verify material presets override body finish cleanly.
	for _, preset := range []string{"er-red", "stainless", "scifi-white", "icu-blue", "worn"} {
		outPath := filepath.Join(dir, "mat-"+preset+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "hospitalcart", "-style", "crash", "-material", preset, "-lit=false", "-out", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("material %s exit %d, stderr=%s", preset, code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, outPath) || !strings.Contains(out, "material="+preset) || !strings.Contains(out, "lit=false") {
			t.Fatalf("unexpected plain stdout for %s: %q", preset, out)
		}
	}
}

func TestMeshHospitalCartDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "42"},
		{outB, "42"},
		{outC, "99"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "hospitalcart", "-style", "crash", "-open", "0.5", "-seed", tc.seed, "-out", tc.out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run seed=%s exit %d: %s", tc.seed, code, stderr.String())
		}
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	cBytes, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read c: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected byte-identical GLB output for identical seed")
	}
	if bytes.Equal(aBytes, cBytes) {
		t.Fatalf("expected different GLB output for different seeds")
	}
}

func TestMeshHospitalCartValidation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := [][]string{
		{"gen", "mesh", "hospitalcart"},
		{"gen", "mesh", "hospitalcart", "-out", out, "extra"},
		{"gen", "mesh", "hospitalcart", "-out", out, "-style", "ambulance"},
		{"gen", "mesh", "hospitalcart", "-out", out, "-material", "neon-pink"},
		{"gen", "mesh", "hospitalcart", "-out", out, "-width", "0"},
		{"gen", "mesh", "hospitalcart", "-out", out, "-depth", "-0.5"},
		{"gen", "mesh", "hospitalcart", "-out", out, "-height", "0"},
		{"gen", "mesh", "hospitalcart", "-out", out, "-open", "-0.1"},
		{"gen", "mesh", "hospitalcart", "-out", out, "-open", "1.2"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code == ExitOK {
			t.Fatalf("expected failure for args %v, got ExitOK", args)
		}
	}
}
