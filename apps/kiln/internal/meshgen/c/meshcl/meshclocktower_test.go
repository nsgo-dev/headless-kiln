package meshcl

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

func TestMeshClockTowerAllPresetsAndMeshValidity(t *testing.T) {
	for _, preset := range mcltPresets() {
		t.Run(preset, func(t *testing.T) {
			opts := mcltOptions{
				Preset: preset,
				Finish: mcltDefaultFinishForPreset(preset),
				Scale:  1.0,
				Hour:   3,
				Minute: 45,
				Lit:    true,
				Bell:   true,
				Seed:   42,
			}
			built, rep, err := mcltBuildClockTower(opts)
			if err != nil {
				t.Fatalf("mcltBuildClockTower(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected positive geometry, got verts=%d tris=%d", rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes != 6 {
				t.Fatalf("expected 6 material submeshes with bell=true, got %d (%v)", rep.Submeshes, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("expected grounded boundsMin.Y=0, got %v", rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 10.0 {
				t.Fatalf("expected tall clock tower landmark (>10m), got height=%.2f", rep.BoundsMax[1])
			}

			// Validate every part's vertex/normal/UV/index integrity.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nVerts := len(p.Mesh.Positions)
					if nVerts == 0 {
						t.Fatalf("empty part %q", p.Material.Name)
					}
					if len(p.Mesh.Normals) != nVerts || len(p.Mesh.UVs) != nVerts {
						t.Fatalf("part %q attribute count mismatch: pos=%d norm=%d uv=%d",
							p.Material.Name, nVerts, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("part %q invalid index count %d", p.Material.Name, len(p.Mesh.Indices))
					}
					for i, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsNaN(float64(v.Y)) || math.IsNaN(float64(v.Z)) ||
							math.IsInf(float64(v.X), 0) || math.IsInf(float64(v.Y), 0) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("part %q vertex %d non-finite: %v", p.Material.Name, i, v)
						}
					}
					for i, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("part %q normal %d not unit length (len=%v): %v", p.Material.Name, i, l, n)
						}
					}
					for i, idx := range p.Mesh.Indices {
						if int(idx) >= nVerts {
							t.Fatalf("part %q index[%d]=%d out of range [0,%d)", p.Material.Name, i, idx, nVerts)
						}
					}
				}
			}
		})
	}
}

func TestMeshClockTowerDeterminismAndFlags(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "ruined_a.glb")
	outB := filepath.Join(dir, "ruined_b.glb")

	opts := mcltOptions{
		Preset: "ruined",
		Finish: "limestone",
		Scale:  1.25,
		Hour:   9,
		Minute: 15,
		Lit:    true,
		Bell:   true,
		Seed:   99,
	}
	if _, err := mcltWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mcltWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected deterministic GLB output for identical options and seed")
	}

	// Verify bell=false removes the bell submesh, lit=false zeroes dial emissive, and scale scales bounds.
	optsNoBell := mcltOptions{
		Preset: "victorian",
		Finish: "brick",
		Scale:  0.5,
		Hour:   6,
		Minute: 30,
		Lit:    false,
		Bell:   false,
		Seed:   7,
	}
	builtNoBell, repNoBell, err := mcltBuildClockTower(optsNoBell)
	if err != nil {
		t.Fatalf("build no-bell: %v", err)
	}
	if repNoBell.Submeshes != 5 {
		t.Fatalf("expected 5 submeshes when bell=false, got %d (%v)", repNoBell.Submeshes, repNoBell.Materials)
	}
	for _, p := range builtNoBell.Drawables[0].Parts {
		if p.Material.Name == "clocktower_dial" {
			e := p.Material.Emissive
			if e.X != 0 || e.Y != 0 || e.Z != 0 {
				t.Fatalf("expected zero dial emissive when lit=false, got %v", e)
			}
		}
	}

	// Verify hour/minute actually move clock hand geometry.
	optsTime1 := mcltOptions{Preset: "victorian", Finish: "limestone", Scale: 1, Hour: 12 % 12, Minute: 0, Lit: true, Bell: false, Seed: 1}
	optsTime2 := mcltOptions{Preset: "victorian", Finish: "limestone", Scale: 1, Hour: 4, Minute: 25, Lit: true, Bell: false, Seed: 1}
	b1, _, err := mcltBuildClockTower(optsTime1)
	if err != nil {
		t.Fatalf("build time1: %v", err)
	}
	b2, _, err := mcltBuildClockTower(optsTime2)
	if err != nil {
		t.Fatalf("build time2: %v", err)
	}
	metal1 := b1.Drawables[0].Parts[2].Mesh.Positions
	metal2 := b2.Drawables[0].Parts[2].Mesh.Positions
	if len(metal1) != len(metal2) {
		t.Fatalf("expected matching metal vertex count across times")
	}
	diff := false
	for i := range metal1 {
		if metal1[i] != metal2[i] {
			diff = true
			break
		}
	}
	if !diff {
		t.Fatalf("expected different hour/minute to move clock hands")
	}
}

func TestMeshClockTowerCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSteampunk := filepath.Join(dir, "steampunk.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "clocktower",
		"-preset", "steampunk",
		"-finish", "steampunk",
		"-scale", "1.5",
		"-hour", "11",
		"-minute", "55",
		"-lit=true",
		"-bell=true",
		"-seed", "13",
		"-json",
		"-out", outSteampunk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshclocktower steampunk exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSteampunk ||
		doc.Preset != "steampunk" || doc.Finish != "steampunk" ||
		doc.Hour != 11 || doc.Minute != 55 || !doc.Lit || !doc.Bell ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded boundsMin.Y=0, got %v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outSteampunk)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for campanile with -bell=false.
	outCampanile := filepath.Join(dir, "campanile.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "clocktower",
		"-preset", "campanile",
		"-bell=false",
		"-out", outCampanile,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshclocktower campanile exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCampanile) ||
		!strings.Contains(stdout.String(), "preset=campanile") ||
		!strings.Contains(stdout.String(), "finish=brick") ||
		!strings.Contains(stdout.String(), "bell=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshClockTowerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "clocktower"},
		{"gen", "mesh", "clocktower", "extra.glb", "-out", outPath},
		{"gen", "mesh", "clocktower", "-preset", "pagoda", "-out", outPath},
		{"gen", "mesh", "clocktower", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "clocktower", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "clocktower", "-hour", "-1", "-out", outPath},
		{"gen", "mesh", "clocktower", "-hour", "12", "-out", outPath},
		{"gen", "mesh", "clocktower", "-minute", "-1", "-out", outPath},
		{"gen", "mesh", "clocktower", "-minute", "60", "-out", outPath},
		{"gen", "mesh", "clocktower", "-finish", "marble", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
