package meshho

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

func TestMeshHoloTablePresetsAndMeshValidity(t *testing.T) {
	presets := []string{
		mhltPresetPlanet,
		mhltPresetTactical,
		mhltPresetFleet,
		mhltPresetCity,
		mhltPresetRelic,
		mhltPresetOff,
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			lit := preset != mhltPresetOff
			built, rep, err := mhltBuild(mhltOptions{
				Preset:    preset,
				Scale:     1.0,
				HoloColor: mhltColorCyan,
				Lit:       lit,
				Rings:     true,
				Finish:    mhltFinishTitanium,
				Seed:      42,
			})
			if err != nil {
				t.Fatalf("mhltBuild(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty mesh for %s, got verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			minMats := 6
			if !lit {
				minMats = 5
			}
			if len(rep.Materials) < minMats {
				t.Fatalf("expected at least %d materials for %s, got %v", minMats, preset, rep.Materials)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected %s grounded at y=0, got boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= rep.BoundsMin[1] {
				t.Fatalf("expected positive height for %s, got min=%v max=%v", preset, rep.BoundsMin, rep.BoundsMax)
			}

			// Verify every part has valid indices and finite coordinates, normals, and UVs.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("invalid part %s in %s: pos=%d idx=%d", p.Material.Name, preset, nPos, len(p.Mesh.Indices))
					}
					if len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("attribute count mismatch in %s/%s", preset, p.Material.Name)
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("out-of-bounds index %d >= %d in %s/%s", idx, nPos, preset, p.Material.Name)
						}
					}
					for _, v := range p.Mesh.Positions {
						if math.IsNaN(float64(v.X)) || math.IsInf(float64(v.X), 0) ||
							math.IsNaN(float64(v.Y)) || math.IsInf(float64(v.Y), 0) ||
							math.IsNaN(float64(v.Z)) || math.IsInf(float64(v.Z), 0) {
							t.Fatalf("non-finite vertex in %s/%s: %+v", preset, p.Material.Name, v)
						}
					}
					for _, n := range p.Mesh.Normals {
						if math.IsNaN(float64(n.X)) || math.IsInf(float64(n.X), 0) ||
							math.IsNaN(float64(n.Y)) || math.IsInf(float64(n.Y), 0) ||
							math.IsNaN(float64(n.Z)) || math.IsInf(float64(n.Z), 0) {
							t.Fatalf("non-finite normal in %s/%s: %+v", preset, p.Material.Name, n)
						}
					}
				}
			}
		})
	}
}

