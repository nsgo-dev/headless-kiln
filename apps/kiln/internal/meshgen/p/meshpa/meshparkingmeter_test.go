package meshpa

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshParkingMeterPresetsAndValidity(t *testing.T) {
	presets := []string{"classic", "double", "kiosk", "ev", "barrier", "retro"}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := mpkmBuild(mpkmOptions{
				Preset:  preset,
				Scale:   1.0,
				Expired: true,
				Solar:   false,
				Color:   "silver",
				Seed:    42,
			})
			if err != nil {
				t.Fatalf("mpkmBuild(%s) failed: %v", preset, err)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 || rep.Submeshes < 4 {
				t.Fatalf("preset %s: unexpected counts verts=%d tris=%d submeshes=%d", preset, rep.Vertices, rep.Triangles, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-5 {
				t.Fatalf("preset %s: expected grounded y=0, got BoundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 0.5 {
				t.Fatalf("preset %s: expected realistic height > 0.5m, got %v", preset, rep.BoundsMax[1])
			}

			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					nPos := len(p.Mesh.Positions)
					if nPos == 0 || len(p.Mesh.Normals) != nPos || len(p.Mesh.UVs) != nPos {
						t.Fatalf("preset %s part %s: mismatched attribute lengths pos=%d norm=%d uv=%d",
							preset, p.Material.Name, nPos, len(p.Mesh.Normals), len(p.Mesh.UVs))
					}
					if len(p.Mesh.Indices) == 0 || len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %s: invalid index count %d", preset, p.Material.Name, len(p.Mesh.Indices))
					}
					for _, idx := range p.Mesh.Indices {
						if int(idx) >= nPos {
							t.Fatalf("preset %s part %s: index %d out of range [0,%d)", preset, p.Material.Name, idx, nPos)
						}
					}
					for i, pos := range p.Mesh.Positions {
						if math.IsNaN(float64(pos.X)) || math.IsInf(float64(pos.X), 0) ||
							math.IsNaN(float64(pos.Y)) || math.IsInf(float64(pos.Y), 0) ||
							math.IsNaN(float64(pos.Z)) || math.IsInf(float64(pos.Z), 0) {
							t.Fatalf("preset %s part %s: non-finite position at %d: %+v", preset, p.Material.Name, i, pos)
						}
					}
					for i, nrm := range p.Mesh.Normals {
						l := math.Sqrt(float64(nrm.X*nrm.X + nrm.Y*nrm.Y + nrm.Z*nrm.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-2 {
							t.Fatalf("preset %s part %s: non-unit normal at %d: len=%v (%+v)", preset, p.Material.Name, i, l, nrm)
						}
					}
				}
			}
		})
	}
}

