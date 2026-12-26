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

func TestMeshBilliardAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name      string
		defWidth  float64
		defDepth  float64
		defHeight float64
		minMats   int
	}{
		{"pub", 2.44, 1.37, 0.81, 10},
		{"tournament-snooker", 3.66, 1.88, 0.86, 10},
		{"chrome-modern", 2.84, 1.57, 0.81, 11},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "pooltable",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh pooltable %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbldrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Balls || !doc.Cues || !doc.Rack || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.Width-tc.defWidth) > 1e-6 || math.Abs(doc.Depth-tc.defDepth) > 1e-6 || math.Abs(doc.Height-tc.defHeight) > 1e-6 {
				t.Fatalf("unexpected default dims for %s: %.2fx%.2fx%.2f", tc.name, doc.Width, doc.Depth, doc.Height)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minMats || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.defHeight-0.01 {
				t.Fatalf("%s height too small: boundsMax=%v", tc.name, doc.BoundsMax)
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

			built, _, err := mbldrBuildModel(mbldrOptions{
				Style: map[string]string{"pub": "pub", "tournament-snooker": "snooker", "chrome-modern": "modern"}[tc.name], // the builder has its own names
				Balls: true,
				Cues:  true,
				Rack:  true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mbldrBuildModel %s: %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("%s part %s attribute count mismatch", tc.name, part.Material.Name)
					}
					if len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s indices not multiple of 3", tc.name, part.Material.Name)
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("%s part %s index %d out of bounds (%d)", tc.name, part.Material.Name, idx, nVerts)
						}
					}
					for _, v := range part.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("%s part %s has non-finite vertex %v", tc.name, part.Material.Name, v)
						}
					}
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
				}
			}
		})
	}
}

func TestMeshBilliardFlagsAndCustomDimensions(t *testing.T) {
	dir := t.TempDir()

	_, fullRep, err := mbldrBuildModel(mbldrOptions{
		Style: "snooker",
		Balls: true,
		Cues:  true,
		Rack:  true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("full snooker build: %v", err)
	}
	_, bareRep, err := mbldrBuildModel(mbldrOptions{
		Style: "snooker",
		Balls: false,
		Cues:  false,
		Rack:  false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("bare snooker build: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare snooker tris (%d) < full snooker tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}

	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "pooltable",
		"-style", "chrome-modern",
		"-width", "3.10",
		"-depth", "1.65",
		"-height", "0.84",
		"-balls=false",
		"-cues=false",
		"-rack=true",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom dims exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPath) || !strings.Contains(outText, "style=chrome-modern") ||
		!strings.Contains(outText, "size=3.10x1.65x0.84") || !strings.Contains(outText, "balls=false") ||
		!strings.Contains(outText, "cues=false") || !strings.Contains(outText, "rack=true") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshBilliardDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "pooltable",
			"-style", "pub",
			"-seed", "123",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed: %d stderr=%s", code, stderr.String())
		}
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
		t.Fatalf("expected identical GLB bytes for identical options and seed (%d vs %d bytes)", len(bytesA), len(bytesB))
	}
}

func TestMeshBilliardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "pooltable", "-style", "pub"},
		{"gen", "mesh", "pooltable", "-style", "pub", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pooltable", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "pooltable", "-style", "pub", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "pooltable", "-style", "pub", "-depth", "0.2", "-o", outPath},
		{"gen", "mesh", "pooltable", "-style", "pub", "-height", "25", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
