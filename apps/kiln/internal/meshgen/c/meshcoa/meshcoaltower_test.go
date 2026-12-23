package meshcoa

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

func TestMeshCoalTowerAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
		minHeight    float64
	}{
		{"concrete", 5, 14.0},
		{"timber", 5, 10.0},
		{"tipple", 5, 12.0},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "coaltower",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh coaltower %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcltCoalResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Chutes || !doc.Ladder || !doc.Coal || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("%s height too small: boundsMax=%v (want >= %.1f)", tc.name, doc.BoundsMax, tc.minHeight)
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

			built, _, err := mcltCoalBuild(mcltCoalOptions{
				Style:  tc.name,
				Chutes: true,
				Ladder: true,
				Coal:   true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mcltCoalBuild %s: %v", tc.name, err)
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

func TestMeshCoalTowerFlagsAndDimensionOverrides(t *testing.T) {
	dir := t.TempDir()

	_, fullRep, err := mcltCoalBuild(mcltCoalOptions{
		Style:  "concrete",
		Chutes: true,
		Ladder: true,
		Coal:   true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("full build: %v", err)
	}
	_, bareRep, err := mcltCoalBuild(mcltCoalOptions{
		Style:  "concrete",
		Chutes: false,
		Ladder: false,
		Coal:   false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("bare build: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare tower tris (%d) < full tower tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}

	// Verify explicit -width, -depth, -height overrides produce exact bounding dimensions.
	outPath := filepath.Join(dir, "custom.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "coaltower",
		"-style", "tipple",
		"-width", "16.0",
		"-depth", "11.0",
		"-height", "20.0",
		"-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom dimensions exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=tipple") || !strings.Contains(stdout.String(), "16.00x11.00x20.00m") {
		t.Fatalf("unexpected human output: %q", stdout.String())
	}

	built, scaledRep, err := mcltCoalBuild(mcltCoalOptions{
		Style:  "tipple",
		Width:  16.0,
		Depth:  11.0,
		Height: 20.0,
		Chutes: true,
		Ladder: true,
		Coal:   true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.Width-16.0) > 1e-2 || math.Abs(scaledRep.Depth-11.0) > 1e-2 || math.Abs(scaledRep.Height-20.0) > 1e-2 {
		t.Fatalf("unexpected scaled dimensions: w=%.3f d=%.3f h=%.3f", scaledRep.Width, scaledRep.Depth, scaledRep.Height)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled tower not grounded: boundsMin=%v", scaledRep.BoundsMin)
	}
	// Normals remain unit length after non-uniform scaling.
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			for _, n := range p.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scale: %v (len=%v)", n, nLen)
				}
			}
		}
	}
}

func TestMeshCoalTowerDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "run1.glb")
	out2 := filepath.Join(dir, "run2.glb")

	for _, p := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "coaltower",
			"-style", "timber",
			"-seed", "137",
			"-o", p,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run %s failed: %s", p, stderr.String())
		}
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB output for identical flags and seed")
	}
}

func TestMeshCoalTowerUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "coaltower"}},
		{"invalid style", []string{"gen", "mesh", "coaltower", "-style", "nuclear", "-o", outPath}},
		{"invalid width", []string{"gen", "mesh", "coaltower", "-width", "0.5", "-o", outPath}},
		{"invalid depth", []string{"gen", "mesh", "coaltower", "-depth", "120", "-o", outPath}},
		{"invalid height", []string{"gen", "mesh", "coaltower", "-height", "-5", "-o", outPath}},
		{"extra positional arg", []string{"gen", "mesh", "coaltower", "-o", outPath, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
