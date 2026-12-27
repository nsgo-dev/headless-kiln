package meshgu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshMedbayBedAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"biobed", 9},
		{"icu", 9},
		{"field", 9},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mmdbbBuild(mmdbbOptions{
				Style:   tc.name,
				Length:  mmdbbDefaultLength,
				Width:   mmdbbDefaultWidth,
				Height:  mmdbbDefaultHeight,
				Incline: mmdbbDefaultIncline,
				Rails:   true,
				IV:      true,
				Lit:     true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mmdbbBuild(%s) failed: %v", tc.name, err)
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
				t.Fatalf("expected bed grounded at y=0, got boundsMin.y=%v", rep.BoundsMin[1])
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

func TestMeshMedbayBedFlagsEffect(t *testing.T) {
	// -incline elevates backrest and adds lift actuator geometry.
	for _, style := range []string{"biobed", "icu", "field"} {
		_, repFlat, err := mmdbbBuild(mmdbbOptions{
			Style: style, Length: 2.15, Width: 0.95, Height: 0.78, Incline: 0, Rails: false, IV: false, Lit: false, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s flat: %v", style, err)
		}
		_, repInclined, err := mmdbbBuild(mmdbbOptions{
			Style: style, Length: 2.15, Width: 0.95, Height: 0.78, Incline: 45, Rails: false, IV: false, Lit: false, Seed: 7,
		})
		if err != nil {
			t.Fatalf("%s inclined: %v", style, err)
		}
		if repInclined.BoundsMax[1] <= repFlat.BoundsMax[1]+0.15 {
			t.Fatalf("%s: expected -incline=45 to raise bed height, flat=%.2f inclined=%.2f", style, repFlat.BoundsMax[1], repInclined.BoundsMax[1])
		}
		if repInclined.Vertices <= repFlat.Vertices {
			t.Fatalf("%s: expected -incline=45 to add actuator vertices, flat=%d inclined=%d", style, repFlat.Vertices, repInclined.Vertices)
		}
	}

	// -rails adds side safety rails or overhead diagnostic scanner arch.
	for _, style := range []string{"biobed", "icu", "field"} {
		_, repNoRails, err := mmdbbBuild(mmdbbOptions{
			Style: style, Length: 2.15, Width: 0.95, Height: 0.78, Incline: 15, Rails: false, IV: false, Lit: true, Seed: 11,
		})
		if err != nil {
			t.Fatalf("%s no rails: %v", style, err)
		}
		_, repRails, err := mmdbbBuild(mmdbbOptions{
			Style: style, Length: 2.15, Width: 0.95, Height: 0.78, Incline: 15, Rails: true, IV: false, Lit: true, Seed: 11,
		})
		if err != nil {
			t.Fatalf("%s with rails: %v", style, err)
		}
		if repRails.Vertices <= repNoRails.Vertices {
			t.Fatalf("%s: expected -rails=true to add vertices, noRails=%d rails=%d", style, repNoRails.Vertices, repRails.Vertices)
		}
	}

	// -iv adds IV pole and bedside vitals monitor stand.
	for _, style := range []string{"biobed", "icu", "field"} {
		_, repNoIV, err := mmdbbBuild(mmdbbOptions{
			Style: style, Length: 2.15, Width: 0.95, Height: 0.78, Incline: 15, Rails: true, IV: false, Lit: true, Seed: 13,
		})
		if err != nil {
			t.Fatalf("%s no iv: %v", style, err)
		}
		_, repIV, err := mmdbbBuild(mmdbbOptions{
			Style: style, Length: 2.15, Width: 0.95, Height: 0.78, Incline: 15, Rails: true, IV: true, Lit: true, Seed: 13,
		})
		if err != nil {
			t.Fatalf("%s with iv: %v", style, err)
		}
		if repIV.BoundsMax[1] <= repNoIV.BoundsMax[1]+0.3 {
			t.Fatalf("%s: expected -iv=true to raise max Y via IV pole, noIV=%.2f iv=%.2f", style, repNoIV.BoundsMax[1], repIV.BoundsMax[1])
		}
		if repIV.Vertices <= repNoIV.Vertices {
			t.Fatalf("%s: expected -iv=true to add vertices, noIV=%d iv=%d", style, repNoIV.Vertices, repIV.Vertices)
		}
	}

	// -lit toggles glowing vitals monitor display & scanner strips.
	for _, style := range []string{"biobed", "icu", "field"} {
		bDark, repDark, err := mmdbbBuild(mmdbbOptions{
			Style: style, Length: 2.15, Width: 0.95, Height: 0.78, Incline: 18, Rails: true, IV: true, Lit: false, Seed: 9,
		})
		if err != nil {
			t.Fatalf("%s unlit: %v", style, err)
		}
		bLit, repLit, err := mmdbbBuild(mmdbbOptions{
			Style: style, Length: 2.15, Width: 0.95, Height: 0.78, Incline: 18, Rails: true, IV: true, Lit: true, Seed: 9,
		})
		if err != nil {
			t.Fatalf("%s lit: %v", style, err)
		}
		for _, p := range bDark.Drawables[0].Parts {
			if p.Material.Name == "medbay_glow" {
				t.Fatalf("%s: expected -lit=false to omit medbay_glow submesh", style)
			}
		}
		hasEmissive := false
		for _, p := range bLit.Drawables[0].Parts {
			if p.Material.Name == "medbay_glow" && (p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0) {
				hasEmissive = true
			}
		}
		if !hasEmissive {
			t.Fatalf("%s: expected -lit=true to emit medbay_glow with positive emissive", style)
		}
		if repLit.Vertices <= repDark.Vertices {
			t.Fatalf("%s: expected -lit=true to add emissive geometry, dark=%d lit=%d", style, repDark.Vertices, repLit.Vertices)
		}
	}

	// Material presets change primary frame material cleanly.
	bClin, _, err := mmdbbBuild(mmdbbOptions{Style: "biobed", Length: 2.15, Width: 0.95, Height: 0.78, Incline: 15, Rails: true, IV: true, Lit: true, Material: "clinical", Seed: 1})
	if err != nil {
		t.Fatalf("clinical material: %v", err)
	}
	bChrome, _, err := mmdbbBuild(mmdbbOptions{Style: "biobed", Length: 2.15, Width: 0.95, Height: 0.78, Incline: 15, Rails: true, IV: true, Lit: true, Material: "chrome", Seed: 1})
	if err != nil {
		t.Fatalf("chrome material: %v", err)
	}
	if bChrome.Drawables[0].Parts[0].Material.Metallic <= bClin.Drawables[0].Parts[0].Material.Metallic {
		t.Fatalf("expected chrome preset to have higher metallic than clinical")
	}

	// Dimensions scale bounds cleanly.
	_, repSmall, err := mmdbbBuild(mmdbbOptions{Style: "icu", Length: 1.6, Width: 0.65, Height: 0.55, Incline: 10, Rails: true, IV: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("small icu: %v", err)
	}
	_, repLarge, err := mmdbbBuild(mmdbbOptions{Style: "icu", Length: 2.8, Width: 1.4, Height: 1.15, Incline: 10, Rails: true, IV: true, Lit: true, Seed: 1})
	if err != nil {
		t.Fatalf("large icu: %v", err)
	}
	if (repLarge.BoundsMax[0] - repLarge.BoundsMin[0]) <= (repSmall.BoundsMax[0] - repSmall.BoundsMin[0]) {
		t.Fatalf("expected wider -width to increase X span")
	}
	if repLarge.BoundsMax[1] <= repSmall.BoundsMax[1] {
		t.Fatalf("expected taller -height to increase Y span")
	}
	if (repLarge.BoundsMax[2] - repLarge.BoundsMin[2]) <= (repSmall.BoundsMax[2] - repSmall.BoundsMin[2]) {
		t.Fatalf("expected longer -length to increase Z span")
	}
}

func TestMeshMedbayBedDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	opts := mmdbbOptions{
		Style: "icu", Length: 2.2, Width: 1.0, Height: 0.80, Incline: 22,
		Rails: true, IV: true, Lit: true, Material: "clinical", Seed: 101,
	}
	if _, err := mmdbbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mmdbbWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	optsDiff := opts
	optsDiff.Seed = 102
	if _, err := mmdbbWriteGLB(outC, optsDiff); err != nil {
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

func TestMeshMedbayBedCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outBiobed := filepath.Join(dir, "biobed.glb")

	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mmdbbCommand}, []string{
		"gen", "mesh", "gurney",
		"-style", "biobed",
		"-length", "2.25",
		"-width", "1.02",
		"-height", "0.82",
		"-incline", "25",
		"-rails=true",
		"-iv=true",
		"-lit=true",
		"-material", "titanium",
		"-seed", "19",
		"-json",
		"-o", outBiobed,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gurney biobed exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmdbbResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outBiobed ||
		doc.Style != "biobed" || doc.Length != 2.25 || doc.Width != 1.02 ||
		doc.Height != 0.82 || doc.Incline != 25 || !doc.Rails || !doc.IV || !doc.Lit ||
		doc.Material != "titanium" || doc.Seed != 19 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outBiobed)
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

	// Plain text run for field cot style with -rails=false -lit=false.
	outField := filepath.Join(dir, "field.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mmdbbCommand}, []string{
		"gen", "mesh", "gurney",
		"-style", "field",
		"-incline", "12",
		"-rails=false",
		"-lit=false",
		"-o", outField,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gurney field exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=field") ||
		!strings.Contains(stdout.String(), "rails=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("expected plain-text summary, got %q", stdout.String())
	}

	// Usage validation errors.
	badCases := [][]string{
		{"gen", "mesh", "gurney"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "extra"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-style", "unknown"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-length", "0.5"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-length", "5.0"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-width", "0.2"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-width", "3.0"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-height", "0.1"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-height", "2.5"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-incline", "-5"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-incline", "75"},
		{"gen", "mesh", "gurney", "-o", filepath.Join(dir, "x.glb"), "-material", "wood"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if code := clikit.Run([]*clikit.Command{mmdbbCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
