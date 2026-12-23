package meshk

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
)

func TestMeshKitchenIslandAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		wantMinMats  int
		wantRequired string
		wantMinH     float64
	}{
		{"modern", 7, "ki_marble_white", 1.10},
		{"farmhouse", 7, "ki_butcherblock_oak", 1.10},
		{"chef", 5, "ki_copper_cookware", 1.70},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "kitchenisland",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh kitchenisland %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mktsiResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Props || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.wantMinMats || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if !slices.Contains(doc.Materials, tc.wantRequired) {
				t.Fatalf("%s missing required material %q in %v", tc.name, tc.wantRequired, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.wantMinH {
				t.Fatalf("%s height too small: got %.3f, want >= %.3f", tc.name, doc.BoundsMax[1], tc.wantMinH)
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
		})
	}
}

func TestMeshKitchenIslandGeometryAttributes(t *testing.T) {
	for _, style := range []string{"modern", "farmhouse", "chef"} {
		for _, props := range []bool{false, true} {
			built, rep, err := mktsiBuildScene(mktsiOptions{
				Style:  style,
				Width:  2.4,
				Depth:  1.1,
				Height: 0.94,
				Props:  props,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("build %s props=%t: %v", style, props, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s props=%t not grounded: minY=%v", style, props, rep.BoundsMin[1])
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", style, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", style, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", style, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s non-finite vertex %v", style, part.Material.Name, v)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s non-finite UV %v", style, part.Material.Name, uv)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
				}
			}
		}
	}
}

func TestMeshKitchenIslandPropsAndDimensions(t *testing.T) {
	for _, style := range []string{"modern", "farmhouse", "chef"} {
		_, bareRep, err := mktsiBuildScene(mktsiOptions{
			Style: style, Width: 2.2, Depth: 1.0, Height: 0.92, Props: false, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s bare build: %v", style, err)
		}
		_, propsRep, err := mktsiBuildScene(mktsiOptions{
			Style: style, Width: 2.2, Depth: 1.0, Height: 0.92, Props: true, Seed: 3,
		})
		if err != nil {
			t.Fatalf("%s props build: %v", style, err)
		}
		if propsRep.Triangles <= bareRep.Triangles {
			t.Fatalf("%s expected props tris (%d) > bare tris (%d)", style, propsRep.Triangles, bareRep.Triangles)
		}
		if propsRep.Submeshes <= bareRep.Submeshes {
			t.Fatalf("%s expected props submeshes (%d) > bare submeshes (%d)", style, propsRep.Submeshes, bareRep.Submeshes)
		}
	}

	// Custom dimensions expand bounds and stay grounded at y = 0.
	_, wideRep, err := mktsiBuildScene(mktsiOptions{
		Style: "modern", Width: 3.4, Depth: 1.35, Height: 1.05, Props: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("wide build: %v", err)
	}
	spanX := wideRep.BoundsMax[0] - wideRep.BoundsMin[0]
	spanZ := wideRep.BoundsMax[2] - wideRep.BoundsMin[2]
	if math.Abs(spanX-3.4) > 0.05 {
		t.Fatalf("expected wide island X span ~3.4, got %.3f", spanX)
	}
	if spanZ < 1.30 {
		t.Fatalf("expected wide island Z span >= 1.30, got %.3f", spanZ)
	}
	if math.Abs(wideRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("wide island not grounded: minY=%v", wideRep.BoundsMin[1])
	}

	// Verify plain text CLI output with -props=false.
	dir := t.TempDir()
	outPath := filepath.Join(dir, "plain.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "kitchenisland",
		"-style", "farmhouse",
		"-width", "2.6",
		"-depth", "1.1",
		"-height", "0.95",
		"-props=false",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=farmhouse") || !strings.Contains(outText, "props=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshKitchenIslandDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "kitchenisland",
			"-style", "chef",
			"-width", "2.6",
			"-depth", "1.1",
			"-height", "0.92",
			"-props=true",
			"-seed", "12345",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("determinism run failed: exit=%d stderr=%s", code, stderr.String())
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
		t.Fatalf("expected byte-identical deterministic GLB outputs (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshKitchenIslandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name    string
		args    []string
		wantSub string
	}{
		{"missing_out", []string{"gen", "mesh", "kitchenisland"}, "-o"},
		{"positional_arg", []string{"gen", "mesh", "kitchenisland", "extra.glb", "-o", outPath}, "positional"},
		{"bad_style", []string{"gen", "mesh", "kitchenisland", "-style", "victorian", "-o", outPath}, "-style"},
		{"width_too_small", []string{"gen", "mesh", "kitchenisland", "-width", "0.5", "-o", outPath}, "-width"},
		{"width_too_large", []string{"gen", "mesh", "kitchenisland", "-width", "9.0", "-o", outPath}, "-width"},
		{"depth_too_small", []string{"gen", "mesh", "kitchenisland", "-depth", "0.2", "-o", outPath}, "-depth"},
		{"depth_too_large", []string{"gen", "mesh", "kitchenisland", "-depth", "5.0", "-o", outPath}, "-depth"},
		{"height_too_small", []string{"gen", "mesh", "kitchenisland", "-height", "0.3", "-o", outPath}, "-height"},
		{"height_too_large", []string{"gen", "mesh", "kitchenisland", "-height", "2.5", "-o", outPath}, "-height"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.wantSub) {
				t.Fatalf("%s: expected stderr to mention %q, got %q", tc.name, tc.wantSub, stderr.String())
			}
		})
	}
}
