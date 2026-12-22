package meshtr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTrafficLightPresetsAndValidity(t *testing.T) {
	presets := []string{"mastarm", "pedestrian", "european", "railroad", "racing", "cyber"}
	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			opts := mtrlOptions{
				Preset: preset,
				Scale:  1.0,
				State:  "green",
				ArmLen: 5.5,
				Ped:    true,
				Seed:   1,
			}
			built, rep, err := mtrlBuild(opts)
			if err != nil {
				t.Fatalf("mtrlBuild(%s): %v", preset, err)
			}
			if rep.Preset != preset {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("preset %s produced empty geometry: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if rep.Submeshes < 4 {
				t.Fatalf("preset %s expected multi-material submeshes (>=4), got %d", preset, rep.Submeshes)
			}
			if math.Abs(rep.BoundsMin[1]) > 1e-4 {
				t.Fatalf("preset %s not grounded on y=0: boundsMin=%v", preset, rep.BoundsMin)
			}
			if rep.BoundsMax[1] <= 1.0 {
				t.Fatalf("preset %s too short: boundsMax=%v", preset, rep.BoundsMax)
			}

			// Validate all mesh buffers.
			for _, d := range built.Drawables {
				for _, p := range d.Parts {
					if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 {
						t.Fatalf("preset %s has empty part %q", preset, p.Material.Name)
					}
					if len(p.Mesh.Indices)%3 != 0 {
						t.Fatalf("preset %s part %q indices not multiple of 3", preset, p.Material.Name)
					}
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("preset %s part %q attribute length mismatch", preset, p.Material.Name)
					}
					for idx, v := range p.Mesh.Positions {
						if !mtrlIsFinite(float64(v.X)) || !mtrlIsFinite(float64(v.Y)) || !mtrlIsFinite(float64(v.Z)) {
							t.Fatalf("preset %s part %q non-finite pos at %d: %v", preset, p.Material.Name, idx, v)
						}
					}
					for idx, n := range p.Mesh.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if !mtrlIsFinite(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("preset %s part %q non-unit normal at %d: %v (len=%v)", preset, p.Material.Name, idx, n, l)
						}
					}
					vCount := uint32(len(p.Mesh.Positions))
					for _, i := range p.Mesh.Indices {
						if i >= vCount {
							t.Fatalf("preset %s part %q index %d out of range %d", preset, p.Material.Name, i, vCount)
						}
					}
				}
			}

			// Verify GLB round-trip.
			glb, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("preset %s ExportGLB: %v", preset, err)
			}
			g, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("preset %s gltf.Load: %v", preset, err)
			}
			if len(g.Materials) != rep.Submeshes {
				t.Fatalf("preset %s GLB materials=%d, want %d", preset, len(g.Materials), rep.Submeshes)
			}
		})
	}
}

