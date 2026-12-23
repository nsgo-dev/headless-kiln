package meshti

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

func TestMeshTikiAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name      string
		minSub    int
		minHeight float64
	}{
		{name: "idol", minSub: 6, minHeight: 2.0},
		{name: "torch", minSub: 5, minHeight: 1.8},
		{name: "bar", minSub: 6, minHeight: 2.4},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "tiki",
				"-style", tc.name,
				"-seed", "11",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh tiki %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mtkiResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSub {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < tc.minHeight {
				t.Fatalf("style %s height too small: max=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s material count mismatch: glb=%d report=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Validate mesh attributes, indices, and unit normals directly from builder.
			defW, defD, defH := mtkiDefaultDims(tc.name)
			built, _, err := mtkiBuildScene(mtkiOptions{
				Style:  tc.name,
				Width:  defW,
				Depth:  defD,
				Height: defH,
				Seed:   11,
				Lit:    true,
			})
			if err != nil {
				t.Fatalf("mtkiBuildScene(%s): %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("style %s part %d attribute length mismatch", tc.name, p.MeshID)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %d indices not multiple of 3", tc.name, p.MeshID)
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %d index %d out of range %d", tc.name, p.MeshID, idx, nVerts)
						}
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %d non-finite position %v", tc.name, p.MeshID, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %d non-unit normal %v (len=%f)", tc.name, p.MeshID, n, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshTikiDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "idol-a.glb")
	outB := filepath.Join(dir, "idol-b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "tiki",
			"-style", "idol",
			"-width", "1.4",
			"-depth", "1.1",
			"-height", "3.0",
			"-seed", "42",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh tiki idol exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=idol") {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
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
		t.Fatalf("expected deterministic GLB output for identical seed and flags")
	}

	// Verify custom dimensions and -lit=false on torch.
	_, repLit, err := mtkiBuildScene(mtkiOptions{
		Style: "torch", Width: 0.5, Depth: 0.5, Height: 2.4, Seed: 3, Lit: true,
	})
	if err != nil {
		t.Fatalf("lit torch build: %v", err)
	}
	_, repUnlit, err := mtkiBuildScene(mtkiOptions{
		Style: "torch", Width: 0.5, Depth: 0.5, Height: 2.4, Seed: 3, Lit: false,
	})
	if err != nil {
		t.Fatalf("unlit torch build: %v", err)
	}
	if repUnlit.Submeshes >= repLit.Submeshes {
		t.Fatalf("expected unlit torch (%d submeshes) < lit torch (%d submeshes)", repUnlit.Submeshes, repLit.Submeshes)
	}
	if math.Abs((repLit.BoundsMax[0]-repLit.BoundsMin[0])-0.5) > 1e-3 ||
		math.Abs((repLit.BoundsMax[1]-repLit.BoundsMin[1])-2.4) > 1e-3 ||
		math.Abs((repLit.BoundsMax[2]-repLit.BoundsMin[2])-0.5) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: min=%v max=%v", repLit.BoundsMin, repLit.BoundsMax)
	}
}

func TestMeshTikiUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "tiki"},
		{"gen", "mesh", "tiki", "extra.glb", "-o", outPath},
		{"gen", "mesh", "tiki", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "tiki", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "tiki", "-depth", "-0.5", "-o", outPath},
		{"gen", "mesh", "tiki", "-height", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
