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

func TestMeshHovercraftPresetAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name           string
		preset         string
		minSubmeshes   int
		expectedWidth  float64
		expectedDepth  float64
		expectedHeight float64
	}{
		{"patrol", "patrol", 9, 4.8, 9.6, 3.6},
		{"military", "landing-craft", 9, 8.2, 16.4, 5.0},
		{"ferry", "passenger-ferry", 9, 6.4, 13.8, 4.2},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "hovercraft",
				"-preset", tc.preset,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh hovercraft %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhvcrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Seed != 42 || doc.Rudder != 0 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-tc.expectedWidth) > 1e-2 || math.Abs(gotD-tc.expectedDepth) > 1e-2 || math.Abs(gotH-tc.expectedHeight) > 1e-2 {
				t.Fatalf("%s bounds mismatch: got %.3fx%.3fx%.3f want %.3fx%.3fx%.3f",
					tc.name, gotW, gotD, gotH, tc.expectedWidth, tc.expectedDepth, tc.expectedHeight)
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

			// Verify mesh geometry validity directly via builder.
			built, _, err := mhvcrBuild(mhvcrOptions{
				Style:  tc.name,
				Rudder: 15,
				Lit:    true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mhvcrBuild %s: %v", tc.name, err)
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
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite UV %v", tc.name, part.Material.Name, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshHovercraftPresetRudderLitCustomDimsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Custom non-uniform dimensions, deflected rudder, and -lit=false.
	built, rep, err := mhvcrBuild(mhvcrOptions{
		Style:  "military",
		Width:  9.5,
		Depth:  18.0,
		Height: 5.5,
		Rudder: -22.5,
		Lit:    false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("custom build: %v", err)
	}
	if math.Abs(rep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom build not grounded: boundsMin=%v", rep.BoundsMin)
	}
	if math.Abs((rep.BoundsMax[0]-rep.BoundsMin[0])-9.5) > 1e-2 ||
		math.Abs((rep.BoundsMax[2]-rep.BoundsMin[2])-18.0) > 1e-2 ||
		math.Abs((rep.BoundsMax[1]-rep.BoundsMin[1])-5.5) > 1e-2 {
		t.Fatalf("custom bounds mismatch: min=%v max=%v", rep.BoundsMin, rep.BoundsMax)
	}
	for _, d := range built.Drawables {
		for _, part := range d.Parts {
			switch part.Material.Name {
			case "hovercraftboat_emissive", "hovercraftboat_nav_red", "hovercraftboat_nav_green":
				if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
					t.Fatalf("expected unlit %s emissive to be zero, got %v", part.Material.Name, part.Material.Emissive)
				}
			}
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scale: %v (len=%v)", n, nLen)
				}
			}
		}
	}

	// Determinism: identical args produce byte-identical GLB; different seed or rudder differs.
	p1 := filepath.Join(dir, "ferry_a.glb")
	p2 := filepath.Join(dir, "ferry_b.glb")
	p3 := filepath.Join(dir, "ferry_seed.glb")
	p4 := filepath.Join(dir, "ferry_rudder.glb")

	runs := []struct {
		path   string
		seed   string
		rudder string
	}{
		{p1, "19", "0"},
		{p2, "19", "0"},
		{p3, "91", "0"},
		{p4, "19", "25"},
	}
	for _, item := range runs {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "hovercraft",
			"-preset", "passenger-ferry",
			"-seed", item.seed,
			"-rudder", item.rudder,
			"-o", item.path,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run %s failed (%d): %s", item.path, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), item.path) || !strings.Contains(stdout.String(), "preset=passenger-ferry") {
			t.Fatalf("unexpected text output: %q", stdout.String())
		}
	}

	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatal(err)
	}
	b3, err := os.ReadFile(p3)
	if err != nil {
		t.Fatal(err)
	}
	b4, err := os.ReadFile(p4)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected identical GLB bytes for same seed and rudder")
	}
	if bytes.Equal(b1, b3) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}
	if bytes.Equal(b1, b4) {
		t.Fatalf("expected different GLB bytes for different rudder deflections")
	}
}

func TestMeshHovercraftPresetUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "hovercraft", "-preset", "patrol"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "extra"},
		{"gen", "mesh", "hovercraft", "-o", out, "-preset", "unknown"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "-width", "0.5"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "-width", "99"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "-length", "1.0"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "-length", "99"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "-height", "0.5"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "-height", "50"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "-rudder", "-35"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "-rudder", "35"},
		{"gen", "mesh", "hovercraft", "-preset", "patrol", "-o", out, "-fan-count", "2"},
		{"gen", "mesh", "hovercraft", "-preset", "military", "-o", out, "-rudder", "10"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, stderr.String())
		}
	}
}
