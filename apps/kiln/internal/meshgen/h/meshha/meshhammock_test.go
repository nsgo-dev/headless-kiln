package meshha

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

func TestMeshHammockAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name       string
		minSubmesh int
		expectMat  string
	}{
		{"stand", 6, "laminated_teak"},
		{"pirate", 6, "oak_timber"},
		{"camp", 7, "olive_ripstop_tarp"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "hammock",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh hammock %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mhmkResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Pillow || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmesh || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			foundMat := false
			for _, m := range doc.Materials {
				if m == tc.expectMat {
					foundMat = true
					break
				}
			}
			if !foundMat {
				t.Fatalf("%s missing expected material %q in %v", tc.name, tc.expectMat, doc.Materials)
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

			built, _, err := mhmkBuild(mhmkOptions{
				Style:  tc.name,
				Width:  mhmkDefaultWidth,
				Depth:  mhmkDefaultDepth,
				Height: mhmkDefaultHeight,
				Pillow: true,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mhmkBuild %s: %v", tc.name, err)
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

func TestMeshHammockDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical parameters produce byte-identical GLBs.
	p1 := filepath.Join(dir, "det1.glb")
	p2 := filepath.Join(dir, "det2.glb")
	var out1, err1, out2, err2 bytes.Buffer
	if code := Run([]string{"gen", "mesh", "hammock", "-style", "stand", "-seed", "77", "-o", p1}, nil, &out1, &err1); code != ExitOK {
		t.Fatalf("det1 exit %d: %s", code, err1.String())
	}
	if code := Run([]string{"gen", "mesh", "hammock", "-style", "stand", "-seed", "77", "-o", p2}, nil, &out2, &err2); code != ExitOK {
		t.Fatalf("det2 exit %d: %s", code, err2.String())
	}
	b1, err := os.ReadFile(p1)
	if err != nil {
		t.Fatalf("read det1: %v", err)
	}
	b2, err := os.ReadFile(p2)
	if err != nil {
		t.Fatalf("read det2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected deterministic GLB output for identical seed")
	}

	// -pillow=false reduces triangle count and submeshes.
	_, withPillow, err := mhmkBuild(mhmkOptions{
		Style:  "camp",
		Width:  3.2,
		Depth:  1.25,
		Height: 1.45,
		Pillow: true,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("withPillow build: %v", err)
	}
	_, noPillow, err := mhmkBuild(mhmkOptions{
		Style:  "camp",
		Width:  3.2,
		Depth:  1.25,
		Height: 1.45,
		Pillow: false,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("noPillow build: %v", err)
	}
	if noPillow.Triangles >= withPillow.Triangles {
		t.Fatalf("expected -pillow=false tris (%d) < -pillow=true tris (%d)", noPillow.Triangles, withPillow.Triangles)
	}
	if noPillow.Submeshes >= withPillow.Submeshes {
		t.Fatalf("expected -pillow=false submeshes (%d) < -pillow=true submeshes (%d)", noPillow.Submeshes, withPillow.Submeshes)
	}

	// Custom dimensions reflect in bounding box.
	_, wideRep, err := mhmkBuild(mhmkOptions{
		Style:  "pirate",
		Width:  4.5,
		Depth:  1.8,
		Height: 2.1,
		Pillow: true,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("wide build: %v", err)
	}
	spanX := wideRep.BoundsMax[0] - wideRep.BoundsMin[0]
	if spanX < 3.8 {
		t.Fatalf("expected wide hammock X span >= 3.8, got %.3f", spanX)
	}
	if wideRep.BoundsMax[1] < 2.0 {
		t.Fatalf("expected tall hammock Y max >= 2.0, got %.3f", wideRep.BoundsMax[1])
	}
}

func TestMeshHammockUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing_out", []string{"gen", "mesh", "hammock"}, "-o"},
		{"positional_arg", []string{"gen", "mesh", "hammock", "-o", "x.glb", "extra"}, "no positional"},
		{"bad_style", []string{"gen", "mesh", "hammock", "-o", "x.glb", "-style", "space"}, "-style"},
		{"bad_width", []string{"gen", "mesh", "hammock", "-o", "x.glb", "-width", "0.5"}, "-width"},
		{"bad_depth", []string{"gen", "mesh", "hammock", "-o", "x.glb", "-depth", "9.0"}, "-depth"},
		{"bad_height", []string{"gen", "mesh", "hammock", "-o", "x.glb", "-height", "0.1"}, "-height"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.want) {
				t.Fatalf("%s: expected stderr to contain %q, got %q", tc.name, tc.want, stderr.String())
			}
		})
	}
}