func TestMeshTrafficLightStatesAndFlags(t *testing.T) {
	// Verify emissive lamp switching across red, yellow, green, off.
	states := []string{"red", "yellow", "green", "off"}
	for _, st := range states {
		built, _, err := mtrlBuild(mtrlOptions{
			Preset: "mastarm",
			Scale:  1.0,
			State:  st,
			ArmLen: 5.5,
			Ped:    true,
			Color:  "yellow",
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("state %s: %v", st, err)
		}
		emissiveMap := map[string]float32{}
		for _, p := range built.Drawables[0].Parts {
			em := p.Material.Emissive
			emissiveMap[p.Material.Name] = em.X + em.Y + em.Z
		}
		switch st {
		case "red":
			if emissiveMap["trafficlight_red_lamp"] <= 0 || emissiveMap["trafficlight_green_lamp"] != 0 || emissiveMap["trafficlight_yellow_lamp"] != 0 {
				t.Fatalf("state red unexpected emissives: %v", emissiveMap)
			}
		case "yellow":
			if emissiveMap["trafficlight_yellow_lamp"] <= 0 || emissiveMap["trafficlight_red_lamp"] != 0 || emissiveMap["trafficlight_green_lamp"] != 0 {
				t.Fatalf("state yellow unexpected emissives: %v", emissiveMap)
			}
		case "green":
			if emissiveMap["trafficlight_green_lamp"] <= 0 || emissiveMap["trafficlight_red_lamp"] != 0 || emissiveMap["trafficlight_yellow_lamp"] != 0 {
				t.Fatalf("state green unexpected emissives: %v", emissiveMap)
			}
		case "off":
			if emissiveMap["trafficlight_red_lamp"] != 0 || emissiveMap["trafficlight_yellow_lamp"] != 0 || emissiveMap["trafficlight_green_lamp"] != 0 {
				t.Fatalf("state off unexpected emissives: %v", emissiveMap)
			}
		}
	}

	// Verify -scale scales bounds proportionally while keeping y=0 grounded.
	_, rep1, err := mtrlBuild(mtrlOptions{Preset: "mastarm", Scale: 1.0, State: "green", ArmLen: 5.5, Ped: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 1.0: %v", err)
	}
	_, rep2, err := mtrlBuild(mtrlOptions{Preset: "mastarm", Scale: 2.0, State: "green", ArmLen: 5.5, Ped: true, Seed: 1})
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	if math.Abs(rep2.BoundsMax[1]-rep1.BoundsMax[1]*2.0) > 1e-3 {
		t.Fatalf("scale 2.0 height=%v, want ~%v", rep2.BoundsMax[1], rep1.BoundsMax[1]*2.0)
	}
	if math.Abs(rep2.BoundsMin[1]) > 1e-4 {
		t.Fatalf("scale 2.0 not grounded: %v", rep2.BoundsMin[1])
	}

	// Verify -arm-len changes X reach and -ped=false reduces triangles.
	_, repShort, err := mtrlBuild(mtrlOptions{Preset: "mastarm", Scale: 1.0, State: "green", ArmLen: 3.0, Ped: true, Seed: 1})
	if err != nil {
		t.Fatalf("short arm: %v", err)
	}
	_, repLong, err := mtrlBuild(mtrlOptions{Preset: "mastarm", Scale: 1.0, State: "green", ArmLen: 7.5, Ped: true, Seed: 1})
	if err != nil {
		t.Fatalf("long arm: %v", err)
	}
	if repLong.BoundsMax[0] <= repShort.BoundsMax[0]+2.0 {
		t.Fatalf("expected longer arm X reach: short=%v long=%v", repShort.BoundsMax[0], repLong.BoundsMax[0])
	}

	_, repNoPed, err := mtrlBuild(mtrlOptions{Preset: "mastarm", Scale: 1.0, State: "green", ArmLen: 5.5, Ped: false, Seed: 1})
	if err != nil {
		t.Fatalf("ped=false: %v", err)
	}
	if repNoPed.Triangles >= rep1.Triangles {
		t.Fatalf("expected ped=false to have fewer triangles: ped=true %d vs ped=false %d", rep1.Triangles, repNoPed.Triangles)
	}

	// Verify all color schemes succeed.
	for _, col := range []string{"yellow", "black", "galvanized", "green", "cyber"} {
		_, rep, err := mtrlBuild(mtrlOptions{Preset: "european", Scale: 1.0, State: "red", ArmLen: 4.0, Ped: false, Color: col, Seed: 3})
		if err != nil {
			t.Fatalf("color %s: %v", col, err)
		}
		if rep.Color != col {
			t.Fatalf("got color %q, want %q", rep.Color, col)
		}
	}
}

func TestMeshTrafficLightDeterminism(t *testing.T) {
	opts := mtrlOptions{
		Preset: "mastarm",
		Scale:  1.15,
		State:  "yellow",
		ArmLen: 6.0,
		Ped:    true,
		Color:  "galvanized",
		Seed:   42,
	}
	b1, r1, err := mtrlBuild(opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	b2, r2, err := mtrlBuild(opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	g1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("export 1: %v", err)
	}
	g2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("export 2: %v", err)
	}
	if !bytes.Equal(g1, g2) {
		t.Fatalf("non-deterministic GLB output (len1=%d len2=%d)", len(g1), len(g2))
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles {
		t.Fatalf("non-deterministic report: %+v vs %+v", r1, r2)
	}
}

func TestMeshTrafficLightCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMast := filepath.Join(dir, "mastarm.glb")

	// JSON run with full flags.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "trafficlight",
		"-preset", "mastarm",
		"-scale", "1.2",
		"-state", "red",
		"-arm-len", "6.2",
		"-ped=true",
		"-color", "yellow",
		"-seed", "9",
		"-json",
		"-out", outMast,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtrafficlight mastarm exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMast ||
		doc.Preset != "mastarm" || doc.State != "red" || doc.Color != "yellow" ||
		doc.Seed != 9 || !doc.Ped || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outMast)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for cyber preset with default color.
	outCyber := filepath.Join(dir, "cyber.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "trafficlight",
		"-preset", "cyber",
		"-state", "green",
		"-out", outCyber,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtrafficlight cyber exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyber) ||
		!strings.Contains(stdout.String(), "preset=cyber") ||
		!strings.Contains(stdout.String(), "color=cyber") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTrafficLightCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "err.glb")

	cases := [][]string{
		{"gen", "mesh", "trafficlight"},
		{"gen", "mesh", "trafficlight", "extra.glb", "-out", outPath},
		{"gen", "mesh", "trafficlight", "-preset", "unknown", "-out", outPath},
		{"gen", "mesh", "trafficlight", "-scale", "0", "-out", outPath},
		{"gen", "mesh", "trafficlight", "-scale", "25", "-out", outPath},
		{"gen", "mesh", "trafficlight", "-state", "blinking", "-out", outPath},
		{"gen", "mesh", "trafficlight", "-arm-len", "0.5", "-out", outPath},
		{"gen", "mesh", "trafficlight", "-arm-len", "20", "-out", outPath},
		{"gen", "mesh", "trafficlight", "-color", "purple", "-out", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
