package meshst

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshStableAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name          string
		defaultStalls int
		minSubmeshes  int
	}{
		{"medieval", 3, 8},
		{"western", 2, 8},
		{"manor", 3, 9},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "stable",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh stable %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mstbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Stalls != tc.defaultStalls ||
				!doc.Props || !doc.HasEmissive || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles < 500 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 3.5 {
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

			built, _, err := mstbBuild(mstbOptions{
				Style: tc.name,
				Props: true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("mstbBuild %s: %v", tc.name, err)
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
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite UV %v", tc.name, part.Material.Name, uv)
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

func TestMeshStablePropsStallsAndDimensions(t *testing.T) {
	_, fullRep, err := mstbBuild(mstbOptions{
		Style: "medieval",
		Props: true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("full medieval build: %v", err)
	}
	_, bareRep, err := mstbBuild(mstbOptions{
		Style: "medieval",
		Props: false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("bare medieval build: %v", err)
	}
	if bareRep.Triangles >= fullRep.Triangles {
		t.Fatalf("expected bare stable tris (%d) < full stable tris (%d)", bareRep.Triangles, fullRep.Triangles)
	}
	if bareRep.HasEmissive {
		t.Fatalf("expected bare stable without props to have HasEmissive=false")
	}

	_, fiveStallRep, err := mstbBuild(mstbOptions{
		Style:  "western",
		Stalls: 5,
		Props:  true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("5-stall western build: %v", err)
	}
	if fiveStallRep.Stalls != 5 || fiveStallRep.Width <= 12.0 {
		t.Fatalf("expected 5-stall western width > 12m, got %+v", fiveStallRep)
	}

	_, customRep, err := mstbBuild(mstbOptions{
		Style:  "manor",
		Stalls: 2,
		Width:  11.0,
		Depth:  6.0,
		Height: 7.2,
		Props:  true,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("custom manor build: %v", err)
	}
	if math.Abs(customRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("custom manor not grounded: boundsMin=%v", customRep.BoundsMin)
	}
	if customRep.Width != 11.0 || customRep.Depth != 6.0 || customRep.Height != 7.2 {
		t.Fatalf("unexpected custom dimensions: %+v", customRep)
	}
	if customRep.BoundsMax[1] < 6.8 {
		t.Fatalf("expected custom manor height >= 6.8m, got %v", customRep.BoundsMax[1])
	}
}

func TestMeshStableDeterminismAndSeedVariation(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	optsA := mstbOptions{Style: "medieval", Props: true, Seed: 123}
	optsC := mstbOptions{Style: "medieval", Props: true, Seed: 999}

	if _, err := mstbWriteGLB(outA, optsA); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mstbWriteGLB(outB, optsA); err != nil {
		t.Fatalf("write B: %v", err)
	}
	if _, err := mstbWriteGLB(outC, optsC); err != nil {
		t.Fatalf("write C: %v", err)
	}

	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	rawC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("identical options produced different GLB bytes")
	}
	if bytes.Equal(rawA, rawC) {
		t.Fatalf("different seeds produced identical GLB bytes")
	}
}

func TestMeshStableUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing out", []string{"gen", "mesh", "stable"}, "-o"},
		{"positional", []string{"gen", "mesh", "stable", "-o", "x.glb", "extra"}, "positional"},
		{"bad style", []string{"gen", "mesh", "stable", "-o", "x.glb", "-style", "space"}, "-style"},
		{"bad stalls", []string{"gen", "mesh", "stable", "-o", "x.glb", "-stalls", "9"}, "-stalls"},
		{"bad width", []string{"gen", "mesh", "stable", "-o", "x.glb", "-width", "0.5"}, "-width"},
		{"bad depth", []string{"gen", "mesh", "stable", "-o", "x.glb", "-depth", "-2"}, "-depth"},
		{"bad height", []string{"gen", "mesh", "stable", "-o", "x.glb", "-height", "1.0"}, "-height"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("case %s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("case %s: expected stderr to mention %q, got %q", tc.name, tc.want, stderr.String())
			}
		})
	}

	// Verify -json failure envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "mesh", "stable", "-style", "invalid", "-o", "x.glb", "-json"}, nil, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure expected ExitUsage, got %d", code)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal json failure: %v (%s)", err, stdout.String())
	}
	if env.OK || env.Command != "gen" || env.Error == "" {
		t.Fatalf("unexpected json failure envelope: %+v", env)
	}
}
