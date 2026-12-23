package meshfe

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

func TestMeshFerryboatAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"carferry", 10},
		{"commuter", 10},
		{"heritage", 10},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mfrbtBuild(mfrbtOptions{
				Style:  tc.name,
				Width:  mfrbtDefaultWidth,
				Depth:  mfrbtDefaultDepth,
				Height: mfrbtDefaultHeight,
				Ramp:   true,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mfrbtBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.name {
				t.Fatalf("style = %q, want %q", rep.Style, tc.name)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < tc.minMaterials {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.minMaterials, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected ferry grounded at y=0, got boundsMin.y=%v", rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
			}

			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					m := p.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("invalid part %s: pos=%d idx=%d", p.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("attribute length mismatch on %s: pos=%d norm=%d uv=%d",
							p.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
					}
					for i, v := range m.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %s[%d]: %+v", p.Material.Name, i, v)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("non-unit normal at %s[%d]: %+v (len=%v)", p.Material.Name, i, n, l)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV at %s[%d]: %+v", p.Material.Name, i, uv)
						}
					}
					for i, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("out-of-range index at %s[%d]: %d >= %d", p.Material.Name, i, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshFerryboatFlagsEffect(t *testing.T) {
	// -ramp extends bow/stern loading ramps and adds geometry in every style.
	for _, style := range []string{"carferry", "commuter", "heritage"} {
		_, repNoRamp, err := mfrbtBuild(mfrbtOptions{
			Style: style, Width: 9.6, Depth: 24.0, Height: 8.2, Ramp: false, Lit: true, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s no ramp: %v", style, err)
		}
		_, repRamp, err := mfrbtBuild(mfrbtOptions{
			Style: style, Width: 9.6, Depth: 24.0, Height: 8.2, Ramp: true, Lit: true, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s with ramp: %v", style, err)
		}
		if math.Abs(repNoRamp.BoundsMin[1]) > 1e-5 || math.Abs(repRamp.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s: expected grounded keel, got noRamp=%v ramp=%v", style, repNoRamp.BoundsMin[1], repRamp.BoundsMin[1])
		}
		spanNoRamp := repNoRamp.BoundsMax[2] - repNoRamp.BoundsMin[2]
		spanRamp := repRamp.BoundsMax[2] - repRamp.BoundsMin[2]
		if spanRamp <= spanNoRamp+0.5 {
			t.Fatalf("%s: expected -ramp=true to extend Z span, noRamp=%.2f ramp=%.2f", style, spanNoRamp, spanRamp)
		}
		if repRamp.Vertices <= repNoRamp.Vertices {
			t.Fatalf("%s: expected -ramp=true to add vertices, noRamp=%d ramp=%d", style, repNoRamp.Vertices, repRamp.Vertices)
		}
	}

	// -lit toggles glowing cabin windows, bridge panels & navigation lights.
	for _, style := range []string{"carferry", "commuter", "heritage"} {
		bDark, repDark, err := mfrbtBuild(mfrbtOptions{
			Style: style, Width: 9.6, Depth: 24.0, Height: 8.2, Ramp: true, Lit: false, Seed: 9,
		})
		if err != nil {
			t.Fatalf("%s unlit: %v", style, err)
		}
		bLit, repLit, err := mfrbtBuild(mfrbtOptions{
			Style: style, Width: 9.6, Depth: 24.0, Height: 8.2, Ramp: true, Lit: true, Seed: 9,
		})
		if err != nil {
			t.Fatalf("%s lit: %v", style, err)
		}
		hasGlowDark := false
		for _, p := range bDark.Drawables[0].Parts {
			if p.Material.Name == "ferry_glow" {
				hasGlowDark = true
			}
		}
		if hasGlowDark {
			t.Fatalf("%s: expected -lit=false to omit ferry_glow submesh", style)
		}
		hasEmissiveLit := false
		for _, p := range bLit.Drawables[0].Parts {
			if p.Material.Name == "ferry_glow" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
				hasEmissiveLit = true
			}
		}
		if !hasEmissiveLit {
			t.Fatalf("%s: expected -lit=true to emit ferry_glow with positive emissive", style)
		}
		if repLit.Vertices <= repDark.Vertices {
			t.Fatalf("%s: expected -lit=true to add emissive geometry, dark=%d lit=%d", style, repDark.Vertices, repLit.Vertices)
		}
	}

	// Dimensions scale bounds cleanly.
	_, repSmall, err := mfrbtBuild(mfrbtOptions{Style: "carferry", Width: 6.0, Depth: 16.0, Height: 5.5, Ramp: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("small carferry: %v", err)
	}
	_, repLarge, err := mfrbtBuild(mfrbtOptions{Style: "carferry", Width: 14.0, Depth: 40.0, Height: 12.0, Ramp: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("large carferry: %v", err)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected wider -width to increase X span")
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] {
		t.Fatalf("expected taller -height to increase Y span")
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2] - repSmall.BoundsMin[2]) {
		t.Fatalf("expected longer -depth to increase Z span")
	}
}

func TestMeshFerryboatDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mfrbtOptions{Style: "heritage", Width: 8.8, Depth: 22.0, Height: 7.8, Ramp: true, Lit: true, Seed: 101}
	if _, err := mfrbtWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mfrbtWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 102
	if _, err := mfrbtWriteGLB(outC, optsDiff); err != nil {
		t.Fatalf("write C: %v", err)
	}

	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	cBytes, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}

	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("expected bit-for-bit deterministic GLB output for identical options")
	}
	if bytes.Equal(aBytes, cBytes) {
		t.Fatalf("expected different seeds to produce distinct GLB output")
	}
}

func TestMeshFerryboatCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outCommuter := filepath.Join(dir, "commuter.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ferryboat",
		"-style", "commuter",
		"-width", "10.2",
		"-depth", "28.0",
		"-height", "8.6",
		"-ramp=true",
		"-lit=true",
		"-seed", "19",
		"-json",
		"-o", outCommuter,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ferryboat commuter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfrbtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCommuter ||
		doc.Style != "commuter" || doc.Width != 10.2 || doc.Depth != 28.0 ||
		doc.Height != 8.6 || !doc.Ramp || !doc.Lit || doc.Seed != 19 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outCommuter)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 8 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for heritage style with -ramp=false -lit=false.
	outHeritage := filepath.Join(dir, "heritage.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "ferryboat",
		"-style", "heritage",
		"-ramp=false",
		"-lit=false",
		"-o", outHeritage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh ferryboat heritage exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=heritage") ||
		!strings.Contains(stdout.String(), "ramp=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("expected plain-text summary, got %q", stdout.String())
	}

	// Usage validation errors.
	badCases := [][]string{
		{"gen", "mesh", "ferryboat"},
		{"gen", "mesh", "ferryboat", "-o", filepath.Join(dir, "x.glb"), "extra"},
		{"gen", "mesh", "ferryboat", "-o", filepath.Join(dir, "x.glb"), "-style", "unknown"},
		{"gen", "mesh", "ferryboat", "-o", filepath.Join(dir, "x.glb"), "-width", "1.0"},
		{"gen", "mesh", "ferryboat", "-o", filepath.Join(dir, "x.glb"), "-width", "40.0"},
		{"gen", "mesh", "ferryboat", "-o", filepath.Join(dir, "x.glb"), "-depth", "2.0"},
		{"gen", "mesh", "ferryboat", "-o", filepath.Join(dir, "x.glb"), "-depth", "120.0"},
		{"gen", "mesh", "ferryboat", "-o", filepath.Join(dir, "x.glb"), "-height", "1.0"},
		{"gen", "mesh", "ferryboat", "-o", filepath.Join(dir, "x.glb"), "-height", "40.0"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
