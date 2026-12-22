package meshn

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

func TestMeshNetShedAllStylesJSON(t *testing.T) {
	styles := []struct {
		name      string
		minMats   int
		minHeight float64
	}{
		{"english", 10, 5.5},
		{"shack", 10, 3.5},
		{"stilt", 9, 4.5},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "netshed",
				"-o", outPath,
				"-style", tc.name,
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
				Nets      bool       `json:"nets"`
				Props     bool       `json:"props"`
				Lamp      bool       `json:"lamp"`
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
			if doc.Style != tc.name {
				t.Fatalf("style=%q, want %q", doc.Style, tc.name)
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
			if doc.MaxY < tc.minHeight {
				t.Fatalf("expected height >= %.2fm, got maxY=%v", tc.minHeight, doc.MaxY)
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

func TestMeshNetShedMeshValidity(t *testing.T) {
	for _, style := range []string{"english", "shack", "stilt"} {
		t.Run(style, func(t *testing.T) {
			built, rep, err := mnshBuildModel(mnshOptions{
				Style: style,
				Nets:  true,
				Props: true,
				Lamp:  true,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("mnshBuildModel(%s): %v", style, err)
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
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
							math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s non-finite uv %v", p.Material.Name, uv)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X)*float64(n.X) + float64(n.Y)*float64(n.Y) + float64(n.Z)*float64(n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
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

func TestMeshNetShedDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outTall := filepath.Join(dir, "tall.glb")
	outBare := filepath.Join(dir, "bare.glb")

	opts := mnshOptions{
		Style: "english",
		Nets:  true,
		Props: true,
		Lamp:  true,
		Seed:  99,
	}
	repA, err := mnshWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mnshWriteGLB(outB, opts)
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

	// Custom dimensions produce taller geometry.
	optsTall := opts
	optsTall.Width = 3.6
	optsTall.Depth = 5.4
	optsTall.Height = 8.2
	repTall, err := mnshWriteGLB(outTall, optsTall)
	if err != nil {
		t.Fatalf("write tall: %v", err)
	}
	if repTall.MaxY <= repA.MaxY+1.0 {
		t.Fatalf("expected custom height to increase maxY: tall=%v base=%v", repTall.MaxY, repA.MaxY)
	}

	// Disabling nets, props, and lamp reduces triangles and material slots.
	optsBare := opts
	optsBare.Nets = false
	optsBare.Props = false
	optsBare.Lamp = false
	repBare, err := mnshWriteGLB(outBare, optsBare)
	if err != nil {
		t.Fatalf("write bare: %v", err)
	}
	if repBare.Triangles >= repA.Triangles {
		t.Fatalf("expected fewer triangles without nets/props/lamp: bare=%d full=%d", repBare.Triangles, repA.Triangles)
	}
	if repBare.Materials >= repA.Materials {
		t.Fatalf("expected fewer material slots without nets/props/lamp: bare=%d full=%d", repBare.Materials, repA.Materials)
	}
}

func TestMeshNetShedTextOutputAndErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "shed.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "netshed",
		"-o", outPath,
		"-style", "shack",
		"-width", "4.5",
		"-depth", "5.0",
		"-height", "4.2",
		"-nets=false",
		"-lamp=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit %d, stderr=%s", code, stderr.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "style=shack") || !strings.Contains(line, "nets=false") || !strings.Contains(line, "lamp=false") {
		t.Fatalf("unexpected text output: %q", line)
	}

	errCases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_out", []string{"gen", "mesh", "netshed"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "netshed", "-o", outPath, "extra"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "netshed", "-o", outPath, "-style", "boathouse"}, ExitUsage},
		{"width_too_small", []string{"gen", "mesh", "netshed", "-o", outPath, "-width", "0.5"}, ExitUsage},
		{"width_too_large", []string{"gen", "mesh", "netshed", "-o", outPath, "-width", "20"}, ExitUsage},
		{"depth_too_small", []string{"gen", "mesh", "netshed", "-o", outPath, "-depth", "1.0"}, ExitUsage},
		{"height_too_small", []string{"gen", "mesh", "netshed", "-o", outPath, "-height", "1.2"}, ExitUsage},
		{"height_too_large", []string{"gen", "mesh", "netshed", "-o", outPath, "-height", "15"}, ExitUsage},
	}

	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			got := Run(tc.args, nil, &out, &errBuf)
			if got != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, got, tc.wantCode, errBuf.String())
			}
		})
	}
}
