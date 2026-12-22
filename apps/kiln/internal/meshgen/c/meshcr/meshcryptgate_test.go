package meshcr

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

func TestMeshCryptGateAllStylesAndMeshValidity(t *testing.T) {
	styles := []string{"cemetery", "mausoleum", "iron"}
	for _, st := range styles {
		t.Run(st, func(t *testing.T) {
			opts := mcpgOptions{
				Style:  st,
				Width:  4.8,
				Depth:  1.6,
				Height: 4.6,
				Open:   0.25,
				Seed:   7,
			}
			built, rep, err := mcpgBuild(opts)
			if err != nil {
				t.Fatalf("mcpgBuild(%s): %v", st, err)
			}
			if rep.Style != st {
				t.Fatalf("style mismatch: got %q want %q", rep.Style, st)
			}
			if !rep.HasEmissive {
				t.Fatalf("%s: expected HasEmissive=true", st)
			}
			if rep.Submeshes != int(mcpgMatCount) {
				t.Fatalf("%s: expected %d submeshes, got %d (%v)", st, mcpgMatCount, rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("%s: expected positive geometry, got verts=%d tris=%d", st, rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: expected grounded minY=0, got %v", st, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] < opts.Height*0.85 {
				t.Fatalf("%s: expected maxY >= %.2f, got %v", st, opts.Height*0.85, rep.BoundsMax[1])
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

func TestMeshCryptGateOpenSwingsLeaves(t *testing.T) {
	for _, st := range []string{"cemetery", "mausoleum", "iron"} {
		t.Run(st, func(t *testing.T) {
			_, closedRep, err := mcpgBuild(mcpgOptions{
				Style:  st,
				Width:  5.0,
				Depth:  1.6,
				Height: 4.8,
				Open:   0.0,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("closed build: %v", err)
			}
			_, openRep, err := mcpgBuild(mcpgOptions{
				Style:  st,
				Width:  5.0,
				Depth:  1.6,
				Height: 4.8,
				Open:   0.9,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("open build: %v", err)
			}
			if openRep.Vertices != closedRep.Vertices || openRep.Triangles != closedRep.Triangles {
				t.Fatalf("%s: leaf swing changed topology (%d/%d vs %d/%d)",
					st, closedRep.Vertices, closedRep.Triangles, openRep.Vertices, openRep.Triangles)
			}
			if openRep.BoundsMin[2] >= closedRep.BoundsMin[2]-0.25 {
				t.Fatalf("%s: expected swung leaves to extend minZ backward (closed=%v, open=%v)",
					st, closedRep.BoundsMin[2], openRep.BoundsMin[2])
			}
		})
	}
}

func TestMeshCryptGateDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mcpgOptions{
		Style:  "cemetery",
		Width:  4.8,
		Depth:  1.6,
		Height: 4.6,
		Open:   0.35,
		Seed:   42,
	}
	if _, err := mcpgWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcpgWriteGLB(outB, opts); err != nil {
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

func TestMeshCryptGateCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	for _, st := range []string{"cemetery", "mausoleum", "iron"} {
		t.Run(st, func(t *testing.T) {
			outPath := filepath.Join(dir, st+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cryptgate",
				"-o", outPath,
				"-style", st,
				"-width", "5.2",
				"-depth", "1.8",
				"-height", "4.9",
				"-open", "0.5",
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
				Open        float64    `json:"open"`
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
			if doc.Width != 5.2 || doc.Depth != 1.8 || doc.Height != 4.9 || doc.Open != 0.5 || doc.Seed != 9 {
				t.Fatalf("unexpected params: %+v", doc)
			}
			if !doc.HasEmissive || doc.Submeshes != int(mcpgMatCount) || doc.Vertices <= 0 || doc.Triangles <= 0 {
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
			if len(parsed.Materials) != int(mcpgMatCount) {
				t.Fatalf("decoded materials = %d, want %d", len(parsed.Materials), mcpgMatCount)
			}
		})
	}

	// Plain text output check
	txtOut := filepath.Join(dir, "text.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "cryptgate", "-o", txtOut, "-style", "iron", "-open", "1"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "iron crypt gate") || !strings.Contains(stdout.String(), "open=1.00") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshCryptGateCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing_o", []string{"gen", "mesh", "cryptgate"}, ExitUsage},
		{"extra_arg", []string{"gen", "mesh", "cryptgate", "-o", outPath, "extra"}, ExitUsage},
		{"bad_style", []string{"gen", "mesh", "cryptgate", "-o", outPath, "-style", "unknown"}, ExitUsage},
		{"bad_width", []string{"gen", "mesh", "cryptgate", "-o", outPath, "-width", "0"}, ExitUsage},
		{"bad_depth", []string{"gen", "mesh", "cryptgate", "-o", outPath, "-depth", "-1"}, ExitUsage},
		{"bad_height", []string{"gen", "mesh", "cryptgate", "-o", outPath, "-height", "0"}, ExitUsage},
		{"open_low", []string{"gen", "mesh", "cryptgate", "-o", outPath, "-open", "-0.1"}, ExitUsage},
		{"open_high", []string{"gen", "mesh", "cryptgate", "-o", outPath, "-open", "1.2"}, ExitUsage},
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
