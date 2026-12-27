package meshpe

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPendulumTrapAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name     string
		wantMats int
	}{
		{name: "axe", wantMats: 4},
		{name: "scythe", wantMats: 4},
		{name: "flail", wantMats: 5},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "pendulumtrap",
				"-style", tc.name,
				"-width", "3.8",
				"-depth", "1.9",
				"-height", "4.5",
				"-swing", "28",
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("style %s failed (exit %d): stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mpdtResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Style != tc.name || doc.Submeshes != tc.wantMats || len(doc.Materials) != tc.wantMats {
				t.Fatalf("style=%s submeshes=%d mats=%v, want %d", doc.Style, doc.Submeshes, doc.Materials, tc.wantMats)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("style %s not grounded on y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] < 3.5 {
				t.Fatalf("style %s unexpectedly short: bounds_max=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != tc.wantMats {
				t.Fatalf("gltf materials = %d, want %d", len(g.Materials), tc.wantMats)
			}

			// Verify mesh validity via mpdtBuildScene.
			built, _, err := mpdtBuildScene(mpdtOptions{
				Style:  tc.name,
				Width:  3.8,
				Depth:  1.9,
				Height: 4.5,
				Swing:  28,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("mpdtBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("part %s attribute length mismatch", p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("part %s invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("part %s has non-finite position %v", p.Material.Name, pos)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %s non-unit normal %v (len=%v)", p.Material.Name, n, l)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("part %s has non-finite uv %v", p.Material.Name, uv)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshPendulumTrapSwingPoseAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "pendulumtrap",
			"-style", "axe",
			"-swing", "35",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=axe") || !strings.Contains(stdout.String(), "swing=35.0deg") {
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
		t.Fatalf("identical runs produced different GLB bytes (%d vs %d)", len(bytesA), len(bytesB))
	}

	// Verify -swing visibly poses the pendulum steel blade/spikes in X.
	mpdtSteelCentroidX := func(style string, swing float64) float64 {
		built, _, err := mpdtBuildScene(mpdtOptions{
			Style:  style,
			Width:  mpdtDefaultWidth,
			Depth:  mpdtDefaultDepth,
			Height: mpdtDefaultHeight,
			Swing:  swing,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("mpdtBuildScene(%s, %.1f): %v", style, swing, err)
		}
		for _, p := range built.Drawables[0].Parts {
			if p.Material.Name == "pendulumtrap_steel" {
				var sumX float64
				for _, v := range p.Mesh.Positions {
					sumX += float64(v.X)
				}
				return sumX / float64(len(p.Mesh.Positions))
			}
		}
		t.Fatalf("steel part not found for %s", style)
		return 0
	}

	for _, style := range []string{"axe", "flail"} {
		cxPos := mpdtSteelCentroidX(style, 40)
		cxNeg := mpdtSteelCentroidX(style, -40)
		if math.Abs(cxPos-cxNeg) < 0.8 {
			t.Fatalf("style %s swing did not pose pendulum noticeably: +40deg cx=%.3f, -40deg cx=%.3f", style, cxPos, cxNeg)
		}
	}
}

func TestMeshPendulumTrapUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "pendulumtrap"},
		{"gen", "mesh", "pendulumtrap", "extra.glb", "-o", outPath},
		{"gen", "mesh", "pendulumtrap", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "pendulumtrap", "-width", "0", "-o", outPath},
		{"gen", "mesh", "pendulumtrap", "-depth", "-1", "-o", outPath},
		{"gen", "mesh", "pendulumtrap", "-height", "0", "-o", outPath},
		{"gen", "mesh", "pendulumtrap", "-swing", "80", "-o", outPath},
		{"gen", "mesh", "pendulumtrap", "-swing", "-80", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestMeshPendulumTrapClearsItsFrame holds every style to a default swing that stays out of the frame at any width, and to a warning for one that does not.
func TestMeshPendulumTrapClearsItsFrame(t *testing.T) {
	run := func(args ...string) mpdtResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args = append([]string{"gen", "mesh", "pendulumtrap", "-json", "-o", filepath.Join(t.TempDir(), "p.glb")}, args...)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr.String())
		}
		var doc mpdtResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	for _, style := range []string{"axe", "scythe", "flail"} {
		for _, width := range []string{"2.6", "3.6", "6"} {
			if doc := run("-style", style, "-width", width); doc.ClearSwing < mpdtDefaultSwing || len(doc.Diagnostics) != 0 {
				t.Errorf("%s, %s m wide: clear up to %v degrees, diagnostics %v", style, width, doc.ClearSwing, doc.Diagnostics)
			}
		}
		if doc := run("-style", style, "-swing", "-60"); doc.ClearSwing > 45 || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodePartsIntersect {
			t.Errorf("%s at -60 degrees: clear up to %v degrees, diagnostics %v", style, doc.ClearSwing, doc.Diagnostics)
		}
	}
}
