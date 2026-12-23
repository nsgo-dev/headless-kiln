package meshsi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestMeshSignalsBoxStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		minMaterials int
	}{
		{name: "victorian", minMaterials: 8},
		{name: "industrial", minMaterials: 8},
		{name: "alpine", minMaterials: 8},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "signalsbox",
				"-style", tc.name,
				"-seed", "42",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh signalsbox %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc msgbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
				doc.Style != tc.name || doc.Lit ||
				doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minMaterials {
				t.Fatalf("unexpected doc for %s: %+v", tc.name, doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s not grounded at y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= msgbDefaultHeight {
				t.Fatalf("style %s unexpectedly short (expected roof/mast above eave height): bounds_max=%v", tc.name, doc.BoundsMax)
			}

			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed for %s: %v", tc.name, err)
			}
			if len(g.Materials) < tc.minMaterials {
				t.Fatalf("style %s expected >= %d materials, got %d", tc.name, tc.minMaterials, len(g.Materials))
			}

			// Verify mesh integrity directly from builder.
			built, _, err := msgbBuildScene(msgbOptions{
				Style:  tc.name,
				Width:  msgbDefaultWidth,
				Depth:  msgbDefaultDepth,
				Height: msgbDefaultHeight,
				Lit:    false,
				Seed:   42,
			})
			if err != nil {
				t.Fatalf("msgbBuildScene %s: %v", tc.name, err)
			}
			for _, dr := range built.Drawables {
				for _, p := range dr.Parts {
					nVerts := uint32(len(p.Mesh.Positions))
					if len(p.Mesh.Normals) != int(nVerts) || len(p.Mesh.UVs) != int(nVerts) {
						t.Fatalf("style %s part %s attribute length mismatch", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("style %s part %s indices not multiple of 3", tc.name, p.Material.Name)
					}
					for _, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("style %s part %s has non-finite position %v", tc.name, p.Material.Name, pos)
						}
					}
					for _, uv := range p.Mesh.UVs {
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) ||
							math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s has non-finite uv %v", tc.name, p.Material.Name, uv)
						}
					}
					for _, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("style %s part %s has non-unit normal %v (len=%v)", tc.name, p.Material.Name, n, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if idx >= nVerts {
							t.Fatalf("style %s part %s index %d out of range [0,%d)", tc.name, p.Material.Name, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshSignalsBoxLitToggle(t *testing.T) {
	for _, style := range []string{"victorian", "industrial", "alpine"} {
		t.Run(style, func(t *testing.T) {
			unlitBuilt, _, err := msgbBuildScene(msgbOptions{
				Style:  style,
				Width:  msgbDefaultWidth,
				Depth:  msgbDefaultDepth,
				Height: msgbDefaultHeight,
				Lit:    false,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("unlit build %s: %v", style, err)
			}
			litBuilt, _, err := msgbBuildScene(msgbOptions{
				Style:  style,
				Width:  msgbDefaultWidth,
				Depth:  msgbDefaultDepth,
				Height: msgbDefaultHeight,
				Lit:    true,
				Seed:   7,
			})
			if err != nil {
				t.Fatalf("lit build %s: %v", style, err)
			}

			var foundUnlitBlend, foundLitEmissive bool
			for _, p := range unlitBuilt.Drawables[0].Parts {
				if strings.Contains(p.Material.Name, "glass") {
					if p.Material.AlphaMode == render3d.AlphaBlend &&
						p.Material.Emissive.X == 0 && p.Material.Emissive.Y == 0 && p.Material.Emissive.Z == 0 {
						foundUnlitBlend = true
					}
				}
			}
			for _, p := range litBuilt.Drawables[0].Parts {
				if strings.Contains(p.Material.Name, "glass") {
					if p.Material.Emissive.X > 0.5 && p.Material.Emissive.Y > 0.5 {
						foundLitEmissive = true
					}
				}
			}
			if !foundUnlitBlend {
				t.Fatalf("style %s unlit expected alpha-blended non-emissive glass", style)
			}
			if !foundLitEmissive {
				t.Fatalf("style %s lit expected warm emissive glass", style)
			}
		})
	}
}

func TestMeshSignalsBoxFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Identical inputs must produce byte-identical GLBs.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "signalsbox",
			"-style", "victorian",
			"-width", "6.4",
			"-depth", "4.2",
			"-height", "6.8",
			"-lit",
			"-seed", "99",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh signalsbox run failed: code=%d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style=victorian") || !strings.Contains(stdout.String(), "lit=true") {
			t.Fatalf("unexpected text output: %s", stdout.String())
		}
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("determinism failed: GLB outputs differ (%d vs %d bytes)", len(bytesA), len(bytesB))
	}

	// Different seeds should vary lever angles in Victorian style.
	outSeed2 := filepath.Join(dir, "det_seed2.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "signalsbox",
		"-style", "victorian",
		"-width", "6.4",
		"-depth", "4.2",
		"-height", "6.8",
		"-lit",
		"-seed", "100",
		"-o", outSeed2,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh signalsbox seed 100 failed: code=%d stderr=%s", code, stderr.String())
	}
	bytesSeed2, err := os.ReadFile(outSeed2)
	if err != nil {
		t.Fatalf("read %s: %v", outSeed2, err)
	}
	if bytes.Equal(bytesA, bytesSeed2) {
		t.Fatalf("expected different seeds to produce distinct GLB bytes")
	}

	// Custom dimensions should scale overall bounding box.
	_, smallRes, err := msgbBuildScene(msgbOptions{Style: "alpine", Width: 4.0, Depth: 3.0, Height: 4.5, Seed: 1})
	if err != nil {
		t.Fatalf("small alpine: %v", err)
	}
	_, largeRes, err := msgbBuildScene(msgbOptions{Style: "alpine", Width: 8.0, Depth: 5.5, Height: 8.5, Seed: 1})
	if err != nil {
		t.Fatalf("large alpine: %v", err)
	}
	if largeRes.BoundsMax[1] <= smallRes.BoundsMax[1] ||
		(largeRes.BoundsMax[0]-largeRes.BoundsMin[0]) <= (smallRes.BoundsMax[0]-smallRes.BoundsMin[0]) {
		t.Fatalf("expected larger dimensions to expand bounds: small=%v..%v large=%v..%v",
			smallRes.BoundsMin, smallRes.BoundsMax, largeRes.BoundsMin, largeRes.BoundsMax)
	}
}

func TestMeshSignalsBoxErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{name: "missing_o", args: []string{"gen", "mesh", "signalsbox"}},
		{name: "bad_style", args: []string{"gen", "mesh", "signalsbox", "-o", out, "-style", "futuristic"}},
		{name: "zero_width", args: []string{"gen", "mesh", "signalsbox", "-o", out, "-width", "0"}},
		{name: "neg_depth", args: []string{"gen", "mesh", "signalsbox", "-o", out, "-depth", "-2"}},
		{name: "zero_height", args: []string{"gen", "mesh", "signalsbox", "-o", out, "-height", "0"}},
		{name: "extra_positional", args: []string{"gen", "mesh", "signalsbox", "-o", out, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
