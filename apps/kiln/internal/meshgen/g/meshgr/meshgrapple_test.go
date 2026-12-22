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

func TestMeshGrapplePresetsAndMeshValidity(t *testing.T) {
	presets := []struct {
		name          string
		defaultProngs int
		defaultFinish string
		minMaterials  int
	}{
		{"medieval", 4, "iron", 4},
		{"launcher", 3, "tactical", 5},
		{"ninja", 3, "tactical", 4},
		{"steampunk", 3, "brass", 5},
		{"scifi", 3, "scifi", 5},
		{"boarding", 4, "weathered", 4},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "grapple",
				"-preset", tc.name,
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgrpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Preset != tc.name || doc.Prongs != tc.defaultProngs ||
				doc.Finish != tc.defaultFinish || !doc.Rope || !doc.Deployed ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[0] <= doc.BoundsMin[0] || doc.BoundsMax[1] <= doc.BoundsMin[1] || doc.BoundsMax[2] <= doc.BoundsMin[2] {
				t.Fatalf("preset %s degenerate bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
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
				t.Fatalf("preset %s: GLB materials=%d, report submeshes=%d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify finite vertex positions, unit normals, and valid indices on the built scene.
			built, _, err := mgrpBuildScene(mgrpOptions{
				preset:   tc.name,
				scale:    1.0,
				rope:     true,
				deployed: true,
				seed:     1,
			})
			if err != nil {
				t.Fatalf("mgrpBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					nVerts := uint32(len(part.Mesh.Positions))
					if len(part.Mesh.Normals) != int(nVerts) || len(part.Mesh.UVs) != int(nVerts) {
						t.Fatalf("preset %s part %d mismatched attribute counts", tc.name, part.MeshID)
					}
					if len(part.Mesh.Indices) == 0 || len(part.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %d invalid index count %d", tc.name, part.MeshID, len(part.Mesh.Indices))
					}
					for _, p := range part.Mesh.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("preset %s non-finite position: %+v", tc.name, p)
						}
					}
					for _, n := range part.Mesh.Normals {
						mag := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(mag) || math.Abs(mag-1.0) > 1e-3 {
							t.Fatalf("preset %s non-unit normal %+v (len=%v)", tc.name, n, mag)
						}
					}
					for _, idx := range part.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("preset %s index %d out of range [0, %d)", tc.name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshGrappleFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical flags produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "grapple",
			"-preset", "steampunk",
			"-prongs", "5",
			"-finish", "brass",
			"-scale", "1.5",
			"-rope=true",
			"-deployed=true",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=steampunk") {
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
		t.Fatalf("expected deterministic byte-identical GLBs, got different outputs (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Prongs count 3 vs 5 changes triangle count.
	_, rep3, err := mgrpBuildScene(mgrpOptions{preset: "medieval", scale: 1, prongs: 3, rope: false, deployed: true, seed: 1})
	if err != nil {
		t.Fatalf("build 3 prongs: %v", err)
	}
	_, rep5, err := mgrpBuildScene(mgrpOptions{preset: "medieval", scale: 1, prongs: 5, rope: false, deployed: true, seed: 1})
	if err != nil {
		t.Fatalf("build 5 prongs: %v", err)
	}
	if rep5.Triangles <= rep3.Triangles {
		t.Fatalf("expected 5 prongs (%d tris) > 3 prongs (%d tris)", rep5.Triangles, rep3.Triangles)
	}

	// Rope=false removes rope submesh and reduces triangle count.
	_, repWithRope, err := mgrpBuildScene(mgrpOptions{preset: "medieval", scale: 1, prongs: 4, rope: true, deployed: true, seed: 1})
	if err != nil {
		t.Fatalf("build with rope: %v", err)
	}
	_, repNoRope, err := mgrpBuildScene(mgrpOptions{preset: "medieval", scale: 1, prongs: 4, rope: false, deployed: true, seed: 1})
	if err != nil {
		t.Fatalf("build without rope: %v", err)
	}
	if repWithRope.Triangles <= repNoRope.Triangles || repWithRope.Submeshes <= repNoRope.Submeshes {
		t.Fatalf("expected rope=true to add geometry and material: with=%+v without=%+v", repWithRope, repNoRope)
	}

	// Deployed=false folds prongs and narrows horizontal footprint.
	_, repOpen, err := mgrpBuildScene(mgrpOptions{preset: "medieval", scale: 1, prongs: 4, rope: false, deployed: true, seed: 1})
	if err != nil {
		t.Fatalf("build deployed: %v", err)
	}
	_, repFolded, err := mgrpBuildScene(mgrpOptions{preset: "medieval", scale: 1, prongs: 4, rope: false, deployed: false, seed: 1})
	if err != nil {
		t.Fatalf("build folded: %v", err)
	}
	openSpanX := repOpen.BoundsMax[0] - repOpen.BoundsMin[0]
	foldedSpanX := repFolded.BoundsMax[0] - repFolded.BoundsMin[0]
	if foldedSpanX >= openSpanX {
		t.Fatalf("expected folded spanX (%.4f) < deployed spanX (%.4f)", foldedSpanX, openSpanX)
	}

	// Scale doubles dimensions while keeping y=0 grounded.
	_, rep1x, err := mgrpBuildScene(mgrpOptions{preset: "scifi", scale: 1.0, prongs: 3, rope: true, deployed: true, seed: 3})
	if err != nil {
		t.Fatalf("build 1x: %v", err)
	}
	_, rep2x, err := mgrpBuildScene(mgrpOptions{preset: "scifi", scale: 2.0, prongs: 3, rope: true, deployed: true, seed: 3})
	if err != nil {
		t.Fatalf("build 2x: %v", err)
	}
	if math.Abs(rep2x.BoundsMax[1]-2.0*rep1x.BoundsMax[1]) > 1e-3 || math.Abs(rep2x.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scale=2.0 mismatch: 1x=%v..%v 2x=%v..%v", rep1x.BoundsMin, rep1x.BoundsMax, rep2x.BoundsMin, rep2x.BoundsMax)
	}

	// All finishes accepted.
	for _, fin := range []string{"iron", "tactical", "brass", "scifi", "weathered"} {
		outFin := filepath.Join(dir, "fin_"+fin+".glb")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "grapple", "-preset", "launcher", "-finish", fin, "-out", outFin}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("finish %s failed (%d): %s", fin, code, stderr.String())
		}
	}
}

func TestMeshGrappleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "grapple"},
		{"gen", "mesh", "grapple", "extra.glb", "-out", outPath},
		{"gen", "mesh", "grapple", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "grapple", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "grapple", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "grapple", "-prongs", "2", "-out", outPath},
		{"gen", "mesh", "grapple", "-prongs", "6", "-out", outPath},
		{"gen", "mesh", "grapple", "-prongs", "-1", "-out", outPath},
		{"gen", "mesh", "grapple", "-finish", "chrome", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
