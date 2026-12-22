package meshga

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

func TestMeshGarageDoorStylesAndValidity(t *testing.T) {
	styles := []struct {
		name         string
		minSubmeshes int
	}{
		{mgrgdStyleSectional, 9},
		{mgrgdStyleRollup, 8},
		{mgrgdStyleGlazed, 9},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "garagedoor",
				"-style", tc.name,
				"-width", "3.8",
				"-depth", "0.70",
				"-height", "2.8",
				"-open", "0.35",
				"-lit=true",
				"-bollards=true",
				"-material", "default",
				"-seed", "7",
				"-json",
				"-out", out,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s failed: exit=%d stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mgrgdResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != out || doc.Style != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if !doc.Lit || !doc.HasEmissive || !doc.Bollards {
				t.Fatalf("style %s expected lit=true, hasEmissive=true, bollards=true, got %+v", tc.name, doc)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected geometry counts for %s: verts=%d tris=%d submeshes=%d", tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s invalid height bounds: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: GLB materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}
			if len(g.Meshes) == 0 {
				t.Fatalf("style %s: expected non-empty meshes", tc.name)
			}

			built, _, err := mgrgdBuildScene(mgrgdOptions{
				Style:    tc.name,
				Width:    3.8,
				Depth:    0.70,
				Height:   2.8,
				Open:     0.35,
				Lit:      true,
				Bollards: true,
				Material: mgrgdMatDefault,
				Seed:     7,
			})
			if err != nil {
				t.Fatalf("mgrgdBuildScene(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %v", tc.name, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || l < 0.9 || l > 1.1 {
							t.Fatalf("style %s part %s: non-unit normal %v (len=%f)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshGarageDoorDeterminismAndVariations(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical parameters produce byte-identical GLBs.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "garagedoor",
			"-style", "glazed",
			"-material", "firehouse",
			"-width", "4.2",
			"-depth", "0.80",
			"-height", "3.2",
			"-open", "0.4",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("glazed run failed: exit=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=glazed") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected byte-identical GLBs for identical seed and options")
	}

	// -open variation: closed (0.0) vs fully open (1.0) shifts door geometry in every style.
	for _, style := range []string{mgrgdStyleSectional, mgrgdStyleRollup, mgrgdStyleGlazed} {
		outClosed := filepath.Join(dir, style+"_closed.glb")
		outOpen := filepath.Join(dir, style+"_open.glb")
		if _, err := mgrgdWriteGLB(outClosed, mgrgdOptions{
			Style: style, Material: mgrgdMatDefault, Width: 3.6, Depth: 0.65, Height: 2.7, Open: 0.0, Lit: true, Bollards: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mgrgdWriteGLB(%s closed): %v", style, err)
		}
		if _, err := mgrgdWriteGLB(outOpen, mgrgdOptions{
			Style: style, Material: mgrgdMatDefault, Width: 3.6, Depth: 0.65, Height: 2.7, Open: 1.0, Lit: true, Bollards: true, Seed: 3,
		}); err != nil {
			t.Fatalf("mgrgdWriteGLB(%s open): %v", style, err)
		}
		bClosed, err := os.ReadFile(outClosed)
		if err != nil {
			t.Fatalf("read %s closed: %v", style, err)
		}
		bOpen, err := os.ReadFile(outOpen)
		if err != nil {
			t.Fatalf("read %s open: %v", style, err)
		}
		if bytes.Equal(bClosed, bOpen) {
			t.Fatalf("style %s: expected -open=0.0 and -open=1.0 to produce distinct door geometry", style)
		}
	}

	// -lit variation: toggling -lit=false removes emissive materials cleanly.
	_, repLit, err := mgrgdBuildScene(mgrgdOptions{
		Style: mgrgdStyleSectional, Material: mgrgdMatCedar, Width: 3.6, Depth: 0.65, Height: 2.7, Open: 0.25, Lit: true, Bollards: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mgrgdBuildScene lit: %v", err)
	}
	_, repUnlit, err := mgrgdBuildScene(mgrgdOptions{
		Style: mgrgdStyleSectional, Material: mgrgdMatCedar, Width: 3.6, Depth: 0.65, Height: 2.7, Open: 0.25, Lit: false, Bollards: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mgrgdBuildScene unlit: %v", err)
	}
	if !repLit.HasEmissive || repUnlit.HasEmissive {
		t.Fatalf("expected lit hasEmissive=true and unlit hasEmissive=false, got lit=%v unlit=%v", repLit.HasEmissive, repUnlit.HasEmissive)
	}

	// -bollards variation: disabling bollards removes bollard geometry and submeshes.
	_, repNoBollards, err := mgrgdBuildScene(mgrgdOptions{
		Style: mgrgdStyleRollup, Material: mgrgdMatGalvanized, Width: 3.6, Depth: 0.65, Height: 2.7, Open: 0.0, Lit: true, Bollards: false, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mgrgdBuildScene no bollards: %v", err)
	}
	_, repWithBollards, err := mgrgdBuildScene(mgrgdOptions{
		Style: mgrgdStyleRollup, Material: mgrgdMatGalvanized, Width: 3.6, Depth: 0.65, Height: 2.7, Open: 0.0, Lit: true, Bollards: true, Seed: 5,
	})
	if err != nil {
		t.Fatalf("mgrgdBuildScene with bollards: %v", err)
	}
	if repNoBollards.Triangles >= repWithBollards.Triangles || repNoBollards.Submeshes >= repWithBollards.Submeshes {
		t.Fatalf("expected fewer tris/submeshes without bollards: with=%d/%d without=%d/%d",
			repWithBollards.Triangles, repWithBollards.Submeshes, repNoBollards.Triangles, repNoBollards.Submeshes)
	}

	// Material presets all build cleanly.
	for _, mat := range []string{
		mgrgdMatDefault, mgrgdMatWhite, mgrgdMatGalvanized,
		mgrgdMatCharcoal, mgrgdMatCedar, mgrgdMatFirehouse, mgrgdMatWeathered,
	} {
		_, rep, err := mgrgdBuildScene(mgrgdOptions{
			Style: mgrgdStyleSectional, Material: mat, Width: 3.6, Depth: 0.65, Height: 2.7, Open: 0.2, Lit: true, Bollards: true, Seed: 1,
		})
		if err != nil {
			t.Fatalf("material preset %s failed: %v", mat, err)
		}
		if rep.Triangles <= 0 {
			t.Fatalf("material preset %s produced empty mesh", mat)
		}
	}
}

func TestMeshGarageDoorUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "garagedoor"},
		{"gen", "mesh", "garagedoor", "extra.glb", "-out", out},
		{"gen", "mesh", "garagedoor", "-style", "unknown", "-out", out},
		{"gen", "mesh", "garagedoor", "-material", "titanium", "-out", out},
		{"gen", "mesh", "garagedoor", "-width", "1.0", "-out", out},
		{"gen", "mesh", "garagedoor", "-width", "12.0", "-out", out},
		{"gen", "mesh", "garagedoor", "-depth", "0.10", "-out", out},
		{"gen", "mesh", "garagedoor", "-depth", "5.0", "-out", out},
		{"gen", "mesh", "garagedoor", "-height", "1.0", "-out", out},
		{"gen", "mesh", "garagedoor", "-height", "9.0", "-out", out},
		{"gen", "mesh", "garagedoor", "-open", "-0.1", "-out", out},
		{"gen", "mesh", "garagedoor", "-open", "1.5", "-out", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
