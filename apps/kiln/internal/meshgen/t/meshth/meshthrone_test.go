package meshth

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

func TestMeshThronePresetsAndGeometry(t *testing.T) {
	presets := []string{"royal", "darklord", "stone", "baroque", "ice", "scifi"}
	dir := t.TempDir()

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mthrOptions{
				Preset:   preset,
				Scale:    1.0,
				Dais:     true,
				Canopy:   preset == "baroque",
				Braziers: preset == "stone",
				Seed:     42,
			}
			built, rep, err := mthrBuildModel(opts)
			if err != nil {
				t.Fatalf("mthrBuildModel(%s): %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 3 {
				t.Fatalf("preset %s: unexpected report counts: %+v", preset, rep)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset %s: expected grounded minY=0, got %v", preset, rep.BoundsMin[1])
			}
			if rep.BoundsMax[1] <= 1.5 {
				t.Fatalf("preset %s: expected tall throne height > 1.5m, got %v", preset, rep.BoundsMax[1])
			}

			// Validate every mesh part for finite coordinates, unit normals, and in-range indices.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid counts verts=%d idx=%d", preset, p.Material.Name, nVerts, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("preset %s part %s: attribute length mismatch", preset, p.Material.Name)
					}
					for i, v := range p.Mesh.Positions {
						if !mthrVec3Finite(v.X, v.Y, v.Z) {
							t.Fatalf("preset %s part %s vert %d not finite: %+v", preset, p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						if !mthrVec3Finite(n.X, n.Y, n.Z) {
							t.Fatalf("preset %s part %s normal %d not finite: %+v", preset, p.Material.Name, i, n)
						}
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %s normal %d not unit (len=%v)", preset, p.Material.Name, i, l)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("preset %s part %s index %d out of range (%d >= %d)", preset, p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}

			// Verify GLB export and loadability.
			outPath := filepath.Join(dir, preset+".glb")
			wrep, err := mthrWriteGLB(outPath, opts)
			if err != nil {
				t.Fatalf("mthrWriteGLB(%s): %v", preset, err)
			}
			data, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			g, err := gltf.Load(data, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(g.Materials) != wrep.Submeshes {
				t.Fatalf("preset %s: GLB materials=%d, want %d", preset, len(g.Materials), wrep.Submeshes)
			}
		})
	}
}

func TestMeshThroneFlagsAndScale(t *testing.T) {
	baseOpts := mthrOptions{
		Preset:   "royal",
		Scale:    1.0,
		Dais:     false,
		Canopy:   false,
		Braziers: false,
		Color:    "crimson",
		Seed:     7,
	}
	_, baseRep, err := mthrBuildModel(baseOpts)
	if err != nil {
		t.Fatalf("base build: %v", err)
	}

	// Enabling dais raises total height and adds throne_dais material.
	withDais := baseOpts
	withDais.Dais = true
	_, daisRep, err := mthrBuildModel(withDais)
	if err != nil {
		t.Fatalf("dais build: %v", err)
	}
	if daisRep.BoundsMax[1] <= baseRep.BoundsMax[1]+0.3 {
		t.Fatalf("expected dais to raise throne height: base=%.3f dais=%.3f", baseRep.BoundsMax[1], daisRep.BoundsMax[1])
	}
	if !mthrHasMat(daisRep.Materials, "throne_dais") {
		t.Fatalf("expected throne_dais material, got %v", daisRep.Materials)
	}

	// Enabling canopy increases overall height.
	withCanopy := withDais
	withCanopy.Canopy = true
	_, canopyRep, err := mthrBuildModel(withCanopy)
	if err != nil {
		t.Fatalf("canopy build: %v", err)
	}
	if canopyRep.BoundsMax[1] <= daisRep.BoundsMax[1]+0.5 {
		t.Fatalf("expected canopy to increase height: dais=%.3f canopy=%.3f", daisRep.BoundsMax[1], canopyRep.BoundsMax[1])
	}

	// Enabling braziers adds glowing flames material.
	withBraziers := withDais
	withBraziers.Braziers = true
	_, brazierRep, err := mthrBuildModel(withBraziers)
	if err != nil {
		t.Fatalf("braziers build: %v", err)
	}
	if !mthrHasMat(brazierRep.Materials, "throne_glow") {
		t.Fatalf("expected throne_glow material with braziers, got %v", brazierRep.Materials)
	}

	// Uniform scale doubles height while staying grounded on Y=0.
	scaled := baseOpts
	scaled.Scale = 2.0
	_, scaledRep, err := mthrBuildModel(scaled)
	if err != nil {
		t.Fatalf("scaled build: %v", err)
	}
	if math.Abs(scaledRep.BoundsMax[1]-baseRep.BoundsMax[1]*2.0) > 1e-4 {
		t.Fatalf("expected scaled height %.4f, got %.4f", baseRep.BoundsMax[1]*2.0, scaledRep.BoundsMax[1])
	}
	if math.Abs(scaledRep.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected scaled minY=0, got %v", scaledRep.BoundsMin[1])
	}

	// All theme colors build cleanly.
	for _, col := range []string{"crimson", "royal", "obsidian", "gold", "ice"} {
		cOpts := baseOpts
		cOpts.Color = col
		_, cRep, err := mthrBuildModel(cOpts)
		if err != nil {
			t.Fatalf("color %s build: %v", col, err)
		}
		if cRep.Color != col {
			t.Fatalf("color %s: got %q", col, cRep.Color)
		}
	}
}

func TestMeshThroneDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	opts := mthrOptions{
		Preset:   "darklord",
		Scale:    1.15,
		Dais:     true,
		Canopy:   true,
		Braziers: true,
		Color:    "obsidian",
		Seed:     99,
	}
	if _, err := mthrWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mthrWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}
	aBytes, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bBytes, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(aBytes, bBytes) {
		t.Fatalf("non-deterministic GLB output: len(A)=%d len(B)=%d", len(aBytes), len(bBytes))
	}
}

func TestMeshThroneCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRoyal := filepath.Join(dir, "royal.glb")

	// JSON run for royal throne with canopy and braziers.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "throne",
		"-preset", "royal",
		"-scale", "1.2",
		"-dais=true",
		"-canopy=true",
		"-braziers=true",
		"-color", "royal",
		"-seed", "11",
		"-json",
		"-out", outRoyal,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshthrone royal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mthrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRoyal ||
		doc.Preset != "royal" || doc.Color != "royal" || !doc.Dais || !doc.Canopy || !doc.Braziers ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	// Plain text run for baroque preset (defaults to canopy=true).
	outBaroque := filepath.Join(dir, "baroque.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "throne",
		"-preset", "baroque",
		"-out", outBaroque,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshthrone baroque exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBaroque) || !strings.Contains(stdout.String(), "preset=baroque") || !strings.Contains(stdout.String(), "canopy=true") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshThroneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "throne"},
		{"gen", "mesh", "throne", "extra.glb", "-out", outPath},
		{"gen", "mesh", "throne", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "throne", "-color", "magenta", "-out", outPath},
		{"gen", "mesh", "throne", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "throne", "-scale", "-1.5", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func mthrVec3Finite(x, y, z float32) bool {
	return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) &&
		!math.IsNaN(float64(y)) && !math.IsInf(float64(y), 0) &&
		!math.IsNaN(float64(z)) && !math.IsInf(float64(z), 0)
}

func mthrHasMat(mats []string, target string) bool {
	for _, m := range mats {
		if m == target {
			return true
		}
	}
	return false
}
