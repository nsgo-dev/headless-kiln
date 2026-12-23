package meshsu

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

func TestMeshSurfboardRackAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"shack", "bamboo", "horizontal"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "surfboardrack",
				"-style", style,
				"-boards", "4",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh surfboardrack %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc msfrkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != style || doc.Boards != 4 || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", style, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < 5 || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 1.0 {
				t.Fatalf("%s unexpectedly short: boundsMax=%v", style, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s glb: %v", style, err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s failed: %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("%s glTF material count %d != report submeshes %d", style, len(g.Materials), doc.Submeshes)
			}

			built, _, err := msfrkBuild(msfrkOptions{
				Style:  style,
				Width:  msfrkDefaultWidth,
				Depth:  msfrkDefaultDepth,
				Height: msfrkDefaultHeight,
				Boards: 4,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("msfrkBuild %s: %v", style, err)
			}
			if len(built.Drawables) == 0 || len(built.Drawables[0].Parts) != doc.Submeshes {
				t.Fatalf("%s drawable parts mismatch", style)
			}
		})
	}
}

func TestMeshSurfboardRackGeometryInvariants(t *testing.T) {
	for _, style := range []string{"shack", "bamboo", "horizontal"} {
		built, rep, err := msfrkBuild(msfrkOptions{
			Style:  style,
			Width:  2.1,
			Depth:  0.85,
			Height: 2.05,
			Boards: 6,
			Seed:   17,
		})
		if err != nil {
			t.Fatalf("msfrkBuild(%s): %v", style, err)
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-4 {
			t.Fatalf("%s not grounded on y=0: boundsMin=%v", style, rep.BoundsMin)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				nVerts := len(p.Mesh.Positions)
				if nVerts == 0 {
					t.Fatalf("%s part %q has 0 vertices", style, p.Material.Name)
				}
				if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
					t.Fatalf("%s part %q attribute length mismatch: pos=%d norm=%d uv=%d",
						style, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
				}
				if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("%s part %q invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
				}
				for i, v := range p.Mesh.Positions {
					if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
						math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
						math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
						t.Fatalf("%s part %q non-finite pos[%d]=%v", style, p.Material.Name, i, v)
					}
				}
				for i, n := range p.Mesh.Normals {
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
						t.Fatalf("%s part %q non-unit normal[%d] len=%v", style, p.Material.Name, i, l)
					}
				}
				for i, uv := range p.Mesh.UVs {
					if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
						math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
						t.Fatalf("%s part %q non-finite uv[%d]=%v", style, p.Material.Name, i, uv)
					}
				}
				for i, idx := range p.Mesh.Indices {
					if int(idx) >= nVerts {
						t.Fatalf("%s part %q index[%d]=%d out of range [0,%d)", style, p.Material.Name, i, idx, nVerts)
					}
				}
			}
		}
	}
}

func TestMeshSurfboardRackBoardsVariation(t *testing.T) {
	for _, style := range []string{"shack", "bamboo", "horizontal"} {
		_, rep1, err := msfrkBuild(msfrkOptions{
			Style:  style,
			Width:  msfrkDefaultWidth,
			Depth:  msfrkDefaultDepth,
			Height: msfrkDefaultHeight,
			Boards: 1,
			Seed:   5,
		})
		if err != nil {
			t.Fatalf("%s boards=1: %v", style, err)
		}
		_, rep8, err := msfrkBuild(msfrkOptions{
			Style:  style,
			Width:  msfrkDefaultWidth,
			Depth:  msfrkDefaultDepth,
			Height: msfrkDefaultHeight,
			Boards: 8,
			Seed:   5,
		})
		if err != nil {
			t.Fatalf("%s boards=8: %v", style, err)
		}
		if rep8.Triangles <= rep1.Triangles {
			t.Fatalf("%s expected boards=8 tris (%d) > boards=1 tris (%d)", style, rep8.Triangles, rep1.Triangles)
		}
	}
}

func TestMeshSurfboardRackDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := msfrkOptions{
		Style:  "bamboo",
		Width:  1.9,
		Depth:  0.82,
		Height: 2.0,
		Boards: 5,
		Seed:   99,
	}
	if _, err := msfrkWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := msfrkWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("expected byte-identical GLB output for identical seed (%d vs %d bytes)", len(dataA), len(dataB))
	}
}

func TestMeshSurfboardRackCLIValidation(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "ok.glb")

	// Plain-text happy path.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "surfboardrack",
		"-style", "shack",
		"-width", "2.0",
		"-depth", "0.8",
		"-height", "1.9",
		"-boards", "3",
		"-seed", "7",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("happy path exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=shack") || !strings.Contains(stdout.String(), "boards=3") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "surfboardrack"}},
		{"extra positional", []string{"gen", "mesh", "surfboardrack", "-o", outPath, "extra"}},
		{"bad style", []string{"gen", "mesh", "surfboardrack", "-o", outPath, "-style", "unknown"}},
		{"bad boards low", []string{"gen", "mesh", "surfboardrack", "-o", outPath, "-boards", "0"}},
		{"bad boards high", []string{"gen", "mesh", "surfboardrack", "-o", outPath, "-boards", "9"}},
		{"bad width", []string{"gen", "mesh", "surfboardrack", "-o", outPath, "-width", "0.1"}},
		{"bad depth", []string{"gen", "mesh", "surfboardrack", "-o", outPath, "-depth", "-1"}},
		{"bad height", []string{"gen", "mesh", "surfboardrack", "-o", outPath, "-height", "10"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := Run(tc.args, nil, &out, &errBuf)
			if code == ExitOK {
				t.Fatalf("%s unexpectedly succeeded: stdout=%s", tc.name, out.String())
			}
		})
	}
}
