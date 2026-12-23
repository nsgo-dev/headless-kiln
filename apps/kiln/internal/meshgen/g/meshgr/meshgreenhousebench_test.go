package meshgr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGreenhouseBenchAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		wantMinMats  int
		wantRequired string
	}{
		{"potting", 6, "ghb_wood"},
		{"nursery", 5, "ghb_zinc"},
		{"victorian", 6, "ghb_glass"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "greenhousebench",
				"-style", tc.name,
				"-pots", "6",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh greenhousebench %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mghbnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Pots != 6 || doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.wantMinMats || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if !slices.Contains(doc.Materials, tc.wantRequired) {
				t.Fatalf("%s missing required material %q in %v", tc.name, tc.wantRequired, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.8 {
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
		})
	}
}

func TestMeshGreenhouseBenchGeometryAttributes(t *testing.T) {
	for _, style := range []string{"potting", "nursery", "victorian"} {
		for _, lit := range []bool{false, true} {
			built, rep, err := mghbnBuildScene(mghbnOptions{
				Style:  style,
				Width:  1.8,
				Depth:  0.8,
				Height: 0.9,
				Pots:   8,
				Lit:    lit,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("build %s lit=%t: %v", style, lit, err)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("%s lit=%t not grounded: minY=%v", style, lit, rep.BoundsMin[1])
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
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", style, part.Material.Name, n, nLen)
						}
					}
				}
			}
		}
	}
}

func TestMeshGreenhouseBenchPotsLitAndDimensions(t *testing.T) {
	// Compare 0 pots vs 6 pots vs 16 pots on nursery style.
	_, rep0, err := mghbnBuildScene(mghbnOptions{
		Style: "nursery", Width: 1.6, Depth: 0.7, Height: 0.85, Pots: 0, Lit: false, Seed: 3,
	})
	if err != nil {
		t.Fatalf("0 pots build: %v", err)
	}
	_, rep6, err := mghbnBuildScene(mghbnOptions{
		Style: "nursery", Width: 1.6, Depth: 0.7, Height: 0.85, Pots: 6, Lit: false, Seed: 3,
	})
	if err != nil {
		t.Fatalf("6 pots build: %v", err)
	}
	_, rep16, err := mghbnBuildScene(mghbnOptions{
		Style: "nursery", Width: 1.6, Depth: 0.7, Height: 0.85, Pots: 16, Lit: false, Seed: 3,
	})
	if err != nil {
		t.Fatalf("16 pots build: %v", err)
	}
	if !(rep0.Triangles < rep6.Triangles && rep6.Triangles < rep16.Triangles) {
		t.Fatalf("expected tris to increase with pots: 0=%d, 6=%d, 16=%d", rep0.Triangles, rep6.Triangles, rep16.Triangles)
	}

	// Verify -lit adds overhead grow-light bar and emissive material for every style.
	for _, style := range []string{"potting", "nursery", "victorian"} {
		_, unlitRep, err := mghbnBuildScene(mghbnOptions{
			Style: style, Width: 1.6, Depth: 0.7, Height: 0.85, Pots: 4, Lit: false, Seed: 1,
		})
		if err != nil {
			t.Fatalf("%s unlit: %v", style, err)
		}
		_, litRep, err := mghbnBuildScene(mghbnOptions{
			Style: style, Width: 1.6, Depth: 0.7, Height: 0.85, Pots: 4, Lit: true, Seed: 1,
		})
		if err != nil {
			t.Fatalf("%s lit: %v", style, err)
		}
		if slices.Contains(unlitRep.Materials, "ghb_growlight") {
			t.Fatalf("%s unlit should not contain ghb_growlight", style)
		}
		if !slices.Contains(litRep.Materials, "ghb_growlight") {
			t.Fatalf("%s lit missing ghb_growlight in %v", style, litRep.Materials)
		}
		if litRep.Triangles <= unlitRep.Triangles {
			t.Fatalf("%s lit tris (%d) should exceed unlit tris (%d)", style, litRep.Triangles, unlitRep.Triangles)
		}
		if litRep.BoundsMax[1] <= unlitRep.BoundsMax[1] {
			t.Fatalf("%s lit maxY (%.3f) should exceed unlit maxY (%.3f)", style, litRep.BoundsMax[1], unlitRep.BoundsMax[1])
		}
	}

	// Verify custom width/depth/height scale bench bounds appropriately.
	_, wideRep, err := mghbnBuildScene(mghbnOptions{
		Style: "potting", Width: 2.8, Depth: 1.1, Height: 1.1, Pots: 6, Lit: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("wide build: %v", err)
	}
	spanX := wideRep.BoundsMax[0] - wideRep.BoundsMin[0]
	if spanX < 2.75 {
		t.Fatalf("expected wide bench X span >= 2.75, got %.3f", spanX)
	}
	if math.Abs(wideRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("wide bench not grounded: minY=%v", wideRep.BoundsMin[1])
	}
}

func TestMeshGreenhouseBenchDeterministicOutput(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "greenhousebench",
			"-style", "victorian",
			"-width", "1.8",
			"-depth", "0.75",
			"-height", "0.9",
			"-pots", "7",
			"-lit",
			"-seed", "12345",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical deterministic GLB outputs (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshGreenhouseBenchCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name    string
		args    []string
		wantSub string
	}{
		{"missing output", []string{"gen", "mesh", "greenhousebench"}, "-o"},
		{"positional arg", []string{"gen", "mesh", "greenhousebench", "-o", outPath, "extra"}, "positional"},
		{"bad style", []string{"gen", "mesh", "greenhousebench", "-o", outPath, "-style", "tropical"}, "-style"},
		{"width too small", []string{"gen", "mesh", "greenhousebench", "-o", outPath, "-width", "0.2"}, "-width"},
		{"width too large", []string{"gen", "mesh", "greenhousebench", "-o", outPath, "-width", "9.0"}, "-width"},
		{"depth too small", []string{"gen", "mesh", "greenhousebench", "-o", outPath, "-depth", "0.1"}, "-depth"},
		{"height too small", []string{"gen", "mesh", "greenhousebench", "-o", outPath, "-height", "0.2"}, "-height"},
		{"pots negative", []string{"gen", "mesh", "greenhousebench", "-o", outPath, "-pots", "-1"}, "-pots"},
		{"pots too large", []string{"gen", "mesh", "greenhousebench", "-o", outPath, "-pots", "99"}, "-pots"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.wantSub) {
				t.Fatalf("%s: expected stderr to contain %q, got %q", tc.name, tc.wantSub, stderr.String())
			}
		})
	}
}
