package meshsk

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

func TestMeshSkullThroneAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minMaterials int
		wantMat      string
	}{
		{"bone", 6, "Aged_Bone"},
		{"warlord", 7, "Forged_Black_Iron"},
		{"lich", 7, "Glacial_Ice"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "skullthrone",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh skullthrone %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msktResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected result envelope: %+v", doc)
			}
			if doc.Style != tc.name || !doc.Dais || !doc.Braziers || !doc.Glow || !doc.HasEmissive {
				t.Fatalf("unexpected options/emissive in report: %+v", doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d (min=%d)",
					doc.Vertices, doc.Triangles, doc.Submeshes, tc.minMaterials)
			}
			if doc.Bytes <= 0 {
				t.Fatalf("expected positive glb byte count, got %d", doc.Bytes)
			}

			foundWantMat := false
			for _, m := range doc.Materials {
				if m == tc.wantMat {
					foundWantMat = true
					break
				}
			}
			if !foundWantMat {
				t.Fatalf("%s: expected material %q in %v", tc.name, tc.wantMat, doc.Materials)
			}

			// Grounded cleanly on y=0.
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] < 2.0 {
				t.Fatalf("expected towering throne height >= 2.0m, got %v", doc.BoundsMax[1])
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			if len(raw) != doc.Bytes {
				t.Fatalf("file size=%d, report bytes=%d", len(raw), doc.Bytes)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("glb material count=%d, report submeshes=%d", len(g.Materials), doc.Submeshes)
			}
			if tc.name == "lich" {
				foundBlendIce := false
				for _, m := range g.Materials {
					if m.Name == "Glacial_Ice" && m.AlphaMode == gltf.AlphaBlend && m.DoubleSided {
						foundBlendIce = true
					}
				}
				if !foundBlendIce {
					t.Fatalf("lich: expected translucent double-sided Glacial_Ice material in GLB")
				}
			}
		})
	}
}

func TestMeshSkullThroneMeshValidity(t *testing.T) {
	for _, style := range []string{"bone", "warlord", "lich"} {
		built, rep, err := msktBuildScene(msktOptions{
			Style:    style,
			Width:    2.8,
			Depth:    2.5,
			Height:   3.6,
			Dais:     true,
			Braziers: true,
			Glow:     true,
			Seed:     42,
		})
		if err != nil {
			t.Fatalf("msktBuildScene(%s): %v", style, err)
		}
		if len(built.Drawables) != 1 || len(built.Drawables[0].Parts) == 0 {
			t.Fatalf("%s: expected 1 drawable with parts", style)
		}
		for _, p := range built.Drawables[0].Parts {
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
				t.Fatalf("%s/%s: mismatched attribute lengths (pos=%d norm=%d uv=%d)",
					style, p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
			}
			if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
				t.Fatalf("%s/%s: invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
			}
			for i, v := range p.Mesh.Positions {
				if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
					math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
					math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
					t.Fatalf("%s/%s: non-finite position at %d: %+v", style, p.Material.Name, i, v)
				}
			}
			for i, n := range p.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("%s/%s: non-unit normal at %d: len=%v", style, p.Material.Name, i, l)
				}
			}
			for i, uv := range p.Mesh.UVs {
				if math.IsNaN(float64(uv.X)) || math.IsInf(float64(uv.X), 0) ||
					math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.Y), 0) {
					t.Fatalf("%s/%s: non-finite UV at %d: %+v", style, p.Material.Name, i, uv)
				}
			}
			for i, idx := range p.Mesh.Indices {
				if int(idx) >= nVerts {
					t.Fatalf("%s/%s: index %d out of range at %d (verts=%d)", style, p.Material.Name, idx, i, nVerts)
				}
			}
		}
		if math.Abs(rep.BoundsMin[1]) > 1e-5 {
			t.Fatalf("%s: not grounded on y=0, minY=%v", style, rep.BoundsMin[1])
		}
	}
}

func TestMeshSkullThroneFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags and seed produce byte-for-byte identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "skullthrone",
			"-style", "bone",
			"-width", "3.0",
			"-depth", "2.6",
			"-height", "3.8",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "generated bone skull throne") ||
			!strings.Contains(stdout.String(), "seed=77") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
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
		t.Fatalf("expected byte-for-byte identical GLB for same seed")
	}

	// Different seed alters geometry.
	outC := filepath.Join(dir, "det_c.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "skullthrone",
		"-style", "bone",
		"-width", "3.0",
		"-depth", "2.6",
		"-height", "3.8",
		"-seed", "78",
		"-o", outC,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("seed 78 failed: %d stderr=%s", code, stderr.String())
	}
	bytesC, err := os.ReadFile(outC)
	if err != nil {
		t.Fatalf("read C: %v", err)
	}
	if bytes.Equal(bytesA, bytesC) {
		t.Fatalf("expected different GLB bytes for different seed")
	}

	// Toggling -dais=false, -braziers=false, -glow=false reduces triangles and removes emissive.
	_, repFull, err := msktBuildScene(msktOptions{
		Style: "warlord", Width: 2.6, Depth: 2.4, Height: 3.4,
		Dais: true, Braziers: true, Glow: true, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build full: %v", err)
	}
	_, repBare, err := msktBuildScene(msktOptions{
		Style: "warlord", Width: 2.6, Depth: 2.4, Height: 3.4,
		Dais: false, Braziers: false, Glow: false, Seed: 1,
	})
	if err != nil {
		t.Fatalf("build bare: %v", err)
	}
	if repBare.Triangles >= repFull.Triangles {
		t.Fatalf("expected bare tris (%d) < full tris (%d)", repBare.Triangles, repFull.Triangles)
	}
	if repBare.HasEmissive {
		t.Fatalf("expected HasEmissive=false when glow=false")
	}
	if math.Abs(repBare.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected bare throne grounded on y=0, got %v", repBare.BoundsMin[1])
	}
}

func TestMeshSkullThroneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "skullthrone"}},
		{"non-glb -o", []string{"gen", "mesh", "skullthrone", "-o", filepath.Join(dir, "bad.obj")}},
		{"extra positional arg", []string{"gen", "mesh", "skullthrone", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "skullthrone", "-style", "wooden", "-o", out}},
		{"width too small", []string{"gen", "mesh", "skullthrone", "-width", "0.2", "-o", out}},
		{"depth too large", []string{"gen", "mesh", "skullthrone", "-depth", "20", "-o", out}},
		{"height zero", []string{"gen", "mesh", "skullthrone", "-height", "0", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
