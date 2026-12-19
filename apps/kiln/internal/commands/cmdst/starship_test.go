package cmdst

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestStarshipCLIAllPresetsJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	factions := scenewaterbody.StarshipFactions()

	for i, preset := range scenewaterbody.StarshipTypes() {
		fac := factions[i%len(factions)]
		outPath := filepath.Join(dir, preset+".glb")
		scenePath := filepath.Join(dir, preset+".scene.yaml")

		var out, errBuf bytes.Buffer
		code := Run([]string{
			"starship",
			"-type", preset,
			"-faction", fac,
			"-seed", "7",
			"-scene", scenePath,
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("starship %s/%s exited %d: stderr=%s stdout=%s", preset, fac, code, errBuf.String(), out.String())
		}

		var doc starshipResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json for %s: %v\n%s", preset, err, out.String())
		}
		if !doc.OK || doc.Command != "starship" || doc.Type != preset || doc.Faction != fac || !doc.Landed {
			t.Fatalf("unexpected envelope for %s: %+v", preset, doc)
		}
		if doc.Triangles <= 0 || doc.Vertices <= 0 || !doc.HasUVs || !doc.HasTangents || !doc.HasEmissive {
			t.Fatalf("expected valid geometry for %s: %+v", preset, doc)
		}
		if doc.SceneFile != scenePath {
			t.Fatalf("expected sceneFile=%q, got %q", scenePath, doc.SceneFile)
		}

		rawGLB, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		if len(rawGLB) != doc.Bytes {
			t.Fatalf("bytes mismatch for %s: disk=%d json=%d", preset, len(rawGLB), doc.Bytes)
		}
		parsed, err := gltf.Load(rawGLB, nil)
		if err != nil {
			t.Fatalf("gltf.Load %s: %v", preset, err)
		}
		if len(parsed.Meshes) == 0 || len(parsed.Materials) < 7 {
			t.Fatalf("%s gltf.Load expected >=7 materials, got meshes=%d mats=%d", preset, len(parsed.Meshes), len(parsed.Materials))
		}

		rawScene, err := os.ReadFile(scenePath)
		if err != nil {
			t.Fatalf("read %s: %v", scenePath, err)
		}
		sceneDoc, err := sceneformat.ParseWith(rawScene, sceneformat.ParseOptions{File: scenePath})
		if err != nil {
			t.Fatalf("sceneformat.ParseWith %s: %v", preset, err)
		}
		if err := sceneformat.Validate(sceneDoc); err != nil {
			t.Fatalf("sceneformat.Validate %s: %v", preset, err)
		}
	}
}

func TestStarshipCLILandedToggleAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outLanded := filepath.Join(dir, "fighter_landed.glb")
	outFlightA := filepath.Join(dir, "fighter_flight_a.glb")
	outFlightB := filepath.Join(dir, "fighter_flight_b.glb")

	run := func(landed, outPath string) {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"starship",
			"-type", "starfighter",
			"-faction", "stealth",
			"-length", "14.5",
			"-landed=" + landed,
			"-seed", "19",
			"-o", outPath,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("starship landed=%s exited %d: stderr=%s", landed, code, errBuf.String())
		}
	}
	run("true", outLanded)
	run("false", outFlightA)
	run("false", outFlightB)

	bLanded, err := os.ReadFile(outLanded)
	if err != nil {
		t.Fatalf("read outLanded: %v", err)
	}
	bFlightA, err := os.ReadFile(outFlightA)
	if err != nil {
		t.Fatalf("read outFlightA: %v", err)
	}
	bFlightB, err := os.ReadFile(outFlightB)
	if err != nil {
		t.Fatalf("read outFlightB: %v", err)
	}
	if !bytes.Equal(bFlightA, bFlightB) {
		t.Fatalf("starship CLI outputs are not byte-identical")
	}
	if bytes.Equal(bLanded, bFlightA) {
		t.Fatalf("expected distinct GLB outputs for -landed=true vs -landed=false")
	}
}

func TestStarshipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"starship"},
		{"starship", "-o", filepath.Join(dir, "bad.obj")},
		{"starship", "extra.yaml", "-o", filepath.Join(dir, "s.glb")},
		{"starship", "-type", "unknown", "-o", filepath.Join(dir, "s.glb")},
		{"starship", "-faction", "unknown", "-o", filepath.Join(dir, "s.glb")},
		{"starship", "-length", "-4", "-o", filepath.Join(dir, "s.glb")},
		{"starship", "-length", "0", "-o", filepath.Join(dir, "s.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
