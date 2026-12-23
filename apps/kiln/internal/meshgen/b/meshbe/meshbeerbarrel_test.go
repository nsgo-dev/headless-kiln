package meshbe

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

func TestMeshBeerBarrelAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"keg", 5},
		{"rack", 6},
		{"cluster", 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "beerbarrel",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh beerbarrel %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbbrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Hoops != mbbrDefaultHoops ||
				!doc.Props || doc.Segments != mbbrDefaultSegments || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.Width <= 0.3 || doc.Depth <= 0.3 || doc.Height <= 0.3 {
				t.Fatalf("%s dimensions too small: w=%.3f d=%.3f h=%.3f", tc.name, doc.Width, doc.Depth, doc.Height)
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

func TestMeshBeerBarrelGeometryAttributes(t *testing.T) {
	for _, style := range []string{"keg", "rack", "cluster"} {
		built, _, err := mbbrBuild(mbbrOptions{
			Style:    style,
			Width:    1.5,
			Depth:    1.2,
			Height:   1.1,
			Hoops:    6,
			Props:    true,
			Segments: 20,
			Seed:     7,
		})
		if err != nil {
			t.Fatalf("mbbrBuild %s: %v", style, err)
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
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
					}
				}
			}
		}
	}
}

func TestMeshBeerBarrelDimensionsAndFlags(t *testing.T) {
	_, fullRep, err := mbbrBuild(mbbrOptions{
		Style:    "keg",
		Hoops:    6,
		Props:    true,
		Segments: 24,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, bareRep, err := mbbrBuild(mbbrOptions{
		Style:    "keg",
		Hoops:    2,
		Props:    false,
		Segments: 24,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare keg tris (%d) < full keg tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}

	_, scaledRep, err := mbbrBuild(mbbrOptions{
		Style:    "rack",
		Width:    2.5,
		Depth:    1.4,
		Height:   1.9,
		Hoops:    4,
		Props:    true,
		Segments: 24,
		Seed:     1,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.Width-2.5) > 1e-3 || math.Abs(scaledRep.Depth-1.4) > 1e-3 || math.Abs(scaledRep.Height-1.9) > 1e-3 {
		t.Fatalf("unexpected scaled dimensions: w=%.4f d=%.4f h=%.4f", scaledRep.Width, scaledRep.Depth, scaledRep.Height)
	}
}

func TestMeshBeerBarrelDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"gen", "mesh", "beerbarrel", "-style", "cluster", "-hoops", "6", "-seed", "99", "-o", out}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("deterministic build mismatch: lenA=%d lenB=%d", len(rawA), len(rawB))
	}
}

func TestMeshBeerBarrelValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "beerbarrel"}, "needs -o"},
		{"extra_arg", []string{"gen", "mesh", "beerbarrel", "-o", out, "extra"}, "no positional arguments"},
		{"bad_style", []string{"gen", "mesh", "beerbarrel", "-o", out, "-style", "bathtub"}, "-style must be"},
		{"bad_width", []string{"gen", "mesh", "beerbarrel", "-o", out, "-width", "0.1"}, "-width must be"},
		{"bad_depth", []string{"gen", "mesh", "beerbarrel", "-o", out, "-depth", "9.0"}, "-depth must be"},
		{"bad_height", []string{"gen", "mesh", "beerbarrel", "-o", out, "-height", "-1"}, "-height must be"},
		{"bad_hoops", []string{"gen", "mesh", "beerbarrel", "-o", out, "-hoops", "1"}, "-hoops must be"},
		{"bad_segments", []string{"gen", "mesh", "beerbarrel", "-o", out, "-segments", "4"}, "-segments must be"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s: stderr %q does not contain %q", tc.name, stderr.String(), tc.want)
			}
		})
	}
}
