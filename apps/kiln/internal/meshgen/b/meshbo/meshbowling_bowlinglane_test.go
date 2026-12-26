package meshbo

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

func TestMeshBowlingLaneAllStylesAndMeshValidity(t *testing.T) {
	styles := []struct {
		name         string
		minMaterials int
	}{
		{"retro", 12},
		{"cosmic-alley", 12},
		{"vintage", 12},
	}

	dir := t.TempDir()
	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "bowling",
				"-style", tc.name,
				"-pins", "10",
				"-balls", "4",
				"-lit=true",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh bowling %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mbwlnResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Pins != 10 || doc.Balls != 4 || !doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Submeshes < tc.minMaterials {
				t.Fatalf("style %s: got %d submeshes, want >= %d (%v)", tc.name, doc.Submeshes, tc.minMaterials, doc.Materials)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded boundsMin.Y=0, got %v", tc.name, doc.BoundsMin)
			}
			if math.Abs(doc.BoundsMax[1]-mbwlnDefaultHeight) > 0.05 {
				t.Fatalf("style %s: expected maxY near %.2f, got %.4f", tc.name, mbwlnDefaultHeight, doc.BoundsMax[1])
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("GLB materials=%d, report submeshes=%d", len(g.Materials), doc.Submeshes)
			}

			// Validate built mesh geometry directly: finite positions/UVs, unit normals, valid indices.
			built, _, err := mbwlnBuildScene(mbwlnOptions{
				Style:  map[string]string{"retro": "retro", "cosmic-alley": "cosmic", "vintage": "vintage"}[tc.name], // the builder has its own names
				Width:  mbwlnDefaultWidth,
				Depth:  mbwlnDefaultDepth,
				Height: mbwlnDefaultHeight,
				Pins:   10,
				Balls:  4,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("mbwlnBuildScene: %v", err)
			}
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if nVerts == 0 || len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s: index %d out of range (%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s: non-finite position at %d", tc.name, p.Material.Name, i)
						}
					}
					for i, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV at %d", tc.name, p.Material.Name, i)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("style %s part %s: non-unit normal at %d (len=%v)", tc.name, p.Material.Name, i, l)
						}
					}
				}
			}
		})
	}
}

func TestMeshBowlingLaneVariationsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: two runs with identical flags and seed must produce identical GLB bytes.
	outA := filepath.Join(dir, "retro_a.glb")
	outB := filepath.Join(dir, "retro_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "bowling", "-style", "retro", "-pins", "10", "-balls", "6", "-seed", "42", "-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=retro") || !strings.Contains(stdout.String(), "pins=10") {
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
		t.Fatalf("expected byte-for-byte deterministic GLB output")
	}

	// Pin count variations: 0 < 5 < 10 pins in vertex count.
	baseOpts := mbwlnOptions{
		Style:  "retro",
		Width:  mbwlnDefaultWidth,
		Depth:  mbwlnDefaultDepth,
		Height: mbwlnDefaultHeight,
		Pins:   0,
		Balls:  4,
		Lit:    true,
		Seed:   1,
	}
	_, repPins0, err := mbwlnBuildScene(baseOpts)
	if err != nil {
		t.Fatalf("pins=0: %v", err)
	}
	optsPins5 := baseOpts
	optsPins5.Pins = 5
	_, repPins5, err := mbwlnBuildScene(optsPins5)
	if err != nil {
		t.Fatalf("pins=5: %v", err)
	}
	optsPins10 := baseOpts
	optsPins10.Pins = 10
	_, repPins10, err := mbwlnBuildScene(optsPins10)
	if err != nil {
		t.Fatalf("pins=10: %v", err)
	}
	if !(repPins0.Vertices < repPins5.Vertices && repPins5.Vertices < repPins10.Vertices) {
		t.Fatalf("expected vertices to grow with pins: 0=%d 5=%d 10=%d", repPins0.Vertices, repPins5.Vertices, repPins10.Vertices)
	}

	// Ball count variations: 0 < 4 < 8 balls in vertex count.
	optsBalls0 := optsPins10
	optsBalls0.Balls = 0
	_, repBalls0, err := mbwlnBuildScene(optsBalls0)
	if err != nil {
		t.Fatalf("balls=0: %v", err)
	}
	optsBalls8 := optsPins10
	optsBalls8.Balls = 8
	_, repBalls8, err := mbwlnBuildScene(optsBalls8)
	if err != nil {
		t.Fatalf("balls=8: %v", err)
	}
	if !(repBalls0.Vertices < repPins10.Vertices && repPins10.Vertices < repBalls8.Vertices) {
		t.Fatalf("expected vertices to grow with balls: 0=%d 4=%d 8=%d", repBalls0.Vertices, repPins10.Vertices, repBalls8.Vertices)
	}

	// Lit vs unlit material emissive toggle on cosmic style.
	cosmicLitOpts := mbwlnOptions{
		Style:  "cosmic",
		Width:  2.2,
		Depth:  9.0,
		Height: 2.8,
		Pins:   10,
		Balls:  4,
		Lit:    true,
		Seed:   3,
	}
	builtLit, repLit, err := mbwlnBuildScene(cosmicLitOpts)
	if err != nil {
		t.Fatalf("cosmic lit: %v", err)
	}
	cosmicUnlitOpts := cosmicLitOpts
	cosmicUnlitOpts.Lit = false
	builtUnlit, _, err := mbwlnBuildScene(cosmicUnlitOpts)
	if err != nil {
		t.Fatalf("cosmic unlit: %v", err)
	}

	if math.Abs(repLit.BoundsMin[1]) > 1e-4 {
		t.Fatalf("cosmic custom dimensions not grounded: %v", repLit.BoundsMin)
	}
	if math.Abs(repLit.BoundsMax[1]-2.8) > 0.05 {
		t.Fatalf("expected custom height ~2.8, got %.4f", repLit.BoundsMax[1])
	}

	litEmissiveCount := 0
	for _, p := range builtLit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			litEmissiveCount++
		}
	}
	unlitEmissiveCount := 0
	for _, p := range builtUnlit.Drawables[0].Parts {
		if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
			unlitEmissiveCount++
		}
	}
	if litEmissiveCount == 0 {
		t.Fatalf("expected emissive materials when -lit=true")
	}
	if unlitEmissiveCount != 0 {
		t.Fatalf("expected zero emissive materials when -lit=false, got %d", unlitEmissiveCount)
	}
}

func TestMeshBowlingLaneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bowling", "-style", "retro"},
		{"gen", "mesh", "bowling", "-style", "retro", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bowling", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "bowling", "-style", "retro", "-width", "0", "-o", outPath},
		{"gen", "mesh", "bowling", "-style", "retro", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "bowling", "-style", "retro", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "bowling", "-style", "retro", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "bowling", "-style", "retro", "-pins", "-1", "-o", outPath},
		{"gen", "mesh", "bowling", "-style", "retro", "-pins", "11", "-o", outPath},
		{"gen", "mesh", "bowling", "-style", "retro", "-balls", "-1", "-o", outPath},
		{"gen", "mesh", "bowling", "-style", "retro", "-balls", "9", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
