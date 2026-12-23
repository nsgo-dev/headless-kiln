package meshbl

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

func TestMeshSmithyAllStylesJSON(t *testing.T) {
	dir := t.TempDir()

	for _, value := range msmtStyleNames {
		style := msmtStyleValues[value]
		t.Run(value, func(t *testing.T) {
			outPath := filepath.Join(dir, value+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "blacksmithforge",
				"-o", outPath,
				"-style", value,
				"-width", "3.4",
				"-depth", "2.4",
				"-height", "2.8",
				"-lit=true",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh blacksmithforge %s exit %d, stderr=%s stdout=%s", value, code, stderr.String(), stdout.String())
			}

			var doc msmtSmithyResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != style || !doc.Lit || !doc.HasEmissive || doc.Seed != 7 {
				t.Fatalf("unexpected options echo: %+v", doc)
			}
			if doc.Materials != 6 || doc.Submeshes != 6 {
				t.Fatalf("expected 6 material slots, got materials=%d submeshes=%d", doc.Materials, doc.Submeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Bytes <= 0 {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d bytes=%d", doc.Vertices, doc.Triangles, doc.Bytes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("mesh not grounded at y=0: boundsMin=%v", doc.BoundsMin)
			}
			gotW := doc.BoundsMax[0] - doc.BoundsMin[0]
			gotH := doc.BoundsMax[1] - doc.BoundsMin[1]
			gotD := doc.BoundsMax[2] - doc.BoundsMin[2]
			if math.Abs(gotW-3.4) > 1e-3 || math.Abs(gotH-2.8) > 1e-3 || math.Abs(gotD-2.4) > 1e-3 {
				t.Fatalf("unexpected bounds size (%.4f, %.4f, %.4f), want (3.4, 2.8, 2.4)", gotW, gotH, gotD)
			}

			glbBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != 6 {
				t.Fatalf("decoded materials = %d, want 6", len(g.Materials))
			}
		})
	}
}

func TestMeshSmithyLitToggleAndTextOutput(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "unlit.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "blacksmithforge",
		"-o", outPath,
		"-style", "village",
		"-lit=false",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("unlit run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=village") || !strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	litBuilt, _, err := msmtSmithyBuild(msmtSmithyOptions{
		style: "dwarven", width: 3.2, depth: 2.2, height: 2.6, lit: true, seed: 3,
	})
	if err != nil {
		t.Fatalf("msmtSmithyBuild lit: %v", err)
	}
	unlitBuilt, _, err := msmtSmithyBuild(msmtSmithyOptions{
		style: "dwarven", width: 3.2, depth: 2.2, height: 2.6, lit: false, seed: 3,
	})
	if err != nil {
		t.Fatalf("msmtSmithyBuild unlit: %v", err)
	}

	var litHasEmissive, unlitHasEmissive bool
	for _, p := range litBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.1 || p.Material.Emissive.Y > 0.1 || p.Material.Emissive.Z > 0.1 {
			litHasEmissive = true
		}
	}
	for _, p := range unlitBuilt.Drawables[0].Parts {
		if p.Material.Emissive.X > 0.001 || p.Material.Emissive.Y > 0.001 || p.Material.Emissive.Z > 0.001 {
			unlitHasEmissive = true
		}
	}
	if !litHasEmissive {
		t.Fatalf("expected emissive coal/crucible material when -lit=true")
	}
	if unlitHasEmissive {
		t.Fatalf("expected zero emissive when -lit=false")
	}
}

func TestMeshSmithyDeterminismAndValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	argsA := []string{"gen", "mesh", "blacksmithforge", "-o", outA, "-style", "village", "-seed", "42", "-json"}
	argsB := []string{"gen", "mesh", "blacksmithforge", "-o", outB, "-style", "village", "-seed", "42", "-json"}
	argsC := []string{"gen", "mesh", "blacksmithforge", "-o", outC, "-style", "village", "-seed", "99", "-json"}

	for _, args := range [][]string{argsA, argsB, argsC} {
		var outBuf, errBuf bytes.Buffer
		if code := Run(args, nil, &outBuf, &errBuf); code != ExitOK {
			t.Fatalf("run %v failed (%d): %s", args, code, errBuf.String())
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
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected deterministic GLB bytes for identical seed and options")
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seeds")
	}

	// Validate mesh invariants across all styles.
	for _, style := range []string{"village", "field", "dwarven"} {
		built, _, err := msmtSmithyBuild(msmtSmithyOptions{
			style: style, width: 3.6, depth: 2.0, height: 3.0, lit: true, seed: 13,
		})
		if err != nil {
			t.Fatalf("msmtSmithyBuild %s: %v", style, err)
		}
		for _, d := range built.Drawables {
			for _, p := range d.Parts {
				if len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("%s part %s: indices not multiple of 3 (%d)", style, p.Material.Name, len(p.Mesh.Indices))
				}
				nVerts := uint32(len(p.Mesh.Positions))
				if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
					t.Fatalf("%s part %s: mismatched attribute counts", style, p.Material.Name)
				}
				for _, idx := range p.Mesh.Indices {
					if idx >= nVerts {
						t.Fatalf("%s part %s: out-of-range index %d >= %d", style, p.Material.Name, idx, nVerts)
					}
				}
				for i, v := range p.Mesh.Positions {
					if !msmtIsFinite(float64(v.X)) || !msmtIsFinite(float64(v.Y)) || !msmtIsFinite(float64(v.Z)) {
						t.Fatalf("%s part %s: non-finite position %v", style, p.Material.Name, v)
					}
					n := p.Mesh.Normals[i]
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("%s part %s: non-unit normal %v (len=%.4f)", style, p.Material.Name, n, nLen)
					}
					uv := p.Mesh.UVs[i]
					if !msmtIsFinite(float64(uv.X)) || !msmtIsFinite(float64(uv.Y)) {
						t.Fatalf("%s part %s: non-finite UV %v", style, p.Material.Name, uv)
					}
				}
			}
		}
	}
}

func TestMeshSmithyValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "blacksmithforge", "-style", "village"}},
		{"bad_ext", []string{"gen", "mesh", "blacksmithforge", "-style", "village", "-o", filepath.Join(dir, "out.obj")}},
		{"bad_style", []string{"gen", "mesh", "blacksmithforge", "-o", validOut, "-style", "elven"}},
		{"bad_width", []string{"gen", "mesh", "blacksmithforge", "-style", "village", "-o", validOut, "-width", "0"}},
		{"bad_depth", []string{"gen", "mesh", "blacksmithforge", "-style", "village", "-o", validOut, "-depth", "-1"}},
		{"bad_height", []string{"gen", "mesh", "blacksmithforge", "-style", "village", "-o", validOut, "-height", "0"}},
		{"bellows_on_armorer", []string{"gen", "mesh", "blacksmithforge", "-style", "armorer", "-o", validOut, "-bellows=false"}},
		{"extra_arg", []string{"gen", "mesh", "blacksmithforge", "-style", "village", "-o", validOut, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("%s: expected non-zero exit code, got ExitOK", tc.name)
			}
		})
	}
}
