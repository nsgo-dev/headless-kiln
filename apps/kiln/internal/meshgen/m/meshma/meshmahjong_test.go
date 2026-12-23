package meshma

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshMahjongStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minMaterials int
	}{
		{name: "classic", minMaterials: 8},
		{name: "automatic", minMaterials: 8},
		{name: "teahouse", minMaterials: 8},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "mahjong",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh mahjong %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mmhjgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Tiles || doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < mmhjgDefaultHeight*0.95 {
				t.Fatalf("style %s unexpectedly short: bounds_max=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("style %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}

			// Verify mesh geometry integrity directly from builder.
			built, _, err := mmhjgBuildScene(mmhjgOptions{
				Style:  tc.name,
				Width:  mmhjgDefaultWidth,
				Depth:  mmhjgDefaultDepth,
				Height: mmhjgDefaultHeight,
				Tiles:  true,
				Lit:    false,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mmhjgBuildScene %s: %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid counts verts=%d indices=%d", tc.name, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s non-finite position %v", tc.name, p.Material.Name, pos)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s non-finite uv %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s non-unit normal %v (len=%v)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshMahjongTilesAndLitToggles(t *testing.T) {
	// Verify -tiles=false vs -tiles=true across all styles.
	for _, style := range []string{"classic", "automatic", "teahouse"} {
		t.Run("tiles_"+style, func(t *testing.T) {
			_, bare, err := mmhjgBuildScene(mmhjgOptions{
				Style:  style,
				Width:  mmhjgDefaultWidth,
				Depth:  mmhjgDefaultDepth,
				Height: mmhjgDefaultHeight,
				Tiles:  false,
				Lit:    false,
				Seed:   5,
			})
			if err != nil {
				t.Fatalf("bare build %s: %v", style, err)
			}
			_, full, err := mmhjgBuildScene(mmhjgOptions{
				Style:  style,
				Width:  mmhjgDefaultWidth,
				Depth:  mmhjgDefaultDepth,
				Height: mmhjgDefaultHeight,
				Tiles:  true,
				Lit:    false,
				Seed:   5,
			})
			if err != nil {
				t.Fatalf("full build %s: %v", style, err)
			}
			if math.Abs(bare.BoundsMin[1]) > 1e-4 {
				t.Fatalf("bare %s not grounded at y=0: %v", style, bare.BoundsMin)
			}
			if full.Triangles <= bare.Triangles+500 {
				t.Fatalf("style %s expected -tiles=true to add mahjong layout geometry (bare=%d, full=%d)", style, bare.Triangles, full.Triangles)
			}
		})
	}

	// Verify -lit toggle on automatic style enables emissive console & score displays.
	unlitBuilt, _, err := mmhjgBuildScene(mmhjgOptions{
		Style:  "automatic",
		Width:  mmhjgDefaultWidth,
		Depth:  mmhjgDefaultDepth,
		Height: mmhjgDefaultHeight,
		Tiles:  true,
		Lit:    false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("automatic unlit build: %v", err)
	}
	litBuilt, _, err := mmhjgBuildScene(mmhjgOptions{
		Style:  "automatic",
		Width:  mmhjgDefaultWidth,
		Depth:  mmhjgDefaultDepth,
		Height: mmhjgDefaultHeight,
		Tiles:  true,
		Lit:    true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("automatic lit build: %v", err)
	}

	var foundUnlit, foundLit bool
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Name == "led_console_off" &&
			p.Material.Emissive.X == 0 && p.Material.Emissive.Y == 0 && p.Material.Emissive.Z == 0 {
			foundUnlit = true
		}
	}
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Name == "led_console_lit" && p.Material.Emissive.Y > 0.5 {
			foundLit = true
		}
	}
	if !foundUnlit {
		t.Fatalf("automatic unlit expected non-emissive led_console_off material")
	}
	if !foundLit {
		t.Fatalf("automatic lit expected emissive led_console_lit material")
	}
}

func TestMeshMahjongDimensionsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Identical inputs must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "mahjong",
			"-style", "automatic",
			"-width", "1.10",
			"-depth", "1.05",
			"-height", "0.82",
			"-tiles=true",
			"-lit",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh mahjong determinism run exit %d: %s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical inputs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Verify custom dimensions propagate cleanly to bounds.
	outCustom := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "mahjong",
		"-style", "teahouse",
		"-width", "1.20",
		"-depth", "1.10",
		"-height", "0.84",
		"-tiles=false",
		"-json",
		"-o", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("custom dimensions exit %d: %s", code, stderr.String())
	}
	var doc mmhjgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal custom json: %v", err)
	}
	spanX := doc.BoundsMax[0] - doc.BoundsMin[0]
	spanZ := doc.BoundsMax[2] - doc.BoundsMin[2]
	if spanX < 1.15 || spanZ < 1.05 || doc.BoundsMax[1] < 0.82 || math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected custom bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}
}

func TestMeshMahjongUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_out", args: []string{"gen", "mesh", "mahjong"}},
		{name: "bad_style", args: []string{"gen", "mesh", "mahjong", "-o", outPath, "-style", "neon"}},
		{name: "zero_width", args: []string{"gen", "mesh", "mahjong", "-o", outPath, "-width", "0"}},
		{name: "neg_depth", args: []string{"gen", "mesh", "mahjong", "-o", outPath, "-depth", "-0.5"}},
		{name: "zero_height", args: []string{"gen", "mesh", "mahjong", "-o", outPath, "-height", "0"}},
		{name: "positional_arg", args: []string{"gen", "mesh", "mahjong", "-o", outPath, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
