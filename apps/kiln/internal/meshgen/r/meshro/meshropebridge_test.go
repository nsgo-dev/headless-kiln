package meshro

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

func TestMeshRopeBridgeAllStylesAndValidity(t *testing.T) {
	dir := t.TempDir()

	styles := []struct {
		name         string
		minSubmeshes int
		expectMat    string
	}{
		{"jungle", 5, "bridge_rope"},
		{"himalayan", 9, "bridge_flag_blue"},
		{"dungeon", 4, "bridge_brazier_glow"},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "ropebridge",
				"-style", tc.name,
				"-width", "12",
				"-depth", "1.8",
				"-height", "3.2",
				"-sag", "0.4",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh ropebridge %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mrpbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json for %s: %v\n%s", tc.name, err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Seed != 42 || doc.Damaged {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if doc.Vertices == 0 || doc.Triangles == 0 || doc.Planks < 10 ||
				doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("unexpected mesh stats for %s: planks=%d verts=%d tris=%d submeshes=%d mats=%v",
					tc.name, doc.Planks, doc.Vertices, doc.Triangles, doc.Submeshes, doc.Materials)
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
			spanX := doc.BoundsMax[0] - doc.BoundsMin[0]
			if spanX < 12.0 {
				t.Fatalf("%s X span %.2f < requested width 12.0", tc.name, spanX)
			}
			if doc.BoundsMax[1] < 3.2 {
				t.Fatalf("%s height %.2f < tower height 3.2", tc.name, doc.BoundsMax[1])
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

			// Verify mesh geometry validity directly via builder.
			built, _, err := mrpbBuild(mrpbOptions{
				Style:  tc.name,
				Width:  12,
				Depth:  1.8,
				Height: 3.2,
				Sag:    0.4,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mrpbBuild %s: %v", tc.name, err)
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
					for _, n := range part.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal %v (len=%v)", tc.name, part.Material.Name, n, nLen)
						}
					}
					for _, uv := range part.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("%s part %s has non-finite uv %v", tc.name, part.Material.Name, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshRopeBridgeSagDamagedAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Compare -sag 0.0 vs -sag 1.0: higher sag lowers mid-span deck and increases tower footing height.
	_, tautRep, err := mrpbBuild(mrpbOptions{
		Style:  "jungle",
		Width:  14,
		Depth:  2.0,
		Height: 3.5,
		Sag:    0.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("taut build: %v", err)
	}
	_, saggedRep, err := mrpbBuild(mrpbOptions{
		Style:  "jungle",
		Width:  14,
		Depth:  2.0,
		Height: 3.5,
		Sag:    1.0,
		Seed:   7,
	})
	if err != nil {
		t.Fatalf("sagged build: %v", err)
	}
	if saggedRep.BoundsMax[1] <= tautRep.BoundsMax[1] {
		t.Fatalf("expected sagged bridge total height (%.3f) > taut bridge height (%.3f)", saggedRep.BoundsMax[1], tautRep.BoundsMax[1])
	}

	// Compare intact vs -damaged: damaged bridge omits some planks.
	_, intactRep, err := mrpbBuild(mrpbOptions{
		Style:   "jungle",
		Width:   16,
		Depth:   1.8,
		Height:  3.2,
		Sag:     0.35,
		Damaged: false,
		Seed:    11,
	})
	if err != nil {
		t.Fatalf("intact build: %v", err)
	}
	_, damagedRep, err := mrpbBuild(mrpbOptions{
		Style:   "jungle",
		Width:   16,
		Depth:   1.8,
		Height:  3.2,
		Sag:     0.35,
		Damaged: true,
		Seed:    11,
	})
	if err != nil {
		t.Fatalf("damaged build: %v", err)
	}
	if damagedRep.Planks >= intactRep.Planks {
		t.Fatalf("expected damaged planks (%d) < intact planks (%d)", damagedRep.Planks, intactRep.Planks)
	}

	// Byte-for-byte determinism across repeated runs with the same seed.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "ropebridge",
			"-style", "himalayan",
			"-sag", "0.55",
			"-damaged",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("determinism run exit %d: %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=himalayan") || !strings.Contains(stdout.String(), "damaged=true") {
			t.Fatalf("unexpected text output: %s", stdout.String())
		}
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected deterministic byte-identical GLB output (%d vs %d bytes)", len(rawA), len(rawB))
	}
}

func TestMeshRopeBridgeErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_out", []string{"gen", "mesh", "ropebridge"}},
		{"extra_positional", []string{"gen", "mesh", "ropebridge", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "ropebridge", "-o", out, "-style", "bamboo"}},
		{"bad_width", []string{"gen", "mesh", "ropebridge", "-o", out, "-width", "0.5"}},
		{"bad_depth", []string{"gen", "mesh", "ropebridge", "-o", out, "-depth", "20"}},
		{"bad_height", []string{"gen", "mesh", "ropebridge", "-o", out, "-height", "0.1"}},
		{"bad_sag_neg", []string{"gen", "mesh", "ropebridge", "-o", out, "-sag", "-0.1"}},
		{"bad_sag_high", []string{"gen", "mesh", "ropebridge", "-o", out, "-sag", "1.5"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