func TestMeshHoloTableFlagsColorsAndFinishes(t *testing.T) {
	// -lit=false removes hologram projection geometry and material.
	_, repLit, err := mhltBuild(mhltOptions{
		Preset: mhltPresetPlanet, Scale: 1.0, HoloColor: mhltColorCyan, Lit: true, Rings: true, Finish: mhltFinishTitanium, Seed: 1,
	})
	if err != nil {
		t.Fatalf("lit=true: %v", err)
	}
	_, repUnlit, err := mhltBuild(mhltOptions{
		Preset: mhltPresetPlanet, Scale: 1.0, HoloColor: mhltColorCyan, Lit: false, Rings: true, Finish: mhltFinishTitanium, Seed: 1,
	})
	if err != nil {
		t.Fatalf("lit=false: %v", err)
	}
	if repLit.Triangles <= repUnlit.Triangles || len(repLit.Materials) <= len(repUnlit.Materials) {
		t.Fatalf("expected -lit=true to add hologram triangles and material: lit=%+v unlit=%+v", repLit, repUnlit)
	}

	// -rings=true adds calibration rings compared to -rings=false.
	_, repNoRings, err := mhltBuild(mhltOptions{
		Preset: mhltPresetFleet, Scale: 1.0, HoloColor: mhltColorEmerald, Lit: true, Rings: false, Finish: mhltFinishDark, Seed: 3,
	})
	if err != nil {
		t.Fatalf("rings=false: %v", err)
	}
	_, repWithRings, err := mhltBuild(mhltOptions{
		Preset: mhltPresetFleet, Scale: 1.0, HoloColor: mhltColorEmerald, Lit: true, Rings: true, Finish: mhltFinishDark, Seed: 3,
	})
	if err != nil {
		t.Fatalf("rings=true: %v", err)
	}
	if repWithRings.Triangles <= repNoRings.Triangles {
		t.Fatalf("expected -rings=true to add triangles: with=%d without=%d", repWithRings.Triangles, repNoRings.Triangles)
	}

	// -scale scales bounding height linearly and stays grounded at y=0.
	_, rep2x, err := mhltBuild(mhltOptions{
		Preset: mhltPresetPlanet, Scale: 2.0, HoloColor: mhltColorCyan, Lit: true, Rings: true, Finish: mhltFinishTitanium, Seed: 1,
	})
	if err != nil {
		t.Fatalf("scale 2x: %v", err)
	}
	h1 := repLit.BoundsMax[1] - repLit.BoundsMin[1]
	h2 := rep2x.BoundsMax[1] - rep2x.BoundsMin[1]
	if math.Abs(h2-2.0*h1) > 1e-4 {
		t.Fatalf("expected 2x scale height %.5f, got %.5f", 2.0*h1, h2)
	}
	if math.Abs(rep2x.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected 2x scaled holo-table grounded at y=0, got %v", rep2x.BoundsMin)
	}

	// All 5 finishes produce distinct chassis base colors.
	finishes := []string{mhltFinishTitanium, mhltFinishDark, mhltFinishWhite, mhltFinishMilitary, mhltFinishGold}
	seenFinish := make(map[[3]int]string)
	for _, f := range finishes {
		built, _, err := mhltBuild(mhltOptions{
			Preset: mhltPresetPlanet, Scale: 1.0, HoloColor: mhltColorCyan, Lit: false, Rings: false, Finish: f, Seed: 1,
		})
		if err != nil {
			t.Fatalf("finish %s: %v", f, err)
		}
		col := built.Drawables[0].Parts[0].Material.BaseColor
		key := [3]int{int(col.X * 1000), int(col.Y * 1000), int(col.Z * 1000)}
		if prev, dup := seenFinish[key]; dup {
			t.Fatalf("finish %s duplicated chassis color of %s", f, prev)
		}
		seenFinish[key] = f
	}

	// All 5 holo colors produce distinct emissive colors.
	colors := []string{mhltColorCyan, mhltColorAmber, mhltColorEmerald, mhltColorCrimson, mhltColorViolet}
	seenHolo := make(map[[3]int]string)
	for _, c := range colors {
		built, _, err := mhltBuild(mhltOptions{
			Preset: mhltPresetPlanet, Scale: 1.0, HoloColor: c, Lit: true, Rings: false, Finish: mhltFinishTitanium, Seed: 1,
		})
		if err != nil {
			t.Fatalf("holo-color %s: %v", c, err)
		}
		var em [3]int
		found := false
		for _, p := range built.Drawables[0].Parts {
			if p.Material.Name == "holotable_hologram" {
				em = [3]int{int(p.Material.Emissive.X * 1000), int(p.Material.Emissive.Y * 1000), int(p.Material.Emissive.Z * 1000)}
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing holotable_hologram material for color %s", c)
		}
		if prev, dup := seenHolo[em]; dup {
			t.Fatalf("holo-color %s duplicated emissive color of %s", c, prev)
		}
		seenHolo[em] = c
	}
}

func TestMeshHoloTableDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mhltOptions{
		Preset:    mhltPresetCity,
		Scale:     1.15,
		HoloColor: mhltColorViolet,
		Lit:       true,
		Rings:     true,
		Finish:    mhltFinishDark,
		Seed:      77,
	}
	if _, err := mhltWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mhltWriteGLB(outB, opts); err != nil {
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
		t.Fatalf("expected byte-identical deterministic GLBs, got lenA=%d lenB=%d", len(bytesA), len(bytesB))
	}
}

func TestMeshHoloTableCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPlanet := filepath.Join(dir, "planet.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "holotable",
		"-preset", "planet",
		"-scale", "1.2",
		"-holo-color", "cyan",
		"-lit=true",
		"-rings=true",
		"-finish", "titanium",
		"-seed", "9",
		"-json",
		"-out", outPlanet,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshholotable planet exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPlanet ||
		doc.Preset != "planet" || doc.HoloColor != "cyan" || doc.Finish != "titanium" ||
		!doc.Lit || !doc.Rings || doc.Vertices <= 0 || doc.Triangles <= 0 || len(doc.Materials) != 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded holo-table, boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outPlanet)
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

	// Plain text run for relic preset verifies idiomatic defaults (amber holo, gold finish).
	outRelic := filepath.Join(dir, "relic.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "holotable",
		"-preset", "relic",
		"-out", outRelic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshholotable relic exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRelic) ||
		!strings.Contains(stdout.String(), "preset=relic") ||
		!strings.Contains(stdout.String(), "finish=gold") ||
		!strings.Contains(stdout.String(), "holoColor=amber") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Off preset defaults to lit=false and finish=dark.
	outOff := filepath.Join(dir, "off.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "holotable",
		"-preset", "off",
		"-json",
		"-out", outOff,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshholotable off exit %d, stderr=%s", code, stderr.String())
	}
	var offDoc mhltResult
	if err := json.Unmarshal(stdout.Bytes(), &offDoc); err != nil {
		t.Fatalf("unmarshal off json: %v", err)
	}
	if offDoc.Lit || offDoc.Finish != "dark" || len(offDoc.Materials) != 5 {
		t.Fatalf("unexpected off preset defaults: %+v", offDoc)
	}
}

func TestMeshHoloTableCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "holotable"},
		{"gen", "mesh", "holotable", "extra.glb", "-out", outPath},
		{"gen", "mesh", "holotable", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "holotable", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "holotable", "-scale", "-1", "-out", outPath},
		{"gen", "mesh", "holotable", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "holotable", "-holo-color", "magenta", "-out", outPath},
		{"gen", "mesh", "holotable", "-finish", "wood", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
