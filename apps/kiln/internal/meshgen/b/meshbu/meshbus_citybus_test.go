package meshbu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCityBusAllStyles(t *testing.T) {
	dir := t.TempDir()
	styles := []string{"transit", "transit-doubledecker", "intercity-coach"}
	wantMats := []string{
		"citybus_body",
		"citybus_accent",
		"citybus_glass",
		"citybus_trim",
		"citybus_rubber",
		"citybus_metal",
		"citybus_roof_pod",
		"citybus_led_amber",
		"citybus_headlight",
		"citybus_taillight",
	}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "bus",
				"-o", outPath,
				"-style", style,
				"-seed", "19",
				"-json",
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh bus %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mctbsResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Vertices < 1000 || doc.Triangles < 600 || doc.Submeshes != len(wantMats) {
				t.Fatalf("unexpected geometry counts: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded bus (boundsMin[1]==0), got %v", doc.BoundsMin)
			}
			if doc.Width < 2.2 || doc.Depth < 9.5 || doc.Height < 2.8 {
				t.Fatalf("unexpected bus dimensions: w=%.3f h=%.3f d=%.3f", doc.Width, doc.Height, doc.Depth)
			}
			for _, m := range wantMats {
				if !slices.Contains(doc.Materials, m) {
					t.Fatalf("missing material %q in %v", m, doc.Materials)
				}
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB material count = %d, want %d", len(g.Materials), doc.Submeshes)
			}

			// Verify finite vertices, unit normals, and finite UVs on built geometry.
			built, _, err := mctbsBuild(mctbsOptions{
				Style: map[string]string{"transit": "transit", "transit-doubledecker": "doubledecker", "intercity-coach": "coach"}[style], // the builder has its own names
				Doors: false,
				Lit:   true,
				Seed:  19,
			})
			if err != nil {
				t.Fatalf("mctbsBuild(%s): %v", style, err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Positions) != len(p.Mesh.Normals) || len(p.Mesh.Positions) != len(p.Mesh.UVs) {
						t.Fatalf("part %s attribute length mismatch", p.Material.Name)
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("non-finite vertex in %s[%d]: %v", p.Material.Name, i, pos)
						}
						n := p.Mesh.Normals[i]
						nl := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nl-1.0) > 1e-3 {
							t.Fatalf("non-unit normal in %s[%d]: %v (len=%.5f)", p.Material.Name, i, n, nl)
						}
						uv := p.Mesh.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("non-finite UV in %s[%d]: %v", p.Material.Name, i, uv)
						}
					}
				}
			}
		})
	}
}

func TestMeshCityBusFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Verify -doors=true adds open doorway vestibule/handrail geometry and changes triangle count.
	builtClosed, repClosed, err := mctbsBuild(mctbsOptions{
		Style: "transit",
		Doors: false,
		Lit:   true,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mctbsBuild closed: %v", err)
	}
	builtOpen, repOpen, err := mctbsBuild(mctbsOptions{
		Style: "transit",
		Doors: true,
		Lit:   false,
		Seed:  7,
	})
	if err != nil {
		t.Fatalf("mctbsBuild open/unlit: %v", err)
	}
	if repOpen.Triangles <= repClosed.Triangles {
		t.Fatalf("expected more triangles with open doors vestibule/handrails: open=%d closed=%d", repOpen.Triangles, repClosed.Triangles)
	}
	for _, p := range builtOpen.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Fatalf("expected zero emissive when -lit=false on %s, got %v", p.Material.Name, p.Material.Emissive)
		}
	}
	emissiveCount := 0
	for _, p := range builtClosed.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			emissiveCount++
		}
	}
	if emissiveCount < 3 {
		t.Fatalf("expected at least 3 emissive materials (amber LED, headlights, taillights) when -lit=true, got %d", emissiveCount)
	}

	// Custom dimensions match reported bounds accurately.
	_, repSized, err := mctbsBuild(mctbsOptions{
		Style:  "doubledecker",
		Width:  2.70,
		Depth:  11.50,
		Height: 4.50,
		Doors:  true,
		Lit:    true,
		Seed:   11,
	})
	if err != nil {
		t.Fatalf("mctbsBuild sized: %v", err)
	}
	if math.Abs(repSized.Width-2.70) > 1e-3 || math.Abs(repSized.Depth-11.50) > 1e-3 || math.Abs(repSized.Height-4.50) > 1e-3 {
		t.Fatalf("sized bounds mismatch: got %.4fx%.4fx%.4f, want 2.70x4.50x11.50", repSized.Width, repSized.Height, repSized.Depth)
	}

	// Deterministic GLB output across runs for identical seed and flags.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "bus", "-o", out, "-style", "intercity-coach", "-doors", "-seed", "42"}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("deterministic run failed: %s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=intercity-coach") || !strings.Contains(stdout.String(), "doors=true") || !strings.Contains(stdout.String(), out) {
			t.Fatalf("unexpected plain stdout: %q", stdout.String())
		}
	}
	rawA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	rawB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("expected byte-identical deterministic GLB output for identical seed")
	}
}

func TestMeshCityBusValidationErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "bus", "-style", "transit"},
		{"gen", "mesh", "bus", "-style", "transit", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bus", "-style", "trolley", "-o", outPath},
		{"gen", "mesh", "bus", "-style", "transit", "-width", "1.0", "-o", outPath},
		{"gen", "mesh", "bus", "-style", "transit", "-width", "5.0", "-o", outPath},
		{"gen", "mesh", "bus", "-style", "transit", "-depth", "4.0", "-o", outPath},
		{"gen", "mesh", "bus", "-style", "transit", "-depth", "25.0", "-o", outPath},
		{"gen", "mesh", "bus", "-style", "transit", "-height", "1.5", "-o", outPath},
		{"gen", "mesh", "bus", "-style", "transit", "-height", "7.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
