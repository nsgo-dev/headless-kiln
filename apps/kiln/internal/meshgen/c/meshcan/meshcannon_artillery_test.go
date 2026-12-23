package meshcan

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

// martlTestStyles are the cannon styles that build each artillery style.
var martlTestStyles = map[string]string{"howitzer": "howitzer", "naval": "deck-gun", "mortar": "coastal-mortar"}

func TestMeshArtilleryAllStylesJSON(t *testing.T) {
	styles := []string{"howitzer", "naval", "mortar"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cannon",
				"-o", outPath,
				"-style", martlTestStyles[style],
				"-width", "2.6",
				"-length", "5.4",
				"-height", "2.2",
				"-elevation", "24",
				"-ammo",
				"-seed", "7",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh cannon %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc martlResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != martlTestStyles[style] || doc.Elev != 24 || !doc.Shells || doc.Seed != 7 {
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
			if math.Abs(gotW-2.6) > 1e-3 || math.Abs(gotH-2.2) > 1e-3 || math.Abs(gotD-5.4) > 1e-3 {
				t.Fatalf("unexpected bounds size (%.4f, %.4f, %.4f), want (2.6, 2.2, 5.4)", gotW, gotH, gotD)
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

func TestMeshArtilleryElevAndShellsVariations(t *testing.T) {
	dir := t.TempDir()
	outNoShells := filepath.Join(dir, "noshells.glb")
	outWithShells := filepath.Join(dir, "withshells.glb")
	outLowElev := filepath.Join(dir, "low_elev.glb")
	outHighElev := filepath.Join(dir, "high_elev.glb")

	// Plain text run without shells.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "cannon",
		"-o", outNoShells,
		"-style", "howitzer",
		"-elevation", "5",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("noshells run exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=howitzer") || !strings.Contains(stdout.String(), "shells=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	_, statsNoShells, err := martlBuild(martlOptions{
		style: "howitzer", width: 2.4, depth: 5.8, height: 2.1, elev: 15, shells: false, seed: 3,
	})
	if err != nil {
		t.Fatalf("martlBuild no shells: %v", err)
	}
	_, statsWithShells, err := martlBuild(martlOptions{
		style: "howitzer", width: 2.4, depth: 5.8, height: 2.1, elev: 15, shells: true, seed: 3,
	})
	if err != nil {
		t.Fatalf("martlBuild with shells: %v", err)
	}
	if statsWithShells.triangles <= statsNoShells.triangles || statsWithShells.vertices <= statsNoShells.vertices {
		t.Fatalf("expected -shells=true to add geometry: with=(%d,%d) without=(%d,%d)",
			statsWithShells.vertices, statsWithShells.triangles, statsNoShells.vertices, statsNoShells.triangles)
	}

	// Verify elevation angle changes output GLB bytes across styles.
	for _, args := range [][]string{
		{"gen", "mesh", "cannon", "-o", outWithShells, "-style", "deck-gun", "-elevation", "10", "-ammo", "-seed", "5"},
		{"gen", "mesh", "cannon", "-o", outLowElev, "-style", "coastal-mortar", "-elevation", "5", "-seed", "5"},
		{"gen", "mesh", "cannon", "-o", outHighElev, "-style", "coastal-mortar", "-elevation", "60", "-seed", "5"},
	} {
		var outBuf, errBuf bytes.Buffer
		if c := Run(args, nil, &outBuf, &errBuf); c != ExitOK {
			t.Fatalf("run %v failed (%d): %s", args, c, errBuf.String())
		}
	}
	lowBytes, err := os.ReadFile(outLowElev)
	if err != nil {
		t.Fatalf("read low_elev: %v", err)
	}
	highBytes, err := os.ReadFile(outHighElev)
	if err != nil {
		t.Fatalf("read high_elev: %v", err)
	}
	if bytes.Equal(lowBytes, highBytes) {
		t.Fatalf("expected different GLB bytes for -elev 5 vs -elev 60")
	}
}

func TestMeshArtilleryDeterminismAndValidity(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	outC := filepath.Join(dir, "c.glb")

	argsA := []string{"gen", "mesh", "cannon", "-o", outA, "-style", "howitzer", "-ammo", "-seed", "42", "-json"}
	argsB := []string{"gen", "mesh", "cannon", "-o", outB, "-style", "howitzer", "-ammo", "-seed", "42", "-json"}
	argsC := []string{"gen", "mesh", "cannon", "-o", outC, "-style", "howitzer", "-ammo", "-seed", "99", "-json"}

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

	// Validate mesh invariants across all styles, elevations, and shell toggles.
	for _, style := range []string{"howitzer", "naval", "mortar"} {
		for _, shells := range []bool{false, true} {
			built, stats, err := martlBuild(martlOptions{
				style: style, width: 2.8, depth: 5.2, height: 2.3, elev: 35, shells: shells, seed: 13,
			})
			if err != nil {
				t.Fatalf("martlBuild %s shells=%t: %v", style, shells, err)
			}
			if math.Abs(stats.boundsMin[1]) > 1e-4 {
				t.Fatalf("%s shells=%t not grounded at y=0: %v", style, shells, stats.boundsMin)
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
						if !martlIsFinite(float64(v.X)) || !martlIsFinite(float64(v.Y)) || !martlIsFinite(float64(v.Z)) {
							t.Fatalf("%s part %s: non-finite position %v", style, p.Material.Name, v)
						}
						n := p.Mesh.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal %v (len=%.4f)", style, p.Material.Name, n, nLen)
						}
						uv := p.Mesh.UVs[i]
						if !martlIsFinite(float64(uv.X)) || !martlIsFinite(float64(uv.Y)) {
							t.Fatalf("%s part %s: non-finite UV %v", style, p.Material.Name, uv)
						}
					}
				}
			}
		}
	}
}

func TestMeshArtilleryValidationErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "ok.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "cannon", "-style", "howitzer"}},
		{"bad_ext", []string{"gen", "mesh", "cannon", "-style", "howitzer", "-o", filepath.Join(dir, "out.obj")}},
		{"bad_style", []string{"gen", "mesh", "cannon", "-o", validOut, "-style", "railgun"}},
		{"bad_width", []string{"gen", "mesh", "cannon", "-style", "howitzer", "-o", validOut, "-width", "0"}},
		{"bad_depth", []string{"gen", "mesh", "cannon", "-style", "howitzer", "-o", validOut, "-length", "-1"}},
		{"bad_height", []string{"gen", "mesh", "cannon", "-style", "howitzer", "-o", validOut, "-height", "0"}},
		{"bad_elev_neg", []string{"gen", "mesh", "cannon", "-style", "howitzer", "-o", validOut, "-elevation", "-1"}},
		{"bad_elev_high", []string{"gen", "mesh", "cannon", "-style", "howitzer", "-o", validOut, "-elevation", "70"}},
		{"extra_arg", []string{"gen", "mesh", "cannon", "-style", "howitzer", "-o", validOut, "extra"}},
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
