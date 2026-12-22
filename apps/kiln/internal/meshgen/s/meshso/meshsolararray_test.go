package meshso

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

func TestMeshSolarArrayStylesAndValidity(t *testing.T) {
	cases := []struct {
		name     string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		tilt     float64
		lit      bool
	}{
		{"ground_lit", mslraStyleGround, mslraMatMonocrystalline, 4.8, 2.6, 2.8, 32.0, true},
		{"ground_poly_unlit", mslraStyleGround, mslraMatPolycrystalline, 6.0, 3.2, 3.4, 45.0, false},
		{"orbital_lit", mslraStyleOrbital, mslraMatOrbitalGold, 10.5, 2.2, 2.4, 15.0, true},
		{"orbital_unlit", mslraStyleOrbital, mslraMatMonocrystalline, 8.0, 1.8, 2.0, -30.0, false},
		{"camp_lit", mslraStyleCamp, mslraMatTacticalMatte, 1.8, 0.9, 1.1, 38.0, true},
		{"camp_unlit", mslraStyleCamp, mslraMatPolycrystalline, 2.4, 1.1, 1.3, 25.0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := mslraOptions{
				Style:    tc.style,
				Width:    tc.width,
				Depth:    tc.depth,
				Height:   tc.height,
				Tilt:     tc.tilt,
				Material: tc.material,
				Lit:      tc.lit,
				Seed:     42,
			}
			built, rep, err := mslraBuild(opts)
			if err != nil {
				t.Fatalf("mslraBuild(%s) failed: %v", tc.name, err)
			}
			if rep.Style != tc.style {
				t.Fatalf("style = %q, want %q", rep.Style, tc.style)
			}
			if rep.Material != tc.material {
				t.Fatalf("material = %q, want %q", rep.Material, tc.material)
			}
			if rep.Submeshes != 9 {
				t.Fatalf("submeshes = %d, want 9 (materials=%v)", rep.Submeshes, rep.Materials)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("empty geometry: verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("asset not grounded on y=0: BoundsMin=%v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.25 {
				t.Fatalf("asset height too small: BoundsMax=%v", rep.BoundsMax)
			}

			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
			for _, part := range built.Drawables[0].Parts {
				m := part.Mesh
				if len(m.Positions) == 0 || len(m.Indices) == 0 || len(m.Indices)%3 != 0 {
					t.Fatalf("invalid part %s: pos=%d idx=%d", part.Material.Name, len(m.Positions), len(m.Indices))
				}
				if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) {
					t.Fatalf("mismatched attributes on %s: pos=%d norm=%d uv=%d",
						part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs))
				}
				for i, p := range m.Positions {
					if !mslraIsFinite(float64(p.X)) || !mslraIsFinite(float64(p.Y)) || !mslraIsFinite(float64(p.Z)) {
						t.Fatalf("non-finite position %d in %s: %+v", i, part.Material.Name, p)
					}
				}
				for i, n := range m.Normals {
					if !mslraIsFinite(float64(n.X)) || !mslraIsFinite(float64(n.Y)) || !mslraIsFinite(float64(n.Z)) {
						t.Fatalf("non-finite normal %d in %s: %+v", i, part.Material.Name, n)
					}
					l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(l-1.0) > 1e-2 {
						t.Fatalf("non-unit normal %d in %s: len=%v", i, part.Material.Name, l)
					}
				}
				for i, uv := range m.UVs {
					if !mslraIsFinite(float64(uv.X)) || !mslraIsFinite(float64(uv.Y)) {
						t.Fatalf("non-finite UV %d in %s: %+v", i, part.Material.Name, uv)
					}
				}
				vCount := uint32(len(m.Positions))
				for i, idx := range m.Indices {
					if idx >= vCount {
						t.Fatalf("index %d out of range (%d >= %d) in %s", i, idx, vCount, part.Material.Name)
					}
				}

				if part.Material.Name == "solar_led_charge" || part.Material.Name == "solar_led_status" {
					em := part.Material.Emissive
					hasEmissive := em.X > 0.1 || em.Y > 0.1 || em.Z > 0.1
					if tc.lit && !hasEmissive {
						t.Fatalf("expected emissive on %s when lit=true, got %+v", part.Material.Name, em)
					}
					if !tc.lit && hasEmissive {
						t.Fatalf("expected zero emissive on %s when lit=false, got %+v", part.Material.Name, em)
					}
				}
			}
		})
	}
}

