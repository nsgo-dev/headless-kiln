package meshi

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

func TestMeshIcebreakerAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"research", "nuclear", "cutter"}
	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			opts := micbkOptions{
				Style:   st,
				Width:   micbkDefaultWidth,
				Depth:   micbkDefaultDepth,
				Height:  micbkDefaultHeight,
				Helipad: true,
				Lit:     true,
				Seed:    7,
			}
			built, rep, err := micbkBuild(opts)
			if err != nil {
				t.Fatalf("micbkBuild(%s): %v", st, err)
			}
			if rep.Style != st {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, st)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when lit", st)
			}
			if rep.Submeshes != int(micbkMatCount) {
				t.Fatalf("%s: expected %d submeshes with helipad, got %d (%v)", st, micbkMatCount, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", st, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded minY=0, got %v", st, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.90 {
				t.Fatalf("%s: expected maxY >= %.2f, got %v", st, opts.Height*0.90, rep.BoundsMax[1])
			}
			spanZ := rep.BoundsMax[2] - rep.BoundsMin[2]
			if spanZ < opts.Depth*0.95 {
				t.Fatalf("%s: expected length span >= %.2f, got %.2f", st, opts.Depth*0.95, spanZ)
			}

			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s: empty mesh", st, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("%s part %s: attribute length mismatch", st, part.Material.Name)
					}
					if len(m.Indices)%3 != 0 {
						t.Fatalf("%s part %s: indices not multiple of 3", st, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d", st, part.Material.Name, i)
						}
					}
					for i, uv := range m.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s: non-finite UV at %d", st, part.Material.Name, i)
						}
					}
					for i, n := range m.Normals {
						l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d (len=%v)", st, part.Material.Name, i, l)
						}
					}
					nVerts := uint32(len(m.Positions))
					for i, idx := range m.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s: out-of-range index %d at %d (verts=%d)", st, part.Material.Name, idx, i, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshIcebreakerTogglesAndDimensions(t *testing.T) {
	// Helipad toggle changes materials and geometry.
	_, withPad, err := micbkBuild(micbkOptions{
		Style:   "research",
		Width:   20,
		Depth:   96,
		Height:  32,
		Helipad: true,
		Lit:     true,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("build with helipad: %v", err)
	}
	_, noPad, err := micbkBuild(micbkOptions{
		Style:   "research",
		Width:   20,
		Depth:   96,
		Height:  32,
		Helipad: false,
		Lit:     true,
		Seed:    3,
	})
	if err != nil {
		t.Fatalf("build without helipad: %v", err)
	}
	if !slices.Contains(withPad.Materials, "helipad_surface") {
		t.Fatalf("expected helipad_surface material when helipad=true, got %v", withPad.Materials)
	}
	if slices.Contains(noPad.Materials, "helipad_surface") {
		t.Fatalf("did not expect helipad_surface material when helipad=false, got %v", noPad.Materials)
	}
	if withPad.Triangles == noPad.Triangles {
		t.Fatalf("expected different triangle counts when toggling helipad (%d vs %d)", withPad.Triangles, noPad.Triangles)
	}

	// Lit toggle controls emissive materials.
	_, unlit, err := micbkBuild(micbkOptions{
		Style:   "nuclear",
		Width:   26,
		Depth:   120,
		Height:  38,
		Helipad: true,
		Lit:     false,
		Seed:    5,
	})
	if err != nil {
		t.Fatalf("build unlit: %v", err)
	}
	if unlit.HasEmissive {
		t.Fatalf("expected HasEmissive=false when lit=false")
	}
	if math.Abs(unlit.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded custom-size hull, got minY=%v", unlit.BoundsMin[1])
	}
	if gotW := unlit.BoundsMax[0] - unlit.BoundsMin[0]; gotW < 24.0 || gotW > 30.0 {
		t.Fatalf("unexpected custom width span: got %.2f for width=26", gotW)
	}
	if gotL := unlit.BoundsMax[2] - unlit.BoundsMin[2]; gotL < 115.0 || gotL > 130.0 {
		t.Fatalf("unexpected custom depth span: got %.2f for depth=120", gotL)
	}
}

func TestMeshIcebreakerDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := micbkOptions{
		Style:   "cutter",
		Width:   18,
		Depth:   84,
		Height:  28,
		Helipad: true,
		Lit:     true,
		Seed:    42,
	}
	if _, err := micbkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := micbkWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic byte-identical GLB output for identical seed")
	}
}

func TestMeshIcebreakerCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	for _, st := range []string{"research", "nuclear", "cutter"} {
		t.Run(st, func(t *testing.T) {
			outPath := filepath.Join(dir, st+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "icebreaker",
				"-o", outPath,
				"-style", st,
				"-width", "22",
				"-depth", "104",
				"-height", "34",
				"-helipad=true",
				"-lit=true",
				"-seed", "9",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc micbkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != st {
				t.Fatalf("unexpected json doc: %+v", doc)
			}
			if doc.Width != 22 || doc.Depth != 104 || doc.Height != 34 || !doc.Helipad || !doc.Lit || doc.Seed != 9 {
				t.Fatalf("unexpected params: %+v", doc)
			}
			if !doc.HasEmissive || doc.Submeshes != int(micbkMatCount) || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected counts: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != int(micbkMatCount) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), micbkMatCount)
			}
		})
	}

	// Plain text output check with toggles disabled.
	txtOut := filepath.Join(dir, "text.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "icebreaker", "-o", txtOut, "-style", "nuclear", "-helipad=false", "-lit=false"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "nuclear icebreaker") ||
		!strings.Contains(stdout.String(), "helipad=false") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshIcebreakerCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_o", []string{"gen", "mesh", "icebreaker"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "icebreaker", "-o", outPath, "extra"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "icebreaker", "-o", outPath, "-style", "submarine"}, ExitUsage},
		{"bad_width_zero", []string{"gen", "mesh", "icebreaker", "-o", outPath, "-width", "0"}, ExitUsage},
		{"bad_width_neg", []string{"gen", "mesh", "icebreaker", "-o", outPath, "-width", "-5"}, ExitUsage},
		{"bad_depth_zero", []string{"gen", "mesh", "icebreaker", "-o", outPath, "-depth", "0"}, ExitUsage},
		{"bad_height_neg", []string{"gen", "mesh", "icebreaker", "-o", outPath, "-height", "-10"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("args %v: got exit %d, want %d; stderr=%s", tc.args, code, tc.wantCode, stderr.String())
			}
		})
	}
}
