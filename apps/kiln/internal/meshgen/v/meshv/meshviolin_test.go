package meshv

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

func TestMeshViolinPresetsAndMeshValidity(t *testing.T) {
	presets := []string{
		mvlnPresetViolin,
		mvlnPresetViola,
		mvlnPresetCello,
		mvlnPresetDoubleBass,
		mvlnPresetBaroque,
		mvlnPresetElectric,
	}

	heights := make(map[string]float64, len(presets))
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mvlnBuild(mvlnOptions{
				Preset:  preset,
				Scale:   1.0,
				Bow:     true,
				Stand:   false,
				Strings: 4,
				Varnish: mvlnVarnishAmber,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mvlnBuild(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if len(rep.Materials) < 5 {
				t.Fatalf("expected at least 5 materials (including bow horsehair) for %s, got %v", preset, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height for %s, got min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}
			heights[preset] = rep.BoundsMax[1] - rep.BoundsMin[1]

			// Verify every part has valid indices and finite coordinates/normals/UVs.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s in %s: pos=%d idx=%d", p.Material.Name, preset, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s", preset, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("out-of-bounds index %d >= %d in %s/%s", idx, nPos, preset, p.Material.Name)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex in %s/%s: %+v", preset, p.Material.Name, v)
						}
					}
				}
			}
		})
	}

	// Verify instrument family relative scale progression (using non-bow heights or overall heights).
	if !(heights[mvlnPresetCello] > heights[mvlnPresetViolin] && heights[mvlnPresetDoubleBass] > heights[mvlnPresetCello]) {
		t.Fatalf("expected cello > violin and doublebass > cello in height, got %+v", heights)
	}
}

func TestMeshViolinFlagsAndVarnishes(t *testing.T) {
	// Bow toggle changes material count and vertex count.
	_, repWithBow, err := mvlnBuild(mvlnOptions{
		Preset: mvlnPresetViolin, Scale: 1.0, Bow: true, Stand: false, Strings: 4, Varnish: mvlnVarnishAmber, Seed: 1,
	})
	if err != nil {
		t.Fatalf("with bow: %v", err)
	}
	_, repNoBow, err := mvlnBuild(mvlnOptions{
		Preset: mvlnPresetViolin, Scale: 1.0, Bow: false, Stand: false, Strings: 4, Varnish: mvlnVarnishAmber, Seed: 1,
	})
	if err != nil {
		t.Fatalf("no bow: %v", err)
	}
	if repWithBow.Vertices <= repNoBow.Vertices || len(repWithBow.Materials) <= len(repNoBow.Materials) {
		t.Fatalf("expected -bow=true to add geometry and horsehair material: with=%+v without=%+v", repWithBow, repNoBow)
	}

	// Stand toggle adds stand material and stays grounded at y=0.
	_, repStand, err := mvlnBuild(mvlnOptions{
		Preset: mvlnPresetViola, Scale: 1.0, Bow: true, Stand: true, Strings: 4, Varnish: mvlnVarnishCrimson, Seed: 3,
	})
	if err != nil {
		t.Fatalf("with stand: %v", err)
	}
	if len(repStand.Materials) != 6 {
		t.Fatalf("expected 6 materials with bow+stand, got %v", repStand.Materials)
	}
	if math.Abs(repStand.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected stand assembly grounded at y=0, got %v", repStand.BoundsMin)
	}

	// 5 strings adds extra string/peg/tuner geometry compared to 4 strings.
	_, rep4, err := mvlnBuild(mvlnOptions{
		Preset: mvlnPresetViolin, Scale: 1.0, Bow: false, Stand: false, Strings: 4, Varnish: mvlnVarnishNatural, Seed: 2,
	})
	if err != nil {
		t.Fatalf("4 strings: %v", err)
	}
	_, rep5, err := mvlnBuild(mvlnOptions{
		Preset: mvlnPresetViolin, Scale: 1.0, Bow: false, Stand: false, Strings: 5, Varnish: mvlnVarnishNatural, Seed: 2,
	})
	if err != nil {
		t.Fatalf("5 strings: %v", err)
	}
	if rep5.Triangles <= rep4.Triangles {
		t.Fatalf("expected 5 strings to add triangles: 4=%d 5=%d", rep4.Triangles, rep5.Triangles)
	}

	// Scale factor scales bounding height linearly.
	_, rep2x, err := mvlnBuild(mvlnOptions{
		Preset: mvlnPresetViolin, Scale: 2.0, Bow: false, Stand: false, Strings: 4, Varnish: mvlnVarnishNatural, Seed: 2,
	})
	if err != nil {
		t.Fatalf("scale 2x: %v", err)
	}
	h1 := rep4.BoundsMax[1] - rep4.BoundsMin[1]
	h2 := rep2x.BoundsMax[1] - rep2x.BoundsMin[1]
	if math.Abs(h2-2.0*h1) > 1e-4 {
		t.Fatalf("expected 2x scale height %.5f, got %.5f", 2.0*h1, h2)
	}

	// All varnishes produce valid distinct spruce base colors.
	varnishes := []string{mvlnVarnishAmber, mvlnVarnishCrimson, mvlnVarnishEbony, mvlnVarnishNatural, mvlnVarnishSunburst}
	seen := make(map[[3]int]string)
	for _, v := range varnishes {
		built, _, err := mvlnBuild(mvlnOptions{
			Preset: mvlnPresetViolin, Scale: 1.0, Bow: false, Stand: false, Strings: 4, Varnish: v, Seed: 1,
		})
		if err != nil {
			t.Fatalf("varnish %s: %v", v, err)
		}
		col := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]int{int(col.X * 1000), int(col.Y * 1000), int(col.Z * 1000)}
		if prev, dup := seen[key]; dup {
			t.Fatalf("varnish %s duplicated spruce color of %s", v, prev)
		}
		seen[key] = v
	}
}

func TestMeshViolinDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mvlnOptions{
		Preset:  mvlnPresetCello,
		Scale:   1.1,
		Bow:     true,
		Stand:   true,
		Strings: 5,
		Varnish: mvlnVarnishSunburst,
		Seed:    99,
	}
	if _, err := mvlnWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mvlnWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB bytes for identical options")
	}
}

func TestMeshViolinCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	outJSON := filepath.Join(dir, "concert_violin.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "violin",
		"-preset", "violin",
		"-scale", "1.0",
		"-bow=true",
		"-stand=true",
		"-strings", "4",
		"-varnish", "crimson",
		"-seed", "7",
		"-json",
		"-out", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshviolin exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mvlnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJSON ||
		doc.Preset != "violin" || doc.Varnish != "crimson" || doc.Strings != 4 ||
		!doc.Bow || !doc.Stand || doc.Seed != 7 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 6 ||
		math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Plain text run with electric preset and -bow=false.
	outPlain := filepath.Join(dir, "electric.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "violin",
		"-preset", "electric",
		"-bow=false",
		"-strings", "5",
		"-varnish", "ebony",
		"-out", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshviolin electric exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) ||
		!strings.Contains(stdout.String(), "preset=electric") ||
		!strings.Contains(stdout.String(), "varnish=ebony") ||
		!strings.Contains(stdout.String(), "strings=5") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshViolinCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -out", []string{"gen", "mesh", "violin"}},
		{"extra positional arg", []string{"gen", "mesh", "violin", "-out", out, "extra"}},
		{"bad preset", []string{"gen", "mesh", "violin", "-preset", "banjo", "-out", out}},
		{"bad varnish", []string{"gen", "mesh", "violin", "-varnish", "neon", "-out", out}},
		{"bad strings", []string{"gen", "mesh", "violin", "-strings", "6", "-out", out}},
		{"scale zero", []string{"gen", "mesh", "violin", "-scale", "0", "-out", out}},
		{"scale too large", []string{"gen", "mesh", "violin", "-scale", "50", "-out", out}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("expected ExitUsage for %s, got %d (stderr=%s)", tc.name, code, stderr.String())
			}
		})
	}
}
