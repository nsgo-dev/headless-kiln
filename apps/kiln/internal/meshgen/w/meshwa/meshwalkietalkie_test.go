package meshwa

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMeshWalkieTalkieAllPresets(t *testing.T) {
	dir := t.TempDir()
	presets := []struct {
		name      string
		wantColor string
		wantMats  int
	}{
		{name: "tactical", wantColor: "black", wantMats: 6},
		{name: "retro", wantColor: "retro", wantMats: 6},
		{name: "manpack", wantColor: "olive", wantMats: 6},
		{name: "firefighter", wantColor: "yellow", wantMats: 6},
		{name: "scifi", wantColor: "scifi", wantMats: 6},
		{name: "charger", wantColor: "black", wantMats: 7},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "walkietalkie",
				"-preset", tc.name,
				"-seed", "42",
				"-json",
				"-out", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("preset %s failed (exit %d): stderr=%s stdout=%s", tc.name, code, stderr.String(), stdout.String())
			}

			var doc mwktResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
				t.Fatalf("unexpected header: %+v", doc)
			}
			if doc.Preset != tc.name || doc.Color != tc.wantColor || doc.Submeshes != tc.wantMats {
				t.Fatalf("preset=%s color=%s submeshes=%d, want preset=%s color=%s submeshes=%d",
					doc.Preset, doc.Color, doc.Submeshes, tc.name, tc.wantColor, tc.wantMats)
			}
			if doc.Vertices <= 0 || doc.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", doc.Vertices, doc.Triangles)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset %s not grounded on y=0: bounds_min=%v", tc.name, doc.BoundsMin)
			}
			if doc.BoundsMax[1] <= 0.1 {
				t.Fatalf("preset %s unexpectedly flat: bounds_max=%v", tc.name, doc.BoundsMax)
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

			// Verify mesh validity via mwktBuildScene.
			built, _, err := mwktBuildScene(mwktOptions{
				Preset:  tc.name,
				Scale:   1.0,
				Antenna: 1.0,
				Clip:    true,
				Screen:  true,
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mwktBuildScene: %v", err)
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

func TestMeshWalkieTalkieFlagsAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	// Determinism: identical options produce byte-identical GLB.
	outA := filepath.Join(dir, "det_a.glb")
	outB := filepath.Join(dir, "det_b.glb")
	for _, out := range []string{outA, outB} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{
			"gen", "mesh", "walkietalkie",
			"-preset", "tactical",
			"-scale", "1.5",
			"-antenna", "1.4",
			"-color", "olive",
			"-seed", "99",
			"-out", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("run failed: exit %d stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "color=olive") {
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
		t.Fatalf("expected deterministic byte-identical GLBs for same seed")
	}

	// Antenna multiplier changes height.
	_, repShort, err := mwktBuildScene(mwktOptions{Preset: "tactical", Scale: 1, Antenna: 0.5, Clip: true, Screen: true, Seed: 1})
	if err != nil {
		t.Fatalf("short antenna: %v", err)
	}
	_, repTall, err := mwktBuildScene(mwktOptions{Preset: "tactical", Scale: 1, Antenna: 2.0, Clip: true, Screen: true, Seed: 1})
	if err != nil {
		t.Fatalf("tall antenna: %v", err)
	}
	if repTall.BoundsMax[1] <= repShort.BoundsMax[1]+0.15 {
		t.Fatalf("expected -antenna 2.0 taller than 0.5: tall=%.3f short=%.3f", repTall.BoundsMax[1], repShort.BoundsMax[1])
	}

	// Scale multiplies bounds proportionally.
	_, repScaled, err := mwktBuildScene(mwktOptions{Preset: "tactical", Scale: 2.5, Antenna: 1.0, Clip: true, Screen: true, Seed: 1})
	if err != nil {
		t.Fatalf("scaled: %v", err)
	}
	_, repUnit, err := mwktBuildScene(mwktOptions{Preset: "tactical", Scale: 1.0, Antenna: 1.0, Clip: true, Screen: true, Seed: 1})
	if err != nil {
		t.Fatalf("unit: %v", err)
	}
	if math.Abs(repScaled.BoundsMax[1]-repUnit.BoundsMax[1]*2.5) > 1e-4 {
		t.Fatalf("scale height mismatch: scaled=%.4f unit=%.4f", repScaled.BoundsMax[1], repUnit.BoundsMax[1])
	}

	// Clip toggle changes vertex count.
	_, repNoClip, err := mwktBuildScene(mwktOptions{Preset: "firefighter", Scale: 1, Antenna: 1, Clip: false, Screen: true, Seed: 1})
	if err != nil {
		t.Fatalf("no clip: %v", err)
	}
	_, repWithClip, err := mwktBuildScene(mwktOptions{Preset: "firefighter", Scale: 1, Antenna: 1, Clip: true, Screen: true, Seed: 1})
	if err != nil {
		t.Fatalf("with clip: %v", err)
	}
	if repWithClip.Vertices <= repNoClip.Vertices {
		t.Fatalf("expected -clip=true to add geometry: with=%d without=%d", repWithClip.Vertices, repNoClip.Vertices)
	}

	// Screen toggle disables emissive glow when false.
	builtLit, _, err := mwktBuildScene(mwktOptions{Preset: "scifi", Scale: 1, Antenna: 1, Clip: true, Screen: true, Seed: 1})
	if err != nil {
		t.Fatalf("lit: %v", err)
	}
	builtDark, _, err := mwktBuildScene(mwktOptions{Preset: "scifi", Scale: 1, Antenna: 1, Clip: true, Screen: false, Seed: 1})
	if err != nil {
		t.Fatalf("dark: %v", err)
	}
	findEmissive := func(b *scenemodel.Built, name string) float32 {
		for _, d := range b.Drawables {
			for _, p := range d.Parts {
				if p.Material.Name == name {
					return p.Material.Emissive.X + p.Material.Emissive.Y + p.Material.Emissive.Z
				}
			}
		}
		return -1
	}
	if findEmissive(builtLit, "walkietalkie_screen") <= 0 || findEmissive(builtLit, "walkietalkie_led") <= 0 {
		t.Fatalf("expected emissive screen and LED when -screen=true")
	}
	if findEmissive(builtDark, "walkietalkie_screen") != 0 || findEmissive(builtDark, "walkietalkie_led") != 0 {
		t.Fatalf("expected zero emissive screen and LED when -screen=false")
	}
}

func TestMeshWalkieTalkieCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "walkietalkie"},
		{"gen", "mesh", "walkietalkie", "extra.glb", "-out", outPath},
		{"gen", "mesh", "walkietalkie", "-preset", "invalid", "-out", outPath},
		{"gen", "mesh", "walkietalkie", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "walkietalkie", "-scale", "-2", "-out", outPath},
		{"gen", "mesh", "walkietalkie", "-antenna", "0.4", "-out", outPath},
		{"gen", "mesh", "walkietalkie", "-antenna", "2.1", "-out", outPath},
		{"gen", "mesh", "walkietalkie", "-color", "neonpink", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
