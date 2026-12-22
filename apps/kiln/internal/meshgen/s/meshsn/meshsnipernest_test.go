package meshsn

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

func TestMeshSniperNestStylesAndValidity(t *testing.T) {
	cases := []struct {
		style          string
		width          float64
		depth          float64
		height         float64
		wantMaterial   string
		wantMinSubmesh int
	}{
		{"urban", 2.8, 3.2, 1.85, "urban", 10},
		{"forest", 2.6, 2.8, 3.6, "woodland", 10},
		{"desert", 3.0, 3.4, 1.75, "arid", 10},
	}

	for _, tc := range cases {
		t.Run(tc.style, func(t *testing.T) {
			opts := msnpnOptions{
				Style:   tc.style,
				Width:   tc.width,
				Depth:   tc.depth,
				Height:  tc.height,
				CamoNet: true,
				Props:   true,
				Seed:    42,
			}
			built, rep, err := msnpnBuild(opts)
			if err != nil {
				t.Fatalf("msnpnBuild(%s) failed: %v", tc.style, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Material != tc.wantMaterial {
				t.Fatalf("material = %q, want %q", rep.Material, tc.wantMaterial)
			}
			if !rep.CamoNet || !rep.Props {
				t.Fatalf("expected camoNet=true props=true, got camoNet=%t props=%t", rep.CamoNet, rep.Props)
			}
			if rep.Submeshes < tc.wantMinSubmesh {
				t.Fatalf("submeshes = %d, want >= %d (materials=%v)", rep.Submeshes, tc.wantMinSubmesh, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("sniper nest not grounded at y=0: BoundsMin=%v", rep.BoundsMin)
			}

			gotW := rep.BoundsMax[0] - rep.BoundsMin[0]
			gotH := rep.BoundsMax[1] - rep.BoundsMin[1]
			gotD := rep.BoundsMax[2] - rep.BoundsMin[2]
			if math.Abs(gotW-tc.width) > 1e-2 || math.Abs(gotH-tc.height) > 1e-2 || math.Abs(gotD-tc.depth) > 1e-2 {
				t.Fatalf("bounds size = (%.3f, %.3f, %.3f), want (%.3f, %.3f, %.3f)", gotW, gotH, gotD, tc.width, tc.height, tc.depth)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !msnpnIsFinite(float64(p.X)) || !msnpnIsFinite(float64(p.Y)) || !msnpnIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !msnpnIsFinite(float64(uv.X)) || !msnpnIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite uv %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}
			}
		})
	}
}

func TestMeshSniperNestCamoNetAndPropsVariations(t *testing.T) {
	for _, style := range []string{"urban", "forest", "desert"} {
		t.Run(style, func(t *testing.T) {
			_, repFull, err := msnpnBuild(msnpnOptions{Style: style, CamoNet: true, Props: true, Seed: 7})
			if err != nil {
				t.Fatalf("full build failed: %v", err)
			}
			_, repNoNet, err := msnpnBuild(msnpnOptions{Style: style, CamoNet: false, Props: true, Seed: 7})
			if err != nil {
				t.Fatalf("no-camo-net build failed: %v", err)
			}
			_, repNoProps, err := msnpnBuild(msnpnOptions{Style: style, CamoNet: true, Props: false, Seed: 7})
			if err != nil {
				t.Fatalf("no-props build failed: %v", err)
			}
			if repFull.Triangles <= repNoNet.Triangles {
				t.Fatalf("expected camoNet=true (%d tris) > camoNet=false (%d tris)", repFull.Triangles, repNoNet.Triangles)
			}
			if repFull.Triangles <= repNoProps.Triangles {
				t.Fatalf("expected props=true (%d tris) > props=false (%d tris)", repFull.Triangles, repNoProps.Triangles)
			}
			if repNoNet.Submeshes >= repFull.Submeshes {
				t.Fatalf("expected camoNet=false submeshes (%d) < full (%d)", repNoNet.Submeshes, repFull.Submeshes)
			}
			if repNoProps.Submeshes >= repFull.Submeshes {
				t.Fatalf("expected props=false submeshes (%d) < full (%d)", repNoProps.Submeshes, repFull.Submeshes)
			}
		})
	}
}

func TestMeshSniperNestMaterialPresets(t *testing.T) {
	presets := []string{"urban", "woodland", "arid", "winter", "night"}
	seenParapet := map[[3]float32]string{}
	for _, preset := range presets {
		built, rep, err := msnpnBuild(msnpnOptions{
			Style:    "urban",
			Material: preset,
			CamoNet:  true,
			Props:    true,
			Seed:     3,
		})
		if err != nil {
			t.Fatalf("preset %s failed: %v", preset, err)
		}
		if rep.Material != preset {
			t.Fatalf("rep.Material = %q, want %q", rep.Material, preset)
		}
		c := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]float32{c.X, c.Y, c.Z}
		if prev, exists := seenParapet[key]; exists {
			t.Fatalf("preset %s shares parapet color %v with %s", preset, key, prev)
		}
		seenParapet[key] = preset
	}
}

func TestMeshSniperNestDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	argsFor := func(out string) []string {
		return []string{
			"gen", "mesh", "snipernest",
			"-style", "desert",
			"-width", "3.2",
			"-depth", "3.6",
			"-height", "1.9",
			"-material", "arid",
			"-camo-net=true",
			"-props=true",
			"-seed", "99",
			"-out", out,
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run(argsFor(outA), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("first run failed: exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run(argsFor(outB), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("second run failed: exit=%d stderr=%s", code, stderr.String())
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB output is not byte-for-byte deterministic (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshSniperNestCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outUrban := filepath.Join(dir, "urban.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "snipernest",
		"-style", "urban",
		"-width", "2.8",
		"-depth", "3.2",
		"-height", "1.85",
		"-material", "winter",
		"-camo-net=true",
		"-props=true",
		"-seed", "11",
		"-json",
		"-out", outUrban,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsnipernest urban exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msnpnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outUrban ||
		doc.Style != "urban" || doc.Material != "winter" || !doc.CamoNet || !doc.Props ||
		doc.Submeshes < 10 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outUrban)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for forest elevated blind.
	outForest := filepath.Join(dir, "forest.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "snipernest",
		"-style", "forest",
		"-camo-net=false",
		"-props=true",
		"-out", outForest,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsnipernest forest exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outForest) ||
		!strings.Contains(stdout.String(), "style=forest") ||
		!strings.Contains(stdout.String(), "material=woodland") ||
		!strings.Contains(stdout.String(), "camoNet=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Desert rock-blind run.
	outDesert := filepath.Join(dir, "desert.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "snipernest",
		"-style", "desert",
		"-out", outDesert,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsnipernest desert exit %d, stderr=%s", code, stderr.String())
	}
	desertBytes, err := os.ReadFile(outDesert)
	if err != nil {
		t.Fatalf("read desert.glb: %v", err)
	}
	if _, err := gltf.Load(desertBytes, nil); err != nil {
		t.Fatalf("gltf.Load desert failed: %v", err)
	}
}

func TestMeshSniperNestCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "snipernest"},
		{"gen", "mesh", "snipernest", "extra.glb", "-out", outPath},
		{"gen", "mesh", "snipernest", "-style", "jungle", "-out", outPath},
		{"gen", "mesh", "snipernest", "-material", "neon", "-out", outPath},
		{"gen", "mesh", "snipernest", "-width", "0.5", "-out", outPath},
		{"gen", "mesh", "snipernest", "-width", "12.0", "-out", outPath},
		{"gen", "mesh", "snipernest", "-depth", "1.0", "-out", outPath},
		{"gen", "mesh", "snipernest", "-depth", "15.0", "-out", outPath},
		{"gen", "mesh", "snipernest", "-height", "0.4", "-out", outPath},
		{"gen", "mesh", "snipernest", "-height", "12.0", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
