package meshpo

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

func TestMeshPontoonBoatAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"leisure", "utility", "fishing"}
	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			opts := mpntbOptions{
				Style:  st,
				Width:  mpntbDefaultWidth,
				Depth:  mpntbDefaultDepth,
				Height: mpntbDefaultHeight,
				Canopy: true,
				Lit:    true,
				Seed:   7,
			}
			built, rep, err := mpntbBuild(opts)
			if err != nil {
				t.Fatalf("mpntbBuild(%s): %v", st, err)
			}
			if rep.Style != st {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, st)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true when Lit=true", st)
			}
			if rep.Submeshes != int(mpntbMatCount) {
				t.Fatalf("%s: expected %d submeshes, got %d (%v)", st, mpntbMatCount, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", st, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded minY=0, got %v", st, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.95 {
				t.Fatalf("%s: expected maxY >= %.2f with canopy, got %v", st, opts.Height*0.95, rep.BoundsMax[1])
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

func TestMeshPontoonBoatCanopyLitAndCustomDimensions(t *testing.T) {
	_, withCanopy, err := mpntbBuild(mpntbOptions{
		Style:  "leisure",
		Width:  2.6,
		Depth:  6.8,
		Height: 2.4,
		Canopy: true,
		Lit:    false,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("with canopy: %v", err)
	}
	if withCanopy.HasEmissive {
		t.Fatalf("expected HasEmissive=false when Lit=false")
	}

	_, noCanopy, err := mpntbBuild(mpntbOptions{
		Style:  "leisure",
		Width:  2.6,
		Depth:  6.8,
		Height: 2.4,
		Canopy: false,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("without canopy: %v", err)
	}
	if !noCanopy.HasEmissive {
		t.Fatalf("expected HasEmissive=true when Lit=true")
	}
	if withCanopy.Triangles <= noCanopy.Triangles {
		t.Fatalf("expected canopy to add triangles (with=%d, without=%d)", withCanopy.Triangles, noCanopy.Triangles)
	}
	if withCanopy.Submeshes != noCanopy.Submeshes+1 {
		t.Fatalf("expected canopy submesh delta of 1 (with=%d, without=%d)", withCanopy.Submeshes, noCanopy.Submeshes)
	}
	if withCanopy.BoundsMax[1] <= noCanopy.BoundsMax[1] {
		t.Fatalf("expected canopy to raise maxY (with=%v, without=%v)", withCanopy.BoundsMax[1], noCanopy.BoundsMax[1])
	}

	// Custom dimensions check.
	_, largeRep, err := mpntbBuild(mpntbOptions{
		Style:  "utility",
		Width:  3.6,
		Depth:  9.2,
		Height: 3.1,
		Canopy: true,
		Lit:    false,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("large build: %v", err)
	}
	if math.Abs(largeRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("large build not grounded: minY=%v", largeRep.BoundsMin[1])
	}
	spanX := largeRep.BoundsMax[0] - largeRep.BoundsMin[0]
	spanZ := largeRep.BoundsMax[2] - largeRep.BoundsMin[2]
	if spanX < 3.4 || spanZ < 8.8 || largeRep.BoundsMax[1] < 3.0 {
		t.Fatalf("custom dimensions not reflected in bounds: spanX=%.2f spanZ=%.2f maxY=%.2f", spanX, spanZ, largeRep.BoundsMax[1])
	}
}

func TestMeshPontoonBoatDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mpntbOptions{
		Style:  "fishing",
		Width:  2.7,
		Depth:  7.0,
		Height: 2.5,
		Canopy: true,
		Lit:    true,
		Seed:   42,
	}
	if _, err := mpntbWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mpntbWriteGLB(outB, opts); err != nil {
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

func TestMeshPontoonBoatCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	for _, st := range []string{"leisure", "utility", "fishing"} {
		t.Run(st, func(t *testing.T) {
			outPath := filepath.Join(dir, st+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "pontoonboat",
				"-o", outPath,
				"-style", st,
				"-width", "2.8",
				"-depth", "7.2",
				"-height", "2.6",
				"-canopy=true",
				"-lit=true",
				"-seed", "9",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK          bool       `json:"ok"`
				Command     string     `json:"command"`
				Output      string     `json:"output"`
				Style       string     `json:"style"`
				Width       float64    `json:"width"`
				Depth       float64    `json:"depth"`
				Height      float64    `json:"height"`
				Canopy      bool       `json:"canopy"`
				Lit         bool       `json:"lit"`
				Seed        int64      `json:"seed"`
				HasEmissive bool       `json:"hasEmissive"`
				Vertices    int        `json:"vertices"`
				Triangles   int        `json:"triangles"`
				Submeshes   int        `json:"submeshes"`
				Materials   []string   `json:"materials"`
				BoundsMin   [3]float64 `json:"boundsMin"`
				BoundsMax   [3]float64 `json:"boundsMax"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != st {
				t.Fatalf("unexpected json doc: %+v", doc)
			}
			if doc.Width != 2.8 || doc.Depth != 7.2 || doc.Height != 2.6 || !doc.Canopy || !doc.Lit || doc.Seed != 9 {
				t.Fatalf("unexpected params: %+v", doc)
			}
			if !doc.HasEmissive || doc.Submeshes != int(mpntbMatCount) || doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected counts: %+v", doc)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != int(mpntbMatCount) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), mpntbMatCount)
			}
		})
	}

	// Plain text output check.
	txtOut := filepath.Join(dir, "text.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "pontoonboat", "-o", txtOut, "-style", "utility", "-canopy=false", "-lit=true"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "utility pontoon boat") || !strings.Contains(stdout.String(), "canopy=false") || !strings.Contains(stdout.String(), "lit=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshPontoonBoatCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_o", []string{"gen", "mesh", "pontoonboat"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "pontoonboat", "-o", outPath, "extra"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "pontoonboat", "-o", outPath, "-style", "yacht"}, ExitUsage},
		{"bad_width", []string{"gen", "mesh", "pontoonboat", "-o", outPath, "-width", "0"}, ExitUsage},
		{"neg_depth", []string{"gen", "mesh", "pontoonboat", "-o", outPath, "-depth", "-2"}, ExitUsage},
		{"bad_height", []string{"gen", "mesh", "pontoonboat", "-o", outPath, "-height", "0"}, ExitUsage},
		{"nan_width", []string{"gen", "mesh", "pontoonboat", "-o", outPath, "-width", "NaN"}, ExitUsage},
		{"inf_depth", []string{"gen", "mesh", "pontoonboat", "-o", outPath, "-depth", "+Inf"}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, code, tc.wantCode, stderr.String())
			}
		})
	}
}
