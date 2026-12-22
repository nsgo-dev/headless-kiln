package meshj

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

func TestMeshJetpackPresetsAndValidity(t *testing.T) {
	presets := []struct {
		name         string
		minSubmeshes int
	}{
		{"scifi", 5},
		{"retro", 5},
		{"bounty", 5},
		{"winged", 5},
		{"steampunk", 5},
		{"rack", 6},
	}

	for _, tc := range presets {
		t.Run(tc.name, func(t *testing.T) {
			built, rep, err := mjtpBuild(mjtpOptions{
				preset: tc.name,
				finish: mjtpDefaultFinishForPreset(tc.name),
				scale:  1.0,
				wings:  false,
				glow:   true,
				seed:   7,
			})
			if err != nil {
				t.Fatalf("mjtpBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty mesh for %s: %+v", tc.name, rep)
			}
			if rep.Submeshes < tc.minSubmeshes {
				t.Fatalf("%s: got %d submeshes, want >= %d", tc.name, rep.Submeshes, tc.minSubmeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("%s: not grounded on Y=0, boundsMin=%v", tc.name, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.4 {
				t.Fatalf("%s: unexpectedly short height %v", tc.name, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("%s part %s: mismatched attribute lengths", tc.name, p.Material.Name)
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("%s part %s: invalid index count %d", tc.name, p.Material.Name, len(p.Mesh.Indices))
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsNaN(float64(pos.Y)) || math.IsNaN(float64(pos.Z)) ||
							math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Y), 0) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("%s part %s: non-finite position at %d: %v", tc.name, p.Material.Name, i, pos)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s: non-unit normal at %d: len=%v", tc.name, p.Material.Name, i, l)
						}
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("%s part %s: index %d out of range %d", tc.name, p.Material.Name, idx, nPos)
						}
					}
				}
			}
		})
	}
}

func TestMeshJetpackFlagsAndFinishes(t *testing.T) {
	// Wings flag adds wing geometry and increases X span.
	_, baseRep, err := mjtpBuild(mjtpOptions{preset: "scifi", finish: "tactical", scale: 1.0, wings: false, glow: true, seed: 1})
	if err != nil {
		t.Fatalf("base build: %v", err)
	}
	_, wingRep, err := mjtpBuild(mjtpOptions{preset: "scifi", finish: "tactical", scale: 1.0, wings: true, glow: true, seed: 1})
	if err != nil {
		t.Fatalf("wing build: %v", err)
	}
	if wingRep.Triangles <= baseRep.Triangles || wingRep.BoundsMax[0] <= baseRep.BoundsMax[0] {
		t.Fatalf("expected -wings to add triangles and width: base=%+v wing=%+v", baseRep, wingRep)
	}

	// Glow flag toggles emissive submesh.
	_, noGlowRep, err := mjtpBuild(mjtpOptions{preset: "scifi", finish: "tactical", scale: 1.0, wings: false, glow: false, seed: 1})
	if err != nil {
		t.Fatalf("no-glow build: %v", err)
	}
	if noGlowRep.Submeshes != baseRep.Submeshes-1 {
		t.Fatalf("expected -glow=false to omit glow submesh: base=%d noGlow=%d", baseRep.Submeshes, noGlowRep.Submeshes)
	}

	// Scale flag scales height proportionally while keeping Y=0 grounding.
	_, scaledRep, err := mjtpBuild(mjtpOptions{preset: "bounty", finish: "bounty", scale: 2.0, wings: false, glow: true, seed: 3})
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	_, unscaledRep, err := mjtpBuild(mjtpOptions{preset: "bounty", finish: "bounty", scale: 1.0, wings: false, glow: true, seed: 3})
	if err != nil {
		t.Fatalf("unscaled build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scaled mesh not grounded: %v", scaledRep.BoundsMin)
	}
	if math.Abs(scaledRep.BoundsMax[1]-unscaledRep.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale mismatch: unscaled=%v scaled=%v", unscaledRep.BoundsMax[1], scaledRep.BoundsMax[1])
	}

	// All finishes build cleanly.
	for _, fin := range []string{"chrome", "tactical", "bounty", "brass", "arctic"} {
		if _, _, err := mjtpBuild(mjtpOptions{preset: "scifi", finish: fin, scale: 1.0, glow: true, seed: 2}); err != nil {
			t.Fatalf("finish %s failed: %v", fin, err)
		}
	}
}

func TestMeshJetpackDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mjtpOptions{
		preset: "rack",
		finish: "arctic",
		scale:  1.25,
		wings:  true,
		glow:   true,
		seed:   42,
	}
	if _, err := mjtpWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mjtpWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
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
		t.Fatalf("expected byte-identical GLB output for identical seed/options")
	}
}

func TestMeshJetpackCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "jetpack.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "jetpack",
		"-preset", "bounty",
		"-finish", "bounty",
		"-scale", "1.1",
		"-wings=true",
		"-glow=true",
		"-seed", "9",
		"-json",
		"-out", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshjetpack exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mjtpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath ||
		doc.Preset != "bounty" || doc.Finish != "bounty" || !doc.Wings || !doc.Glow ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin[1]=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for steampunk preset.
	outSteam := filepath.Join(dir, "steampunk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "jetpack",
		"-preset", "steampunk",
		"-out", outSteam,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshjetpack steampunk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSteam) || !strings.Contains(stdout.String(), "preset=steampunk") || !strings.Contains(stdout.String(), "finish=brass") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshJetpackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "jetpack"},
		{"gen", "mesh", "jetpack", "extra.glb", "-out", outPath},
		{"gen", "mesh", "jetpack", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "jetpack", "-finish", "wood", "-out", outPath},
		{"gen", "mesh", "jetpack", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "jetpack", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
