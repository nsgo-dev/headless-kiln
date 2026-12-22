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

func TestMeshCannonballAllPresets(t *testing.T) {
	presets := []struct {
		name        string
		minSubmesh  int
		wantShots   int
		wantEmissiv bool
	}{
		{name: "pyramid", minSubmesh: 3, wantShots: 14, wantEmissiv: false},
		{name: "triangular", minSubmesh: 4, wantShots: 10, wantEmissiv: false},
		{name: "chainshot", minSubmesh: 4, wantShots: 5, wantEmissiv: false},
		{name: "rack", minSubmesh: 4, wantShots: 6, wantEmissiv: false},
		{name: "mortar", minSubmesh: 4, wantShots: 3, wantEmissiv: false},
		{name: "hotshot", minSubmesh: 4, wantShots: 3, wantEmissiv: true},
	}

	dir := t.TempDir()
	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"gen", "mesh", "cannonball",
				"-preset", tc.name,
				"-layers", "3",
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("preset %s exit %d, stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mcnbResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath || doc.Preset != tc.name {
				t.Fatalf("unexpected doc header: %+v", doc)
			}
			if doc.ShotCount != tc.wantShots {
				t.Fatalf("preset %s shotCount=%d, want %d", tc.name, doc.ShotCount, tc.wantShots)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < tc.minSubmesh {
				t.Fatalf("preset %s geometry counts too small: verts=%d tris=%d submeshes=%d",
					tc.name, doc.Vertices, doc.Triangles, doc.Submeshes)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= doc.BoundsMin[1] {
				t.Fatalf("preset %s degenerate height: min=%v max=%v", tc.name, doc.BoundsMin, doc.BoundsMax)
			}

			// Verify GLB loads cleanly via gltf.Load.
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read glb: %v", err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load failed: %v", err)
			}
			if len(g.Materials) != doc.Submeshes {
				t.Fatalf("preset %s glb materials=%d, want %d", tc.name, len(g.Materials), doc.Submeshes)
			}

			// Verify mesh validity via direct builder inspection.
			built, _, err := mcnbBuildScene(mcnbOptions{
				preset: tc.name,
				scale:  1.0,
				layers: 3,
				frame:  true,
				glow:   tc.wantEmissiv,
				finish: doc.Finish,
				seed:   42,
			})
			if err != nil {
				t.Fatalf("mcnbBuildScene: %v", err)
			}
			hasEmissive := false
			for _, p := range built.Drawables[0].Parts {
				if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
					t.Fatalf("invalid part %s mesh counts", p.Material.Name)
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %s attribute length mismatch", p.Material.Name)
				}
				nVerts := uint32(len(p.Mesh.Positions))
				for _, idx := range p.Mesh.Indices {
					if idx >= nVerts {
						t.Fatalf("part %s index %d out of range [0,%d)", p.Material.Name, idx, nVerts)
					}
				}
				for _, pos := range p.Mesh.Positions {
					if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
						math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
						t.Fatalf("part %s non-finite vertex %v", p.Material.Name, pos)
					}
				}
				if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
					hasEmissive = true
				}
			}
			if hasEmissive != tc.wantEmissiv {
				t.Fatalf("preset %s hasEmissive=%v, want %v", tc.name, hasEmissive, tc.wantEmissiv)
			}
		})
	}
}

func TestMeshCannonballFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism check: identical flags produce byte-identical GLB files.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "cannonball",
			"-preset", "pyramid",
			"-layers", "4",
			"-finish", "rusted",
			"-scale", "1.25",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("determinism run failed (%d): %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "preset=pyramid") || !strings.Contains(stdout.String(), "finish=rusted") {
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
		t.Fatalf("expected byte-identical deterministic GLB outputs (lenA=%d, lenB=%d)", len(bytesA), len(bytesB))
	}

	// -frame=false removes oak/iron retaining frame on pyramid.
	_, repFramed, err := mcnbBuildScene(mcnbOptions{preset: "pyramid", scale: 1.0, layers: 2, frame: true, finish: "iron", seed: 1})
	if err != nil {
		t.Fatalf("framed build: %v", err)
	}
	_, repUnframed, err := mcnbBuildScene(mcnbOptions{preset: "pyramid", scale: 1.0, layers: 2, frame: false, finish: "iron", seed: 1})
	if err != nil {
		t.Fatalf("unframed build: %v", err)
	}
	if repUnframed.Submeshes >= repFramed.Submeshes {
		t.Fatalf("expected fewer submeshes with -frame=false: framed=%d unframed=%d", repFramed.Submeshes, repUnframed.Submeshes)
	}
	if repUnframed.ShotCount != 5 {
		t.Fatalf("2-layer square pyramid should have 5 shots, got %d", repUnframed.ShotCount)
	}

	// -scale 2.0 doubles height compared to -scale 1.0.
	_, repScale2, err := mcnbBuildScene(mcnbOptions{preset: "pyramid", scale: 2.0, layers: 2, frame: false, finish: "bronze", seed: 1})
	if err != nil {
		t.Fatalf("scale 2 build: %v", err)
	}
	ratio := repScale2.BoundsMax[1] / repUnframed.BoundsMax[1]
	if math.Abs(ratio-2.0) > 1e-3 {
		t.Fatalf("expected 2x height scaling, got ratio=%.6f", ratio)
	}

	// -glow enables emissive material on any finish/preset.
	builtGlow, _, err := mcnbBuildScene(mcnbOptions{preset: "mortar", scale: 1.0, layers: 3, frame: true, glow: true, finish: "iron", seed: 5})
	if err != nil {
		t.Fatalf("glow mortar build: %v", err)
	}
	shotEmissive := false
	for _, p := range builtGlow.Drawables[0].Parts {
		if p.Material.Name == "cannonball_shot" && p.Material.Emissive.X > 0 {
			shotEmissive = true
		}
	}
	if !shotEmissive {
		t.Fatalf("expected cannonball_shot emissive when -glow=true")
	}
}

func TestMeshCannonballCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "cannonball"},
		{"gen", "mesh", "cannonball", "extra.glb", "-out", outPath},
		{"gen", "mesh", "cannonball", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "cannonball", "-finish", "gold", "-out", outPath},
		{"gen", "mesh", "cannonball", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "cannonball", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "cannonball", "-layers", "1", "-out", outPath},
		{"gen", "mesh", "cannonball", "-layers", "5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
