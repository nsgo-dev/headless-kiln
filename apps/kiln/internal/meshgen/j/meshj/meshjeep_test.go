package meshj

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

func TestMeshJeepAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	wantMats := []string{
		"body_paint",
		"body_accent",
		"frame_steel",
		"metal_chrome",
		"rubber_tire",
		"canvas_fabric",
		"canvas_stripe",
		"jerrycan_steel",
		"windshield_glass",
		"headlamp_light",
		"taillamp_light",
	}

	styles := []struct {
		name    string
		minTris int
	}{
		{name: "military", minTris: 3000},
		{name: "trail", minTris: 4000},
		{name: "safari", minTris: 4000},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "jeep",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh jeep %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mjeepResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Top || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Triangles < tc.minTris || doc.Vertices == 0 || !doc.HasUVs || !doc.HasTangents {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d uvs=%t tans=%t",
					tc.name, doc.Vertices, doc.Triangles, doc.HasUVs, doc.HasTangents)
			}
			if !slices.Equal(doc.Materials, wantMats) {
				t.Fatalf("%s materials = %v, want %v", tc.name, doc.Materials, wantMats)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: bounds=%+v", tc.name, doc.Bounds)
			}
			if doc.Width < 1.2 || doc.Depth < 2.8 || doc.Height < 1.4 {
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
			if len(g.Materials) != len(wantMats) {
				t.Fatalf("%s glTF material count %d != %d", tc.name, len(g.Materials), len(wantMats))
			}

			built, _, err := mjeepBuildScene(mjeepOptions{
				Style: tc.name,
				Top:   true,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mjeepBuildScene %s: %v", tc.name, err)
			}
			mjeepAssertBuiltValid(t, tc.name, built)
		})
	}
}

func mjeepAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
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
					t.Fatalf("%s part %s has non-finite uv %v", label, part.Material.Name, uv)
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

func TestMeshJeepTopAndLitVariations(t *testing.T) {
	for _, style := range []string{"military", "trail", "safari"} {
		builtTop, repTop, err := mjeepBuildScene(mjeepOptions{Style: style, Top: true, Lit: true, Seed: 7})
		if err != nil {
			t.Fatalf("%s top=true: %v", style, err)
		}
		builtOpen, repOpen, err := mjeepBuildScene(mjeepOptions{Style: style, Top: false, Lit: false, Seed: 7})
		if err != nil {
			t.Fatalf("%s top=false: %v", style, err)
		}
		mjeepAssertBuiltValid(t, style+"-open", builtOpen)

		if repTop.Triangles <= repOpen.Triangles {
			t.Fatalf("%s expected -top=true tris (%d) > -top=false tris (%d)", style, repTop.Triangles, repOpen.Triangles)
		}

		// Verify headlamp_light & taillamp_light emissive flags toggle with -lit.
		var litHeadEmissive, unlitHeadEmissive float32
		for _, p := range builtTop.Drawables[0].Parts {
			if p.Material.Name == "headlamp_light" {
				litHeadEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
			}
		}
		for _, p := range builtOpen.Drawables[0].Parts {
			if p.Material.Name == "headlamp_light" {
				unlitHeadEmissive = p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
			}
		}
		if litHeadEmissive <= 1.0 {
			t.Fatalf("%s expected emissive headlamps when -lit=true, got %v", style, litHeadEmissive)
		}
		if unlitHeadEmissive != 0 {
			t.Fatalf("%s expected zero emissive headlamps when -lit=false, got %v", style, unlitHeadEmissive)
		}
	}
}

func TestMeshJeepDimensionScalingAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsA := []string{
		"gen", "mesh", "jeep", "-style", "trail",
		"-width", "2.1", "-depth", "4.4", "-height", "2.0",
		"-top=true", "-lit=true", "-seed", "99",
		"-o", outA,
	}
	argsB := []string{
		"gen", "mesh", "jeep", "-style", "trail",
		"-width", "2.1", "-depth", "4.4", "-height", "2.0",
		"-top=true", "-lit=true", "-seed", "99",
		"-o", outB,
	}

	var stdoutA, stderrA, stdoutB, stderrB bytes.Buffer
	if code := Run(argsA, nil, &stdoutA, &stderrA); code != ExitOK {
		t.Fatalf("run A failed (%d): %s", code, stderrA.String())
	}
	if code := Run(argsB, nil, &stdoutB, &stderrB); code != ExitOK {
		t.Fatalf("run B failed (%d): %s", code, stderrB.String())
	}
	if !strings.Contains(stdoutA.String(), "style=trail") || !strings.Contains(stdoutA.String(), "2.10x4.40x2.00m") {
		t.Fatalf("unexpected plain stdout: %q", stdoutA.String())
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
		t.Fatalf("expected deterministic byte-identical GLB for identical seed")
	}

	built, rep, err := mjeepBuildScene(mjeepOptions{
		Style:  "trail",
		Width:  2.1,
		Depth:  4.4,
		Height: 2.0,
		Top:    true,
		Lit:    true,
		Seed:   99,
	})
	if err != nil {
		t.Fatalf("mjeepBuildScene scaled: %v", err)
	}
	mjeepAssertBuiltValid(t, "trail-scaled", built)
	if math.Abs(rep.Width-2.1) > 1e-3 || math.Abs(rep.Depth-4.4) > 1e-3 || math.Abs(rep.Height-2.0) > 1e-3 {
		t.Fatalf("scaled dims mismatch: got %.4fx%.4fx%.4f", rep.Width, rep.Depth, rep.Height)
	}
	if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("scaled jeep not grounded at y=0: %+v", rep.Bounds)
	}
}

func TestMeshJeepCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "jeep"},
		{"gen", "mesh", "jeep", "extra.glb", "-o", outPath},
		{"gen", "mesh", "jeep", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "jeep", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "jeep", "-width", "9.0", "-o", outPath},
		{"gen", "mesh", "jeep", "-depth", "0.5", "-o", outPath},
		{"gen", "mesh", "jeep", "-depth", "15.0", "-o", outPath},
		{"gen", "mesh", "jeep", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "jeep", "-height", "8.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
