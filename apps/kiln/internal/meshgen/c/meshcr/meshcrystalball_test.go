package meshcr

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

func TestMeshCrystalBallPresetsAndGeometry(t *testing.T) {
	presets := []struct {
		name          string
		defaultFinish string
		defaultRings  bool
		minSubmeshes  int
	}{
		{"oracle", "brass", false, 4},
		{"pedestal", "stone", true, 4},
		{"fortune", "brass", false, 6},
		{"gothic", "iron", false, 4},
		{"conduit", "brass", false, 4},
		{"tripod", "gold", false, 5},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "crystalball",
				"-preset", tc.name,
				"-seed", "7",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s failed with exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcrbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Finish != tc.defaultFinish || doc.Rings != tc.defaultRings {
				t.Fatalf("unexpected resolved options: preset=%q finish=%q rings=%t", doc.Preset, doc.Finish, doc.Rings)
			}
			if !doc.Glow || doc.Color != "violet" || doc.Scale != 1.0 {
				t.Fatalf("unexpected defaults: glow=%t color=%q scale=%v", doc.Glow, doc.Color, doc.Scale)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmeshes {
				t.Fatalf("unexpected mesh stats: verts=%d tris=%d submeshes=%d", doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected mesh grounded on y=0, got boundsMin=%v", doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("expected positive height, got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
			}

			// Verify GLB loads cleanly and every mesh primitive has valid indices and finite vertices/normals.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
			}

			built, _, err := mcrbBuild(mcrbOptions{
				preset: tc.name,
				scale:  1.0,
				glow:   true,
				color:  "violet",
				seed:   7,
			})
			if err != nil {
				t.Fatalf("mcrbBuild failed: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s: verts=%d indices=%d", p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("mismatched attribute counts in %s", p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite position at %d in %s: %v", i, p.Material.Name, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("non-unit normal at %d in %s: len=%v", i, p.Material.Name, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("index %d out of range [0,%d) in %s", idx, nVerts, p.Material.Name)
						}
					}
				}
			}
		})
	}
}

func TestMeshCrystalBallFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Test all colors and finishes.
	colors := []string{"violet", "cyan", "emerald", "amber", "crimson"}
	finishes := []string{"brass", "silver", "iron", "gold", "stone"}
	for i := range colors {
		out := filepath.Join(dir, colors[i]+"_"+finishes[i]+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "crystalball",
			"-preset", "oracle",
			"-color", colors[i],
			"-finish", finishes[i],
			"-scale", "1.5",
			"-rings",
			"-seed", "42",
			"-out", out,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("color=%s finish=%s failed (%d): %s", colors[i], finishes[i], code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "color="+colors[i]) ||
			!strings.Contains(stdout.String(), "finish="+finishes[i]) ||
			!strings.Contains(stdout.String(), "rings=true") {
			t.Fatalf("unexpected plain output: %q", stdout.String())
		}
	}

	// Verify -glow=false removes arcane_core submesh and reduces triangle count.
	_, repGlowOn, err := mcrbBuild(mcrbOptions{preset: "oracle", scale: 1, glow: true, color: "cyan", seed: 5})
	if err != nil {
		t.Fatalf("glow on: %v", err)
	}
	_, repGlowOff, err := mcrbBuild(mcrbOptions{preset: "oracle", scale: 1, glow: false, color: "cyan", seed: 5})
	if err != nil {
		t.Fatalf("glow off: %v", err)
	}
	if repGlowOff.Submeshes >= repGlowOn.Submeshes || repGlowOff.Triangles >= repGlowOn.Triangles {
		t.Fatalf("expected glow=false to omit arcane_core: on=%+v off=%+v", repGlowOn, repGlowOff)
	}

	// Verify -rings=true adds geometry and -rings=false disables pedestal default rings.
	_, repNoRings, err := mcrbBuild(mcrbOptions{preset: "pedestal", scale: 1, glow: true, color: "amber", rings: false, ringsSet: true, seed: 3})
	if err != nil {
		t.Fatalf("pedestal rings=false: %v", err)
	}
	_, repWithRings, err := mcrbBuild(mcrbOptions{preset: "pedestal", scale: 1, glow: true, color: "amber", rings: true, ringsSet: true, seed: 3})
	if err != nil {
		t.Fatalf("pedestal rings=true: %v", err)
	}
	if repWithRings.Triangles <= repNoRings.Triangles {
		t.Fatalf("expected rings=true to add triangles: without=%d with=%d", repNoRings.Triangles, repWithRings.Triangles)
	}

	// Verify -scale scales bounding box proportionally while keeping minY == 0.
	_, repScale1, err := mcrbBuild(mcrbOptions{preset: "tripod", scale: 1.0, glow: true, color: "emerald", seed: 9})
	if err != nil {
		t.Fatalf("scale 1: %v", err)
	}
	_, repScale2, err := mcrbBuild(mcrbOptions{preset: "tripod", scale: 2.5, glow: true, color: "emerald", seed: 9})
	if err != nil {
		t.Fatalf("scale 2.5: %v", err)
	}
	if math.Abs(repScale2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", repScale2.BoundsMin)
	}
	if math.Abs(repScale2.BoundsMax[1]-repScale1.BoundsMax[1]*2.5) > 1e-3 {
		t.Fatalf("scale mismatch: h1=%v h2=%v", repScale1.BoundsMax[1], repScale2.BoundsMax[1])
	}

	// Verify byte-for-byte determinism across identical runs.
	detA := filepath.Join(dir, "det_a.glb")
	detB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{detA, detB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "crystalball",
			"-preset", "fortune",
			"-color", "crimson",
			"-finish", "silver",
			"-rings",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
	}
	bytesA, err := os.ReadFile(detA)
	if err != nil {
		t.Fatalf("read detA: %v", err)
	}
	bytesB, err := os.ReadFile(detB)
	if err != nil {
		t.Fatalf("read detB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("expected identical GLB bytes for same seed/options (lenA=%d lenB=%d)", len(bytesA), len(bytesB))
	}
}

func TestMeshCrystalBallUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "crystalball"},
		{"gen", "mesh", "crystalball", "extra.glb", "-out", outPath},
		{"gen", "mesh", "crystalball", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "crystalball", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "crystalball", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "crystalball", "-color", "magenta", "-out", outPath},
		{"gen", "mesh", "crystalball", "-finish", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