func TestMeshParkingMeterFlagsAndColors(t *testing.T) {
	// Verify -scale scales bounds linearly while keeping y=0 grounding.
	_, rep1, err := mpkmBuild(mpkmOptions{Preset: "classic", Scale: 1.0, Expired: true, Color: "silver", Seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mpkmBuild(mpkmOptions{Preset: "classic", Scale: 2.0, Expired: true, Color: "silver", Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-5 {
		t.Fatalf("scaled mesh not grounded: minY=%v", rep2.BoundsMin[1])
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("expected scaled height %.4f, got %.4f", rep1.BoundsMax[1]*2.0, rep2.BoundsMax[1])
	}

	// Verify -solar adds the meter_solar material and extra geometry on classic preset.
	_, repNoSolar, err := mpkmBuild(mpkmOptions{Preset: "classic", Scale: 1.0, Expired: true, Solar: false, Color: "silver", Seed: 1})
	if err != nil {
		t.Fatalf("solar false: %v", err)
	}
	_, repSolar, err := mpkmBuild(mpkmOptions{Preset: "classic", Scale: 1.0, Expired: true, Solar: true, Color: "silver", Seed: 1})
	if err != nil {
		t.Fatalf("solar true: %v", err)
	}
	if slices.Contains(repNoSolar.Materials, "meter_solar") {
		t.Fatalf("classic without -solar should not contain meter_solar: %v", repNoSolar.Materials)
	}
	if !slices.Contains(repSolar.Materials, "meter_solar") {
		t.Fatalf("classic with -solar should contain meter_solar: %v", repSolar.Materials)
	}
	if repSolar.Triangles <= repNoSolar.Triangles {
		t.Fatalf("expected -solar to add triangles: without=%d with=%d", repNoSolar.Triangles, repSolar.Triangles)
	}

	// Verify -expired toggles indicator material color between red and green.
	builtExp, _, err := mpkmBuild(mpkmOptions{Preset: "ev", Scale: 1.0, Expired: true, Color: "silver", Seed: 3})
	if err != nil {
		t.Fatalf("expired true: %v", err)
	}
	builtAct, _, err := mpkmBuild(mpkmOptions{Preset: "ev", Scale: 1.0, Expired: false, Color: "silver", Seed: 3})
	if err != nil {
		t.Fatalf("expired false: %v", err)
	}
	findInd := func(parts []struct {
		name string
		r, g float32
	}) (float32, float32) {
		for _, p := range parts {
			if p.name == "meter_indicator" {
				return p.r, p.g
			}
		}
		return 0, 0
	}
	collect := func(bParts []struct {
		name string
		r, g float32
	}, exp bool) (float32, float32) {
		_ = exp
		return findInd(bParts)
	}
	var expParts, actParts []struct {
		name string
		r, g float32
	}
	for _, p := range builtExp.Drawables[0].Parts {
		expParts = append(expParts, struct {
			name string
			r, g float32
		}{p.Material.Name, p.Material.BaseColor.X, p.Material.BaseColor.Y})
	}
	for _, p := range builtAct.Drawables[0].Parts {
		actParts = append(actParts, struct {
			name string
			r, g float32
		}{p.Material.Name, p.Material.BaseColor.X, p.Material.BaseColor.Y})
	}
	er, eg := collect(expParts, true)
	ar, ag := collect(actParts, false)
	if er <= eg {
		t.Fatalf("expected expired indicator to be red-dominant, got r=%v g=%v", er, eg)
	}
	if ag <= ar {
		t.Fatalf("expected active indicator to be green-dominant, got r=%v g=%v", ar, ag)
	}

	// Verify all color finishes build cleanly.
	for _, color := range []string{"silver", "gray", "yellow", "blue", "rusted"} {
		if _, _, err := mpkmBuild(mpkmOptions{Preset: "classic", Scale: 1.0, Expired: true, Color: color, Seed: 5}); err != nil {
			t.Fatalf("color %s failed: %v", color, err)
		}
	}
}

func TestMeshParkingMeterDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := mpkmOptions{
		Preset:  "double",
		Scale:   1.1,
		Expired: false,
		Solar:   true,
		Color:   "blue",
		Seed:    99,
	}
	if _, err := mpkmWriteGLB(outA, opts); err != nil {
		t.Fatalf("write A: %v", err)
	}
	if _, err := mpkmWriteGLB(outB, opts); err != nil {
		t.Fatalf("write B: %v", err)
	}

	dataA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	dataB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(dataA, dataB) {
		t.Fatalf("non-deterministic GLB output for identical options (%d vs %d bytes)", len(dataA), len(dataB))
	}
}

func TestMeshParkingMeterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outKiosk := filepath.Join(dir, "kiosk.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "parkingmeter",
		"-preset", "kiosk",
		"-scale", "1.0",
		"-expired=false",
		"-solar=true",
		"-color", "gray",
		"-seed", "7",
		"-json",
		"-out", outKiosk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshparkingmeter kiosk exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpkmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outKiosk ||
		doc.Preset != "kiosk" || doc.Expired || !doc.Solar || doc.Color != "gray" ||
		doc.Vertices <= 0 || doc.Triangles <= 0 || doc.Submeshes < 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded kiosk, got min=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outKiosk)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != doc.Submeshes {
		t.Fatalf("expected %d materials in GLB, got %d", doc.Submeshes, len(g.Materials))
	}

	// Plain text run for barrier preset.
	outBarrier := filepath.Join(dir, "barrier.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "parkingmeter",
		"-preset", "barrier",
		"-color", "yellow",
		"-out", outBarrier,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshparkingmeter barrier exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outBarrier) ||
		!strings.Contains(stdout.String(), "preset=barrier") ||
		!strings.Contains(stdout.String(), "color=yellow") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshParkingMeterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "parkingmeter"},
		{"gen", "mesh", "parkingmeter", "extra.glb", "-out", outPath},
		{"gen", "mesh", "parkingmeter", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "parkingmeter", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "parkingmeter", "-scale", "-1.5", "-out", outPath},
		{"gen", "mesh", "parkingmeter", "-color", "neon", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
