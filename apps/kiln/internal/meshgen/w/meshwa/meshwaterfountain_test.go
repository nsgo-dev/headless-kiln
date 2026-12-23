package meshwa

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshWaterFountainAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name     string
		wantMats []string
		minTris  int
	}{
		{
			name:     "park",
			wantMats: []string{"cast_iron_green", "chrome_polished", "steel_hardware", "water_clear"},
			minTris:  800,
		},
		{
			name:     "wall",
			wantMats: []string{"stainless_brushed", "stainless_dark", "chrome_polished", "sensor_glass", "water_clear"},
			minTris:  600,
		},
		{
			name:     "tsukubai",
			wantMats: []string{"granite_carved", "river_pebble", "bamboo_natural", "twine_dark", "moss_stone", "water_clear"},
			minTris:  1000,
		},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "waterfountain",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh waterfountain %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwfnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Water || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Triangles < tc.minTris || doc.Vertices == 0 || !doc.HasUVs || !doc.HasTangents {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d uvs=%t tans=%t",
					tc.name, doc.Vertices, doc.Triangles, doc.HasUVs, doc.HasTangents)
			}
			if !slices.Equal(doc.Materials, tc.wantMats) {
				t.Fatalf("%s materials = %v, want %v", tc.name, doc.Materials, tc.wantMats)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: bounds=%+v", tc.name, doc.Bounds)
			}
			if doc.Width <= 0.3 || doc.Depth <= 0.3 || doc.Height <= 0.5 {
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
			if len(g.Materials) != len(tc.wantMats) {
				t.Fatalf("%s glTF material count %d != %d", tc.name, len(g.Materials), len(tc.wantMats))
			}

			built, _, err := mwfnBuildScene(mwfnOptions{
				Style:   tc.name,
				Scale:   1.0,
				Water:   true,
				DogBowl: true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mwfnBuildScene %s: %v", tc.name, err)
			}
			mwfnAssertBuiltValid(t, tc.name, built)
		})
	}
}

func mwfnAssertBuiltValid(t *testing.T, label string, built *scenemodel.Built) {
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
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("%s part %s non-unit normal %v (len=%v)", label, part.Material.Name, n, nLen)
				}
			}
		}
	}
}

func TestMeshWaterFountainGeometryIntegrity(t *testing.T) {
	for _, style := range []string{"park", "wall", "tsukubai"} {
		built, _, err := mwfnBuildScene(mwfnOptions{
			Style:   style,
			Width:   1.2,
			Depth:   0.85,
			Height:  1.15,
			Scale:   1.0,
			Water:   true,
			DogBowl: true,
			Seed:    7,
		})
		if err != nil {
			t.Fatalf("mwfnBuildScene %s: %v", style, err)
		}
		mwfnAssertBuiltValid(t, style+"-scaled", built)
	}
}

func TestMeshWaterFountainFlagsAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Compare park with water+dogbowl vs without water and without dogbowl.
	_, fullRep, err := mwfnBuildScene(mwfnOptions{Style: "park", Scale: 1.0, Water: true, DogBowl: true, Seed: 1})
	if err != nil {
		t.Fatalf("full park: %v", err)
	}
	_, bareRep, err := mwfnBuildScene(mwfnOptions{Style: "park", Scale: 1.0, Water: false, DogBowl: false, Seed: 1})
	if err != nil {
		t.Fatalf("bare park: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare park tris (%d) < full park tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}
	if slices.Contains(bareRep.Materials, "water_clear") {
		t.Fatalf("water_clear should be omitted when -water=false: %v", bareRep.Materials)
	}
	if bareRep.Depth >= fullRep.Depth {
		t.Fatalf("expected park depth without dogbowl (%.3f) < with dogbowl (%.3f)", bareRep.Depth, fullRep.Depth)
	}

	// Explicit width/depth/height overrides + plain text stdout.
	outPath := filepath.Join(dir, "custom_wall.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "waterfountain",
		"-style", "wall",
		"-width", "1.4",
		"-depth", "0.6",
		"-height", "1.5",
		"-water=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom wall exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=wall") || !strings.Contains(outText, "water=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}

	_, dimRep, err := mwfnBuildScene(mwfnOptions{
		Style:  "wall",
		Width:  1.4,
		Depth:  0.6,
		Height: 1.5,
		Scale:  1.0,
		Water:  false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("dim wall: %v", err)
	}
	if math.Abs(dimRep.Width-1.4) > 1e-3 || math.Abs(dimRep.Depth-0.6) > 1e-3 || math.Abs(dimRep.Height-1.5) > 1e-3 {
		t.Fatalf("expected 1.4x0.6x1.5, got %.4fx%.4fx%.4f", dimRep.Width, dimRep.Depth, dimRep.Height)
	}
	if math.Abs(dimRep.Bounds.Min[1]) > 1e-5 {
		t.Fatalf("custom wall not grounded: %+v", dimRep.Bounds)
	}
}

func TestMeshWaterFountainDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	outC := filepath.Join(dir, "det_c.glb")

	for _, tc := range []struct {
		out  string
		seed string
	}{
		{outA, "123"},
		{outB, "123"},
		{outC, "456"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "waterfountain",
			"-style", "tsukubai",
			"-scale", "1.1",
			"-seed", tc.seed,
			"-o", tc.out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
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
		t.Fatalf("expected identical GLB bytes for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected distinct GLB bytes for different seeds on tsukubai")
	}
}

func TestMeshWaterFountainCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "waterfountain"},
		{"gen", "mesh", "waterfountain", "extra.glb", "-o", outPath},
		{"gen", "mesh", "waterfountain", "-style", "roman", "-o", outPath},
		{"gen", "mesh", "waterfountain", "-width", "0.05", "-o", outPath},
		{"gen", "mesh", "waterfountain", "-depth", "9.0", "-o", outPath},
		{"gen", "mesh", "waterfountain", "-height", "5.0", "-o", outPath},
		{"gen", "mesh", "waterfountain", "-scale", "10.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json error envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "waterfountain", "-style", "invalid", "-json", "-o", outPath}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json error exit %d, want ExitUsage", code)
	}
	var res clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json error: %v\n%s", err, stdout.String())
	}
	if res.OK || res.Command != "gen" || res.Error == "" {
		t.Fatalf("unexpected json error envelope: %+v", res)
	}
}
