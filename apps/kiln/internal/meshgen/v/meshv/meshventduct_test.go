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

func TestMeshVentDuctAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name       string
		defaultMat string
		minSubmesh int
		minTris    int
	}{
		{name: "rect", defaultMat: "galvanized", minSubmesh: 9, minTris: 600},
		{name: "spiral", defaultMat: "brushed", minSubmesh: 9, minTris: 1200},
		{name: "scifi", defaultMat: "gunmetal", minSubmesh: 10, minTris: 900},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "ventduct",
				"-style", tc.name,
				"-length", "3.6",
				"-width", "0.72",
				"-height", "0.48",
				"-sections", "3",
				"-hangers=true",
				"-open=false",
				"-fan=true",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("meshventduct %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mvntdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Sections != 3 || doc.Material != tc.defaultMat ||
				!doc.Hangers || doc.Open || !doc.Fan || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles < tc.minTris || doc.Submeshes < tc.minSubmesh {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", tc.name, doc.BoundsMin)
			}
			gotLen := doc.BoundsMax[2] - doc.BoundsMin[2]
			if gotLen < 3.4 {
				t.Fatalf("style %s length too short: got %.3f, bounds=%v..%v", tc.name, gotLen, doc.BoundsMin, doc.BoundsMax)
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

			built, _, err := mvntdBuildScene(mvntdOptions{
				Style:    tc.name,
				Length:   3.6,
				Width:    0.72,
				Height:   0.48,
				Sections: 3,
				Hangers:  true,
				Open:     false,
				Fan:      true,
				Lit:      true,
				Material: tc.defaultMat,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mvntdBuildScene(%s): %v", tc.name, err)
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
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %d non-finite uv %v", tc.name, p.MeshID, uv)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d non-unit normal %v (len=%f)", tc.name, p.MeshID, n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshVentDuctOptionsAndPlainOutput(t *testing.T) {
	dir := t.TempDir()

	for _, style := range []string{"rect", "spiral", "scifi"} {
		// Compare 1 section vs 5 sections.
		_, repOne, err := mvntdBuildScene(mvntdOptions{
			Style: style, Length: 3.6, Width: 0.72, Height: 0.48, Sections: 1,
			Hangers: true, Open: false, Fan: true, Lit: true, Material: "galvanized", Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s 1-section build: %v", style, err)
		}
		_, repFive, err := mvntdBuildScene(mvntdOptions{
			Style: style, Length: 3.6, Width: 0.72, Height: 0.48, Sections: 5,
			Hangers: true, Open: false, Fan: true, Lit: true, Material: "galvanized", Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s 5-section build: %v", style, err)
		}
		if repFive.Triangles <= repOne.Triangles {
			t.Fatalf("%s: expected 5-section (%d tris) > 1-section (%d tris)", style, repFive.Triangles, repOne.Triangles)
		}

		// Compare hangers on vs off, and fan on vs off.
		_, repNoHangers, err := mvntdBuildScene(mvntdOptions{
			Style: style, Length: 3.6, Width: 0.72, Height: 0.48, Sections: 3,
			Hangers: false, Open: false, Fan: true, Lit: true, Material: "painted", Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s no-hangers build: %v", style, err)
		}
		_, repWithHangers, err := mvntdBuildScene(mvntdOptions{
			Style: style, Length: 3.6, Width: 0.72, Height: 0.48, Sections: 3,
			Hangers: true, Open: false, Fan: true, Lit: true, Material: "painted", Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s with-hangers build: %v", style, err)
		}
		if repWithHangers.Triangles <= repNoHangers.Triangles {
			t.Fatalf("%s: expected hangers build (%d tris) > no-hangers (%d tris)", style, repWithHangers.Triangles, repNoHangers.Triangles)
		}

		_, repNoFan, err := mvntdBuildScene(mvntdOptions{
			Style: style, Length: 3.6, Width: 0.72, Height: 0.48, Sections: 3,
			Hangers: true, Open: false, Fan: false, Lit: true, Material: "weathered", Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s no-fan build: %v", style, err)
		}
		if repWithHangers.Triangles <= repNoFan.Triangles {
			t.Fatalf("%s: expected fan build (%d tris) > no-fan (%d tris)", style, repWithHangers.Triangles, repNoFan.Triangles)
		}

		// Compare open=true vs open=false (door swings outward in +X, increasing BoundsMax[0] on rect/scifi).
		_, repOpen, err := mvntdBuildScene(mvntdOptions{
			Style: style, Length: 3.6, Width: 0.72, Height: 0.48, Sections: 3,
			Hangers: false, Open: true, Fan: true, Lit: true, Material: "galvanized", Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s open build: %v", style, err)
		}
		if style != "spiral" && repOpen.BoundsMax[0] <= repNoHangers.BoundsMax[0] {
			t.Fatalf("%s: expected open access vent cover to extend +X bounds: open=%.3f closed=%.3f",
				style, repOpen.BoundsMax[0], repNoHangers.BoundsMax[0])
		}

		// Compare lit=true vs lit=false emissive counts.
		builtLit, _, err := mvntdBuildScene(mvntdOptions{
			Style: style, Length: 3.6, Width: 0.72, Height: 0.48, Sections: 3,
			Hangers: true, Open: false, Fan: true, Lit: true, Material: "gunmetal", Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s lit build: %v", style, err)
		}
		builtDark, _, err := mvntdBuildScene(mvntdOptions{
			Style: style, Length: 3.6, Width: 0.72, Height: 0.48, Sections: 3,
			Hangers: true, Open: false, Fan: true, Lit: false, Material: "gunmetal", Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s dark build: %v", style, err)
		}

		litEmissive := 0
		for _, p := range builtLit.Drawables[0].Parts {
			e := p.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				litEmissive++
			}
		}
		darkEmissive := 0
		for _, p := range builtDark.Drawables[0].Parts {
			e := p.Material.Emissive
			if e.X > 0 || e.Y > 0 || e.Z > 0 {
				darkEmissive++
			}
		}
		if litEmissive < 1 || darkEmissive != 0 {
			t.Fatalf("%s: unexpected emissive counts: lit=%d (want >=1), dark=%d (want 0)", style, litEmissive, darkEmissive)
		}
	}

	outPath := filepath.Join(dir, "rect-plain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "ventduct",
		"-style", "rect",
		"-material", "weathered",
		"-open=true",
		"-lit=false",
		"-out", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, outPath) || !strings.Contains(out, "style=rect") ||
		!strings.Contains(out, "material=weathered") || !strings.Contains(out, "open=true") ||
		!strings.Contains(out, "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", out)
	}
}

func TestMeshVentDuctDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "ventduct", "-style", "scifi", "-sections", "3", "-open=true", "-fan=true", "-lit=true", "-seed", "42", "-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed: %s", out, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output for identical flags and seed")
	}
}

func TestMeshVentDuctUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "ventduct"},
		{"gen", "mesh", "ventduct", "extra.glb", "-out", outPath},
		{"gen", "mesh", "ventduct", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "ventduct", "-length", "0", "-out", outPath},
		{"gen", "mesh", "ventduct", "-width", "-0.5", "-out", outPath},
		{"gen", "mesh", "ventduct", "-height", "0", "-out", outPath},
		{"gen", "mesh", "ventduct", "-sections", "0", "-out", outPath},
		{"gen", "mesh", "ventduct", "-sections", "7", "-out", outPath},
		{"gen", "mesh", "ventduct", "-material", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
