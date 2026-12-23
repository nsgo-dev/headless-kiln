package meshsp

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

func TestMeshSphinxAllStylesAndMeshValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{"great", 8},
		{"guardian", 8},
		{"ruined", 6},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "sphinx",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh sphinx %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msphxResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || !doc.Lit || doc.Seed != 42 {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s not grounded at y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}

			defW, defD, defH := msphxDefaultDims(tc.name)
			if math.Abs(doc.Width-defW) > 1e-3 || math.Abs(doc.Depth-defD) > 1e-3 || math.Abs(doc.Height-defH) > 1e-3 {
				t.Fatalf("%s default dims mismatch: got %.4fx%.4fx%.4f want %.4fx%.4fx%.4f",
					tc.name, doc.Width, doc.Depth, doc.Height, defW, defD, defH)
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

			built, _, err := msphxBuild(msphxOptions{
				Style: tc.name,
				Lit:   true,
				Seed:  42,
			})
			if err != nil {
				t.Fatalf("msphxBuild %s: %v", tc.name, err)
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
					for i := 0; i < len(part.Mesh.Indices); i += 3 {
						i0, i1, i2 := part.Mesh.Indices[i], part.Mesh.Indices[i+1], part.Mesh.Indices[i+2]
						p0 := part.Mesh.Positions[i0]
						p1 := part.Mesh.Positions[i1]
						p2 := part.Mesh.Positions[i2]
						e1 := msphxVec3{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
						e2 := msphxVec3{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
						fn := msphxCross(e1, e2)
						if msphxLen(fn) < 1e-10 {
							continue
						}
						n0 := part.Mesh.Normals[i0]
						n1 := part.Mesh.Normals[i1]
						n2 := part.Mesh.Normals[i2]
						avgN := msphxVec3{
							float64(n0.X + n1.X + n2.X),
							float64(n0.Y + n1.Y + n2.Y),
							float64(n0.Z + n1.Z + n2.Z),
						}
						if msphxDot(fn, avgN) < 0 {
							t.Fatalf("%s part %s triangle %d has inverted winding (dot=%.6f)", tc.name, part.Material.Name, i/3, msphxDot(fn, avgN))
						}
					}
				}
			}
		})
	}
}

func TestMeshSphinxLitToggleAndCustomDimensions(t *testing.T) {
	dir := t.TempDir()

	litPath := filepath.Join(dir, "guardian_lit.glb")
	unlitPath := filepath.Join(dir, "guardian_unlit.glb")

	var stdoutLit, stderrLit bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sphinx",
		"-style", "guardian",
		"-width", "5.00",
		"-depth", "11.50",
		"-height", "6.40",
		"-lit=true",
		"-seed", "7",
		"-o", litPath,
	}, nil, &stdoutLit, &stderrLit); code != ExitOK {
		t.Fatalf("lit guardian exit %d, stderr=%s", code, stderrLit.String())
	}
	text := stdoutLit.String()
	if !strings.Contains(text, litPath) || !strings.Contains(text, "style=guardian") ||
		!strings.Contains(text, "5.00x11.50x6.40m") || !strings.Contains(text, "lit=true") {
		t.Fatalf("unexpected plain stdout: %q", text)
	}

	var stdoutUnlit, stderrUnlit bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sphinx",
		"-style", "guardian",
		"-width", "5.00",
		"-depth", "11.50",
		"-height", "6.40",
		"-lit=false",
		"-seed", "7",
		"-json",
		"-o", unlitPath,
	}, nil, &stdoutUnlit, &stderrUnlit); code != ExitOK {
		t.Fatalf("unlit guardian exit %d, stderr=%s", code, stderrUnlit.String())
	}
	var unlitDoc msphxResult
	if err := json.Unmarshal(stdoutUnlit.Bytes(), &unlitDoc); err != nil {
		t.Fatalf("unmarshal unlit json: %v", err)
	}
	if unlitDoc.Lit {
		t.Fatalf("expected lit=false in report, got true")
	}

	builtLit, repLit, err := msphxBuild(msphxOptions{
		Style:  "guardian",
		Width:  5.00,
		Depth:  11.50,
		Height: 6.40,
		Lit:    true,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("msphxBuild lit: %v", err)
	}
	builtUnlit, repUnlit, err := msphxBuild(msphxOptions{
		Style:  "guardian",
		Width:  5.00,
		Depth:  11.50,
		Height: 6.40,
		Lit:    false,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("msphxBuild unlit: %v", err)
	}

	if math.Abs(repLit.BoundsMin[1]) > 1e-4 || math.Abs(repUnlit.BoundsMin[1]) > 1e-4 {
		t.Fatalf("custom guardian not grounded: lit=%v unlit=%v", repLit.BoundsMin, repUnlit.BoundsMin)
	}
	if math.Abs(repLit.Width-5.00) > 1e-3 || math.Abs(repLit.Depth-11.50) > 1e-3 || math.Abs(repLit.Height-6.40) > 1e-3 {
		t.Fatalf("custom dimensions mismatch: got %.4fx%.4fx%.4f", repLit.Width, repLit.Depth, repLit.Height)
	}

	msphxHasEmissive := func(parts []string, target string) bool {
		for _, m := range parts {
			if m == target {
				return true
			}
		}
		return false
	}
	if !msphxHasEmissive(repLit.Materials, "sphinx_brazier_fire") || !msphxHasEmissive(repLit.Materials, "sphinx_guardian_eyes") {
		t.Fatalf("expected emissive fire and eyes when lit=true, got materials=%v", repLit.Materials)
	}
	if msphxHasEmissive(repUnlit.Materials, "sphinx_brazier_fire") || !msphxHasEmissive(repUnlit.Materials, "sphinx_brazier_ash") {
		t.Fatalf("expected ash instead of fire when lit=false, got materials=%v", repUnlit.Materials)
	}

	// Normals must remain unit length after non-uniform scaling.
	for _, built := range []any{builtLit, builtUnlit} {
		_ = built
	}
	for _, d := range builtLit.Drawables {
		for _, part := range d.Parts {
			for _, n := range part.Mesh.Normals {
				nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.Abs(nLen-1.0) > 1e-3 {
					t.Fatalf("non-unit normal after non-uniform scaling: %v (len=%v)", n, nLen)
				}
			}
		}
	}
	for _, d := range builtUnlit.Drawables {
		for _, part := range d.Parts {
			if part.Material.Emissive.X != 0 || part.Material.Emissive.Y != 0 || part.Material.Emissive.Z != 0 {
				t.Fatalf("unlit guardian part %s still has non-zero emissive %v", part.Material.Name, part.Material.Emissive)
			}
		}
	}
}

func TestMeshSphinxDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")

	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "sphinx",
			"-style", "ruined",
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

func TestMeshSphinxCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "sphinx"},
		{"gen", "mesh", "sphinx", "extra.glb", "-o", outPath},
		{"gen", "mesh", "sphinx", "-style", "pharaoh", "-o", outPath},
		{"gen", "mesh", "sphinx", "-width", "0.1", "-o", outPath},
		{"gen", "mesh", "sphinx", "-width", "99.0", "-o", outPath},
		{"gen", "mesh", "sphinx", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "sphinx", "-height", "99.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stdout=%q stderr=%q)", args, code, stdout.String(), stderr.String())
		}
	}
}
