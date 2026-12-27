package meshpr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshPressBrakeAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmesh   int
		expectMat    string
		expectPreset string
	}{
		{"hydraulic", 12, "press_factory_blue", "industrial"},
		{"stamping", 12, "press_cast_iron_green", "vintage"},
		{"hframe", 12, "press_shop_crimson", "workshop"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mprsbCommand}, []string{
				"gen", "mesh", "press",
				"-style", tc.name,
				"-stroke", "0.40",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh press %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mprsbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Material != tc.expectPreset || !doc.Lit || !doc.HasEmissive || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.expectMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.expectMat, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 2.0 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", tc.name, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			built, _, err := mprsbBuild(mprsbOptions{
				Style:    tc.name,
				Width:    mprsbDefaultWidth,
				Depth:    mprsbDefaultDepth,
				Height:   mprsbDefaultHeight,
				Stroke:   0.40,
				Lit:      true,
				Material: tc.expectPreset,
				Seed:     42,
			})
			if err != nil {
				t.Fatalf("mprsbBuild %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite UV %v", tc.name, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshPressBrakeVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical inputs produce byte-identical GLBs.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	var out1, err1, out2, err2 bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mprsbCommand}, []string{"gen", "mesh", "press", "-style", "hydraulic", "-seed", "77", "-o", p1}, nil, &out1, &err1); code != ExitOK {
		t.Fatalf("det1 exit %d: %s", code, err1.String())
	}
	if code := clikit.Run([]*clikit.Command{mprsbCommand}, []string{"gen", "mesh", "press", "-style", "hydraulic", "-seed", "77", "-o", p2}, nil, &out2, &err2); code != ExitOK {
		t.Fatalf("det2 exit %d: %s", code, err2.String())
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB output for identical seed")
	}
	if !strings.Contains(out1.String(), "style=hydraulic") || !strings.Contains(out1.String(), "material=industrial") {
		t.Fatalf("unexpected plain stdout: %q", out1.String())
	}

	// Stroke closure moves tool-steel punch geometry downward across all styles.
	for _, style := range []string{"hydraulic", "stamping", "hframe"} {
		openBuilt, _, err := mprsbBuild(mprsbOptions{
			Style:    style,
			Width:    mprsbDefaultWidth,
			Depth:    mprsbDefaultDepth,
			Height:   mprsbDefaultHeight,
			Stroke:   0.0,
			Lit:      true,
			Material: mprsbDefaultMaterialForStyle(style),
			Seed:     5,
		})
		if err != nil {
			t.Fatalf("%s open stroke build: %v", style, err)
		}
		closedBuilt, _, err := mprsbBuild(mprsbOptions{
			Style:    style,
			Width:    mprsbDefaultWidth,
			Depth:    mprsbDefaultDepth,
			Height:   mprsbDefaultHeight,
			Stroke:   1.0,
			Lit:      true,
			Material: mprsbDefaultMaterialForStyle(style),
			Seed:     5,
		})
		if err != nil {
			t.Fatalf("%s closed stroke build: %v", style, err)
		}

		openAvgY := mprsbPartAverageY(t, openBuilt, "press_hardened_tool_steel")
		closedAvgY := mprsbPartAverageY(t, closedBuilt, "press_hardened_tool_steel")
		if closedAvgY >= openAvgY-0.01 {
			t.Fatalf("%s expected closed stroke tool_steel avgY (%.4f) < open avgY (%.4f) - 0.01", style, closedAvgY, openAvgY)
		}
	}

	// Material presets override default style palette.
	for _, preset := range []struct {
		name      string
		expectMat string
	}{
		{"industrial", "press_factory_blue"},
		{"vintage", "press_cast_iron_green"},
		{"workshop", "press_shop_crimson"},
		{"safety", "press_safety_ochre"},
		{"weathered", "press_weathered_gunmetal"},
	} {
		_, rep, err := mprsbBuild(mprsbOptions{
			Style:    "hydraulic",
			Width:    mprsbDefaultWidth,
			Depth:    mprsbDefaultDepth,
			Height:   mprsbDefaultHeight,
			Stroke:   0.25,
			Lit:      true,
			Material: preset.name,
			Seed:     1,
		})
		if err != nil {
			t.Fatalf("preset %s build: %v", preset.name, err)
		}
		found := false
		for _, m := range rep.Materials {
			if m == preset.expectMat {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("preset %s expected material %q in %v", preset.name, preset.expectMat, rep.Materials)
		}
	}

	// -lit=false disables emissive values across all materials.
	builtUnlit, repUnlit, err := mprsbBuild(mprsbOptions{
		Style:    "hydraulic",
		Width:    mprsbDefaultWidth,
		Depth:    mprsbDefaultDepth,
		Height:   mprsbDefaultHeight,
		Stroke:   0.25,
		Lit:      false,
		Material: "industrial",
		Seed:     3,
	})
	if err != nil {
		t.Fatalf("unlit build: %v", err)
	}
	if repUnlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lit=false")
	}
	for _, part := range builtUnlit.Drawables[0].Parts {
		if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive on %s when -lit=false, got %v", part.Material.Name, part.Material.Emissive)
		}
	}

	// Dimensions flags scale machine bounds.
	_, smallRep, err := mprsbBuild(mprsbOptions{
		Style:    "hydraulic",
		Width:    1.4,
		Depth:    1.0,
		Height:   1.8,
		Stroke:   0.2,
		Lit:      true,
		Material: "industrial",
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("small build: %v", err)
	}
	_, bigRep, err := mprsbBuild(mprsbOptions{
		Style:    "hydraulic",
		Width:    3.8,
		Depth:    2.0,
		Height:   3.2,
		Stroke:   0.2,
		Lit:      true,
		Material: "industrial",
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("big build: %v", err)
	}
	if bigRep.BoundsMax[0]-bigRep.BoundsMin[0] <= smallRep.BoundsMax[0]-smallRep.BoundsMin[0]+1.0 {
		t.Fatalf("expected larger -width to expand X bounds: small=%v..%v big=%v..%v",
			smallRep.BoundsMin[0], smallRep.BoundsMax[0], bigRep.BoundsMin[0], bigRep.BoundsMax[0])
	}
	if bigRep.BoundsMax[1] <= smallRep.BoundsMax[1]+1.0 {
		t.Fatalf("expected larger -height to expand Y bounds: small=%v big=%v", smallRep.BoundsMax[1], bigRep.BoundsMax[1])
	}
}

func mprsbPartAverageY(t *testing.T, built *scenemodel.Built, matName string) float64 {
	t.Helper()
	sumY := 0.0
	count := 0
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			if part.Material.Name != matName {
				continue
			}
			for _, v := range part.Mesh.Positions {
				sumY += float64(v.Y)
				count++
			}
		}
	}
	if count == 0 {
		t.Fatalf("material %q not found in built scene", matName)
	}
	return sumY / float64(count)
}

func TestMeshPressBrakeFlagValidation(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "press"}},
		{"positional_arg", []string{"gen", "mesh", "press", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "press", "-o", outPath, "-style", "laser"}},
		{"bad_width", []string{"gen", "mesh", "press", "-o", outPath, "-width", "0.1"}},
		{"bad_depth", []string{"gen", "mesh", "press", "-o", outPath, "-depth", "9.0"}},
		{"bad_height", []string{"gen", "mesh", "press", "-o", outPath, "-height", "0.5"}},
		{"bad_stroke_low", []string{"gen", "mesh", "press", "-o", outPath, "-stroke", "-0.1"}},
		{"bad_stroke_high", []string{"gen", "mesh", "press", "-o", outPath, "-stroke", "1.5"}},
		{"bad_material", []string{"gen", "mesh", "press", "-o", outPath, "-material", "marble"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := clikit.Run([]*clikit.Command{mprsbCommand}, tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
