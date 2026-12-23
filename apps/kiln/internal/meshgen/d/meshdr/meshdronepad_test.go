package meshdr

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

func TestMeshDronePadStylesAndValidity(t *testing.T) {
	dir := t.TempDir()
	styles := []struct {
		name         string
		wantW, wantD float64
		wantH        float64
		minSubmeshes int
	}{
		{name: "charging", wantW: 3.2, wantD: 3.2, wantH: 0.32, minSubmeshes: 8},
		{name: "nest", wantW: 2.4, wantD: 2.4, wantH: 1.25, minSubmeshes: 8},
		{name: "cargo", wantW: 4.8, wantD: 4.8, wantH: 0.45, minSubmeshes: 7},
	}

	for _, tc := range styles {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "dronepad",
				"-style", tc.name,
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("gen mesh dronepad %s exit %d: stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mdrpResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Style != tc.name {
				t.Fatalf("unexpected result header: %+v", doc)
			}
			if math.Abs(doc.Width-tc.wantW) > 1e-6 || math.Abs(doc.Depth-tc.wantD) > 1e-6 || math.Abs(doc.Height-tc.wantH) > 1e-6 {
				t.Fatalf("style %s: got dims (%.2f, %.2f, %.2f), want (%.2f, %.2f, %.2f)",
					tc.name, doc.Width, doc.Depth, doc.Height, tc.wantW, tc.wantD, tc.wantH)
			}
			if !doc.Lights || !doc.HasEmissive {
				t.Fatalf("style %s: expected lights=true and hasEmissive=true, got lights=%v hasEmissive=%v", tc.name, doc.Lights, doc.HasEmissive)
			}
			if doc.Submeshes < tc.minSubmeshes || len(doc.Materials) != doc.Submeshes {
				t.Fatalf("style %s: got submeshes=%d materials=%v, want >= %d", tc.name, doc.Submeshes, doc.Materials, tc.minSubmeshes)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("style %s: empty geometry verts=%d tris=%d", tc.name, doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("style %s: expected grounded minY=0, got %v", tc.name, doc.BoundsMin[1])
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("style %s: invalid Y bounds min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", tc.name, err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("style %s: gltf materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify finite positions, unit normals, finite UVs, and valid triangle indices.
			built, _, err := mdrpBuild(mdrpOptions{
				Style:  tc.name,
				Width:  tc.wantW,
				Depth:  tc.wantD,
				Height: tc.wantH,
				Open:   mdrpDefaultOpen,
				Lights: true,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("mdrpBuild(%s): %v", tc.name, err)
			}
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
						t.Fatalf("style %s part %s: invalid counts pos=%d idx=%d", tc.name, part.Material.Name, len(m.Positions), len(m.Indices))
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
						t.Fatalf("style %s part %s: attribute mismatch", tc.name, part.Material.Name)
					}
					for i, p := range m.Positions {
						if math.IsNaN(float64(p.X)) || math.IsNaN(float64(p.Y)) || math.IsNaN(float64(p.Z)) ||
							math.IsInf(float64(p.X), 0) || math.IsInf(float64(p.Y), 0) || math.IsInf(float64(p.Z), 0) {
							t.Fatalf("style %s part %s: non-finite vertex %d: %+v", tc.name, part.Material.Name, i, p)
						}
						n := m.Normals[i]
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(nLen) || math.Abs(nLen-1.0) > 1e-2 {
							t.Fatalf("style %s part %s: non-unit normal %d: %+v (len=%v)", tc.name, part.Material.Name, i, n, nLen)
						}
						uv := m.UVs[i]
						if math.IsNaN(float64(uv.X)) || math.IsNaN(float64(uv.Y)) || math.IsInf(float64(uv.X), 0) || math.IsInf(float64(uv.Y), 0) {
							t.Fatalf("style %s part %s: non-finite UV %d: %+v", tc.name, part.Material.Name, i, uv)
						}
					}
					for _, idx := range m.Indices {
						if int(idx) >= len(m.Positions) {
							t.Fatalf("style %s part %s: index %d out of range %d", tc.name, part.Material.Name, idx, len(m.Positions))
						}
					}
				}
			}
		})
	}
}

func TestMeshDronePadFlagsDeterminismAndOptions(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical flags produce byte-identical GLB files.
	outA := filepath.Join(dir, "detA.glb")
	outB := filepath.Join(dir, "detB.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "dronepad",
			"-style", "charging",
			"-width", "4.0",
			"-depth", "3.6",
			"-height", "0.42",
			"-seed", "77",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh dronepad deterministic run exit %d: stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style=charging") {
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
		t.Fatalf("expected deterministic GLB output, got %d vs %d bytes with differences", len(bytesA), len(bytesB))
	}

	// Nest clamshell door open=1.0 produces a taller bounding box than open=0.0.
	_, repClosed, err := mdrpBuild(mdrpOptions{Style: "nest", Width: 2.4, Depth: 2.4, Height: 1.25, Open: 0.0, Lights: true, Seed: 1})
	if err != nil {
		t.Fatalf("build nest closed: %v", err)
	}
	_, repOpen, err := mdrpBuild(mdrpOptions{Style: "nest", Width: 2.4, Depth: 2.4, Height: 1.25, Open: 1.0, Lights: true, Seed: 1})
	if err != nil {
		t.Fatalf("build nest open: %v", err)
	}
	if repOpen.BoundsMax[1] <= repClosed.BoundsMax[1]+0.3 {
		t.Fatalf("expected open nest to be significantly taller than closed: openMaxY=%.3f closedMaxY=%.3f",
			repOpen.BoundsMax[1], repClosed.BoundsMax[1])
	}

	// Lights disabled clears HasEmissive.
	_, repDark, err := mdrpBuild(mdrpOptions{Style: "cargo", Width: 4.8, Depth: 4.8, Height: 0.45, Open: 0.35, Lights: false, Seed: 1})
	if err != nil {
		t.Fatalf("build cargo dark: %v", err)
	}
	if repDark.HasEmissive {
		t.Fatalf("expected HasEmissive=false when -lights=false")
	}
}

func TestMeshDronePadCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "dronepad"},
		{"gen", "mesh", "dronepad", "extra.glb", "-o", outPath},
		{"gen", "mesh", "dronepad", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "dronepad", "-width", "0", "-o", outPath},
		{"gen", "mesh", "dronepad", "-width", "-2", "-o", outPath},
		{"gen", "mesh", "dronepad", "-depth", "0", "-o", outPath},
		{"gen", "mesh", "dronepad", "-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "dronepad", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "dronepad", "-open", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
