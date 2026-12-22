package meshgr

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

func TestMeshGranaryAllStylesJSONAndGLB(t *testing.T) {
	styles := []struct {
		name     string
		wantRoof string
		minMats  int
	}{
		{"staddle", "thatch", 7},
		{"takayuka", "thatch", 7},
		{"corncrib", "metal", 7},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "granary",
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
				Roof      string     `json:"roof"`
				Width     float64    `json:"width"`
				Depth     float64    `json:"depth"`
				Height    float64    `json:"height"`
				Scale     float64    `json:"scale"`
				Props     bool       `json:"props"`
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
			if doc.Style != tc.name || doc.Roof != tc.wantRoof {
				t.Fatalf("style=%q roof=%q, want %q/%q", doc.Style, doc.Roof, tc.name, tc.wantRoof)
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
			if doc.MaxY <= 3.5 {
				t.Fatalf("expected building height > 3.5m, got maxY=%v", doc.MaxY)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			parsed, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(parsed.Meshes) == 0 || len(parsed.Materials) != doc.Materials {
				t.Fatalf("decoded glb mismatch: meshes=%d mats=%d want=%d",
					len(parsed.Meshes), len(parsed.Materials), doc.Materials)
			}
		})
	}
}

func TestMeshGranaryGeometryValidityAndRoofs(t *testing.T) {
	styles := []string{"staddle", "takayuka", "corncrib"}
	roofs := []string{"thatch", "tile", "metal"}
	for _, st := range styles {
		for _, rf := range roofs {
			t.Run(st+"_"+rf, func(t *testing.T) {
				built, rep, err := mgrnyBuildModel(mgrnyOptions{
					Style:  st,
					Width:  4.2,
					Depth:  5.8,
					Height: 5.2,
					Scale:  1.15,
					Roof:   rf,
					Props:  true,
					Seed:   17,
				})
				if err != nil {
					t.Fatalf("mgrnyBuildModel(%s, %s): %v", st, rf, err)
				}
				if rep.Roof != rf || rep.Style != st {
					t.Fatalf("report style/roof = %s/%s, want %s/%s", rep.Style, rep.Roof, st, rf)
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
						if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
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
}

func TestMeshGranaryDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outNoProps := filepath.Join(dir, "noprops.glb")
	outSeed2 := filepath.Join(dir, "seed2.glb")

	opts := mgrnyOptions{
		Style: "staddle",
		Scale: 1.0,
		Props: true,
		Seed:  99,
	}
	repA, err := mgrnyWriteGLB(outA, opts)
	if err != nil {
		t.Fatalf("write A: %v", err)
	}
	repB, err := mgrnyWriteGLB(outB, opts)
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

	optsNoProps := opts
	optsNoProps.Props = false
	repNoProps, err := mgrnyWriteGLB(outNoProps, optsNoProps)
	if err != nil {
		t.Fatalf("write noprops: %v", err)
	}
	if repNoProps.Triangles >= repA.Triangles {
		t.Fatalf("expected fewer triangles without props: got %d vs %d", repNoProps.Triangles, repA.Triangles)
	}

	optsSeed2 := opts
	optsSeed2.Seed = 100
	if _, err := mgrnyWriteGLB(outSeed2, optsSeed2); err != nil {
		t.Fatalf("write seed2: %v", err)
	}
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read seed2: %v", err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("expected different seed to produce different GLB bytes")
	}
}

func TestMeshGranaryTextOutputAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "granary.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "granary", "-o", outPath, "-style", "takayuka"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("text run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "takayuka granary") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	cases := []struct {
		name string
		args []string
	}{
		{"missing-o", []string{"gen", "mesh", "granary"}},
		{"extra-pos-arg", []string{"gen", "mesh", "granary", "-o", outPath, "extra"}},
		{"bad-style", []string{"gen", "mesh", "granary", "-o", outPath, "-style", "unknown"}},
		{"bad-roof", []string{"gen", "mesh", "granary", "-o", outPath, "-roof", "slate"}},
		{"neg-width", []string{"gen", "mesh", "granary", "-o", outPath, "-width", "-1"}},
		{"neg-depth", []string{"gen", "mesh", "granary", "-o", outPath, "-depth", "-1"}},
		{"neg-height", []string{"gen", "mesh", "granary", "-o", outPath, "-height", "-1"}},
		{"zero-scale", []string{"gen", "mesh", "granary", "-o", outPath, "-scale", "0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			got := Run(tc.args, nil, &out, &errBuf)
			if got != ExitUsage {
				t.Fatalf("%s: exit %d, want %d (stderr=%s)", tc.name, got, ExitUsage, errBuf.String())
			}
		})
	}
}
