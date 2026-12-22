package meshra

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

func TestMeshRailgunAllStyles(t *testing.T) {
	styles := []string{"rifle", "naval", "tripod"}
	dir := t.TempDir()

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "railgun",
				"-style", style,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("style %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mrlgResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("style %s unmarshal json: %v\n%s", style, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("style %s unexpected doc: %+v", style, doc)
			}
			if !doc.HasEmissive || doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 5 {
				t.Fatalf("style %s insufficient geometry/materials: verts=%d tris=%d submeshes=%d emissive=%v",
					style, doc.Vertices, doc.Triangles, doc.Submeshes, doc.HasEmissive)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded on y=0: boundsMin=%v", style, doc.BoundsMin)
			}
			if doc.Depth <= doc.Width {
				t.Fatalf("style %s expected barrel length (depth=%.3f) > width (%.3f)", style, doc.Depth, doc.Width)
			}

			// Verify GLB parses cleanly and material count matches submeshes.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s material count mismatch: glb=%d report=%d", style, len(g.Materials), doc.Submeshes)
			}

			matNames := map[string]bool{}
			for _, m := range g.Materials {
				matNames[m.Name] = true
			}
			for _, reqMat := range []string{"railgun_gunmetal", "railgun_titanium", "railgun_copper", "railgun_emissive_cyan"} {
				if !matNames[reqMat] {
					t.Fatalf("style %s missing expected PBR material %q (got %v)", style, reqMat, matNames)
				}
			}

			// Validate internal built mesh integrity (finite positions, unit normals, valid UVs and indices).
			built, _, err := mrlgBuildModel(mrlgOptions{
				style:  style,
				charge: mrlgDefaultCharge,
				seed:   42,
			})
			if err != nil {
				t.Fatalf("mrlgBuildModel(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("style %s part %s malformed attribute lengths", style, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s invalid index count %d", style, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if !mrlgIsFinite(float64(pos.X)) || !mrlgIsFinite(float64(pos.Y)) || !mrlgIsFinite(float64(pos.Z)) {
							t.Fatalf("style %s non-finite vertex position %+v", style, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s non-unit normal %+v (len=%.4f)", style, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if !mrlgIsFinite(float64(uv.X)) || !mrlgIsFinite(float64(uv.Y)) {
							t.Fatalf("style %s non-finite UV %+v", style, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("style %s out-of-range index %d >= %d", style, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshRailgunFlagsAndDimensions(t *testing.T) {
	dir := t.TempDir()

	// Custom dimensions, elevation, coil count, charge=0 (no emissive), and plain text output.
	outCustom := filepath.Join(dir, "custom_naval.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "railgun",
		"-style", "naval",
		"-width", "4.0",
		"-depth", "10.0",
		"-height", "3.8",
		"-elevation", "25",
		"-coils", "14",
		"-charge", "0",
		"-seed", "7",
		"-o", outCustom,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("custom exit %d, stderr=%s", code, stderr.String())
	}
	plain := stdout.String()
	if !strings.Contains(plain, outCustom) || !strings.Contains(plain, "style=naval") || !strings.Contains(plain, "coils=14") || !strings.Contains(plain, "elevation=25.0deg") {
		t.Fatalf("unexpected plain output: %q", plain)
	}

	// Verify exact scaled dimensions and charge=0 via JSON mode.
	outJSON := filepath.Join(dir, "custom_tripod.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "mesh", "railgun",
		"-style", "tripod",
		"-width", "1.8",
		"-depth", "2.6",
		"-height", "1.5",
		"-elevation", "18",
		"-coils", "10",
		"-charge", "0",
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("json custom exit %d, stderr=%s", code, stderr.String())
	}
	var doc mrlgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -charge=0")
	}
	if math.Abs(doc.Width-1.8) > 1e-2 || math.Abs(doc.Depth-2.6) > 1e-2 || math.Abs(doc.Height-1.5) > 1e-2 {
		t.Fatalf("scaled dimensions mismatch: got w=%.4f d=%.4f h=%.4f", doc.Width, doc.Depth, doc.Height)
	}
	if doc.Coils != 10 || doc.Elevation != 18 {
		t.Fatalf("unexpected coils/elevation: %+v", doc)
	}
}

func TestMeshRailgunDeterminism(t *testing.T) {
	dir := t.TempDir()
	run := func(name, style, seed string) []byte {
		out := filepath.Join(dir, name+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "railgun",
			"-style", style,
			"-seed", seed,
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("run %s exit %d: %s", name, code, stderr.String())
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read %s: %v", out, err)
		}
		return b
	}

	for _, style := range []string{"rifle", "naval", "tripod"} {
		a := run(style+"_a", style, "101")
		b := run(style+"_b", style, "101")
		c := run(style+"_c", style, "202")
		if !bytes.Equal(a, b) {
			t.Fatalf("style %s: same seed produced different GLB bytes (%d vs %d)", style, len(a), len(b))
		}
		if bytes.Equal(a, c) {
			t.Fatalf("style %s: different seeds produced identical GLB bytes", style)
		}
	}
}

func TestMeshRailgunUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "railgun"},
		{"gen", "mesh", "railgun", "extra.glb", "-o", outPath},
		{"gen", "mesh", "railgun", "-style", "plasma", "-o", outPath},
		{"gen", "mesh", "railgun", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "railgun", "-depth", "-2", "-o", outPath},
		{"gen", "mesh", "railgun", "-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "railgun", "-elevation", "-20", "-o", outPath},
		{"gen", "mesh", "railgun", "-elevation", "75", "-o", outPath},
		{"gen", "mesh", "railgun", "-coils", "1", "-o", outPath},
		{"gen", "mesh", "railgun", "-coils", "25", "-o", outPath},
		{"gen", "mesh", "railgun", "-charge", "-0.1", "-o", outPath},
		{"gen", "mesh", "railgun", "-charge", "2.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