func TestMeshSolarArrayTiltAndDeterminism(t *testing.T) {
	base := mslraOptions{
		Style:    mslraStyleGround,
		Width:    4.8,
		Depth:    2.6,
		Height:   2.8,
		Tilt:     12.0,
		Material: mslraMatMonocrystalline,
		Lit:      true,
		Seed:     99,
	}
	tilted := base
	tilted.Tilt = 58.0

	builtBase, _, err := mslraBuild(base)
	if err != nil {
		t.Fatalf("mslraBuild(base) failed: %v", err)
	}
	builtTilted, _, err := mslraBuild(tilted)
	if err != nil {
		t.Fatalf("mslraBuild(tilted) failed: %v", err)
	}

	var baseCells, tiltedCells []float32
	for _, p := range builtBase.Drawables[0].Parts {
		if p.Material.Name == "solar_cell" {
			for _, v := range p.Mesh.Positions {
				baseCells = append(baseCells, v.X, v.Y, v.Z)
			}
		}
	}
	for _, p := range builtTilted.Drawables[0].Parts {
		if p.Material.Name == "solar_cell" {
			for _, v := range p.Mesh.Positions {
				tiltedCells = append(tiltedCells, v.X, v.Y, v.Z)
			}
		}
	}
	if len(baseCells) == 0 || len(baseCells) != len(tiltedCells) {
		t.Fatalf("unexpected solar_cell vertex counts: %d vs %d", len(baseCells), len(tiltedCells))
	}
	moved := false
	for i := range baseCells {
		if math.Abs(float64(baseCells[i]-tiltedCells[i])) > 1e-2 {
			moved = true
			break
		}
	}
	if !moved {
		t.Fatalf("expected -tilt change to move solar_cell geometry")
	}

	// Verify byte-for-byte deterministic GLB output for identical options and seed.
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")
	if _, err := mslraWriteGLB(outA, base); err != nil {
		t.Fatalf("write a.glb: %v", err)
	}
	if _, err := mslraWriteGLB(outB, base); err != nil {
		t.Fatalf("write b.glb: %v", err)
	}
	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read a.glb: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read b.glb: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic GLB output: lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshSolarArrayCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOrbital := filepath.Join(dir, "orbital.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "solararray",
		"-style", "orbital",
		"-width", "9.6",
		"-depth", "2.1",
		"-height", "2.4",
		"-tilt", "20",
		"-material", "orbital-gold",
		"-lit=true",
		"-seed", "7",
		"-json",
		"-out", outOrbital,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsolararray orbital exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mslraResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOrbital ||
		doc.Style != "orbital" || doc.Material != "orbital-gold" ||
		doc.Submeshes != 9 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outOrbital)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 9 {
		t.Fatalf("expected 9 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for off-grid camp solar station with default material preset.
	outCamp := filepath.Join(dir, "camp.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "solararray",
		"-style", "camp",
		"-width", "1.8",
		"-depth", "0.9",
		"-height", "1.0",
		"-tilt", "40",
		"-out", outCamp,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsolararray camp exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCamp) ||
		!strings.Contains(stdout.String(), "style=camp") ||
		!strings.Contains(stdout.String(), "material=tactical-matte") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSolarArrayCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "solararray"},
		{"gen", "mesh", "solararray", "extra.glb", "-out", outPath},
		{"gen", "mesh", "solararray", "-style", "unknown", "-out", outPath},
		{"gen", "mesh", "solararray", "-material", "unknown", "-out", outPath},
		{"gen", "mesh", "solararray", "-width", "0.1", "-out", outPath},
		{"gen", "mesh", "solararray", "-width", "50", "-out", outPath},
		{"gen", "mesh", "solararray", "-depth", "0.1", "-out", outPath},
		{"gen", "mesh", "solararray", "-depth", "30", "-out", outPath},
		{"gen", "mesh", "solararray", "-height", "0.1", "-out", outPath},
		{"gen", "mesh", "solararray", "-height", "20", "-out", outPath},
		{"gen", "mesh", "solararray", "-tilt", "90", "-out", outPath},
		{"gen", "mesh", "solararray", "-tilt", "-90", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
