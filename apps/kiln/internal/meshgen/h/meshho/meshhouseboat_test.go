package meshho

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

func TestMeshHouseboatAllStylesJSON(t *testing.T) {
	styles := []struct {
		name    string
		minMats int
	}{
		{"canal", 8},
		{"bayou", 8},
		{"modern", 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "houseboat",
				"-o", outPath,
				"-style", tc.name,
				"-width", "4.8",
				"-depth", "12.5",
				"-height", "4.0",
				"-lit=true",
				"-seed", "42",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("Run exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}

			var doc struct {
				OK        bool       `json:"ok"`
				Command   string     `json:"command"`
				Output    string     `json:"output"`
				Style     string     `json:"style"`
				Width     float64    `json:"width"`
				Depth     float64    `json:"depth"`
				Height    float64    `json:"height"`
				Lit       bool       `json:"lit"`
				Seed      int64      `json:"seed"`
				Materials int        `json:"materials"`
				Vertices  int        `json:"vertices"`
				Triangles int        `json:"triangles"`
				Submeshes int        `json:"submeshes"`
				MinY      float64    `json:"minY"`
				MaxY      float64    `json:"maxY"`
				BoundsMin [3]float64 `json:"boundsMin"`
				BoundsMax [3]float64 `json:"boundsMax"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Lit {
				t.Fatalf("style=%q lit=%t, want %q/true", doc.Style, doc.Lit, tc.name)
			}
			if doc.Materials < tc.minMats || doc.Submeshes != doc.Materials {
				t.Fatalf("materials=%d submeshes=%d, want >= %d", doc.Materials, doc.Submeshes, tc.minMats)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh: %+v", doc)
			}
			if math.Abs(doc.MinY) > 1e-4 || math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded on y=0, got minY=%v boundsMin=%v", doc.MinY, doc.BoundsMin)
			}
			if doc.MaxY < 3.2 {
				t.Fatalf("expected houseboat height >= 3.2m, got maxY=%v", doc.MaxY)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Materials) != doc.Materials {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshHouseboatGeometryValidity(t *testing.T) {
	styles := []string{"canal", "bayou", "modern"}
	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			built, rep, err := mhsbtBuildModel(mhsbtOptions{
				Style:  st,
				Width:  4.6,
				Depth:  12.0,
				Height: 3.8,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mhsbtBuildModel(%s): %v", st, err)
			}
			if math.Abs(rep.MinY) > 1e-5 {
				t.Fatalf("minY = %v, want 0", rep.MinY)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %s attribute length mismatch: pos=%d norm=%d uv=%d",
							p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s non-finite vertex %v", p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s non-finite uv %v", p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %s index %d out of range [0, %d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshHouseboatLitToggleAndCustomDimensions(t *testing.T) {
	mhsbtCheckEmissive := func(t *testing.T, style string, lit bool) bool {
		t.Helper()
		built, _, err := mhsbtBuildModel(mhsbtOptions{
			Style:  style,
			Width:  6.2,
			Depth:  16.0,
			Height: 5.2,
			Lit:    lit,
			Seed:   11,
		})
		if err != nil {
			t.Fatalf("mhsbtBuildModel(%s, lit=%t): %v", style, lit, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				e := p.Material.Emissive
				if e.X > 0.01 || e.Y > 0.01 || e.Z > 0.01 {
					return true
				}
			}
		}
		return false
	}

	for _, st := range []string{"canal", "bayou", "modern"} {
		if !mhsbtCheckEmissive(t, st, true) {
			t.Fatalf("style %s with -lit=true expected emissive material", st)
		}
		if mhsbtCheckEmissive(t, st, false) {
			t.Fatalf("style %s with -lit=false expected no emissive material", st)
		}
	}

	_, repSmall, err := mhsbtBuildModel(mhsbtOptions{
		Style:  "modern",
		Width:  3.0,
		Depth:  7.0,
		Height: 2.8,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("small modern: %v", err)
	}
	_, repLarge, err := mhsbtBuildModel(mhsbtOptions{
		Style:  "modern",
		Width:  8.0,
		Depth:  20.0,
		Height: 6.0,
		Lit:    true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("large modern: %v", err)
	}
	if repLarge.MaxY <= repSmall.MaxY+1.5 {
		t.Fatalf("expected taller large houseboat: small=%v large=%v", repSmall.MaxY, repLarge.MaxY)
	}
	smallSpanZ := repSmall.BoundsMax[2] - repSmall.BoundsMin[2]
	largeSpanZ := repLarge.BoundsMax[2] - repLarge.BoundsMin[2]
	if largeSpanZ <= smallSpanZ+8.0 {
		t.Fatalf("expected longer large houseboat: smallZ=%v largeZ=%v", smallSpanZ, largeSpanZ)
	}
}

func TestMeshHouseboatDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outSeed := filepath.Join(dir, "seed.glb")

	opts := mhsbtOptions{
		Style:  "canal",
		Width:  4.6,
		Depth:  12.0,
		Height: 3.8,
		Lit:    true,
		Seed:   123,
	}
	repA, err := mhsbtWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mhsbtWriteGLB(outB, opts)
	if err != nil {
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
	if !bytes.Equal(bytesA, bytesB) || repA.Triangles != repB.Triangles {
		t.Fatalf("expected deterministic byte-identical GLB for same seed")
	}

	optsSeed := opts
	optsSeed.Seed = 999
	if _, err := mhsbtWriteGLB(outSeed, optsSeed); err != nil {
		t.Fatalf("write seed: %v", err)
	}
	bytesSeed, err := os.ReadFile(outSeed)
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed) {
		t.Fatalf("expected different seed to change geometry")
	}
}

func TestMeshHouseboatUsageErrorsAndPlainText(t *testing.T) {
	dir := t.TempDir()
	goodOut := filepath.Join(dir, "plain.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "houseboat", "-o", goodOut, "-style", "bayou", "-lit=false"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("plain run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=bayou") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	badCases := [][]string{
		{"gen", "mesh", "houseboat"},
		{"gen", "mesh", "houseboat", "-o", goodOut, "extra"},
		{"gen", "mesh", "houseboat", "-o", goodOut, "-style", "invalid"},
		{"gen", "mesh", "houseboat", "-o", goodOut, "-width", "1.0"},
		{"gen", "mesh", "houseboat", "-o", goodOut, "-width", "25"},
		{"gen", "mesh", "houseboat", "-o", goodOut, "-depth", "2.0"},
		{"gen", "mesh", "houseboat", "-o", goodOut, "-depth", "50"},
		{"gen", "mesh", "houseboat", "-o", goodOut, "-height", "1.0"},
		{"gen", "mesh", "houseboat", "-o", goodOut, "-height", "15"},
	}
	for _, args := range badCases {
		stdout.Reset()
		stderr.Reset()
		if got := Run(args, nil, &stdout, &stderr); got != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d)", args, got, ExitUsage)
		}
	}
}
