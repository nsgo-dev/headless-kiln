package cmdsi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestSiegeCLIAllPresetsJSON(t *testing.T) {
	dir := t.TempDir()
	states := scenebiome.SiegeStates()
	palettes := scenebiome.SiegePalettes()

	for i, sType := range scenebiome.SiegeTypes() {
		state := states[i%len(states)]
		pal := palettes[i%len(palettes)]
		outPath := filepath.Join(dir, sType+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"siege",
			"-type", sType,
			"-state", state,
			"-palette", pal,
			"-scale", "1.1",
			"-seed", "7",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("siege %s exited %d: stderr=%s stdout=%s", sType, code, errBuf.String(), out.String())
		}
		var doc siegeResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json for %s: %v\n%s", sType, err, out.String())
		}
		if !doc.OK || doc.Command != "siege" || doc.Type != sType || doc.State != state || doc.Palette != pal {
			t.Fatalf("unexpected envelope for %s: %+v", sType, doc)
		}
		if doc.Vertices <= 0 || doc.Triangles <= 0 || !doc.HasUVs || !doc.HasTangents {
			t.Fatalf("expected valid geometry for %s: %+v", sType, doc)
		}
		if doc.Bounds == nil || math.Abs(doc.Bounds.Min[1]) > 1e-4 {
			t.Fatalf("expected grounded bounds for %s: %+v", sType, doc.Bounds)
		}

		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		if len(raw) != doc.Bytes {
			t.Fatalf("bytes mismatch for %s: disk=%d json=%d", sType, len(raw), doc.Bytes)
		}
		parsed, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("gltf.Load %s: %v", sType, err)
		}
		if len(parsed.Meshes) == 0 || len(parsed.Materials) != len(doc.Materials) {
			t.Fatalf("gltf.Load %s: meshes=%d materials=%d (want %d)", sType, len(parsed.Meshes), len(parsed.Materials), len(doc.Materials))
		}
	}
}

func TestSiegeCLISceneYAML(t *testing.T) {
	dir := t.TempDir()
	outGLB := filepath.Join(dir, "trebuchet.glb")
	outScene := filepath.Join(dir, "battlefield.scene.yaml")

	var out, errBuf bytes.Buffer
	code := Run([]string{
		"siege",
		"-type", "trebuchet",
		"-state", "fired",
		"-palette", "burnt",
		"-seed", "19",
		"-o", outGLB,
		"-scene", outScene,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("siege -scene exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}
	var doc siegeResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if doc.SceneFile != outScene {
		t.Fatalf("expected sceneFile %q, got %q", outScene, doc.SceneFile)
	}
	rawScene, err := os.ReadFile(outScene)
	if err != nil {
		t.Fatalf("read scene: %v", err)
	}
	parsed, err := sceneformat.Parse(rawScene)
	if err != nil {
		t.Fatalf("sceneformat.Parse: %v\n%s", err, string(rawScene))
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
}

func TestSiegeCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	run := func(outPath string) {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"siege",
			"-type", "cannon-battery",
			"-state", "armed",
			"-palette", "ironclad",
			"-scale", "1.0",
			"-seed", "99",
			"-o", outPath,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("siege exited %d: stderr=%s", code, errBuf.String())
		}
	}
	run(outA)
	run(outB)

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("siege CLI outputs are not byte-identical")
	}
}

func TestSiegeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"siege"},
		{"siege", "-o", filepath.Join(dir, "bad.obj")},
		{"siege", "extra.yaml", "-o", filepath.Join(dir, "s.glb")},
		{"siege", "-type", "unknown", "-o", filepath.Join(dir, "s.glb")},
		{"siege", "-state", "unknown", "-o", filepath.Join(dir, "s.glb")},
		{"siege", "-palette", "unknown", "-o", filepath.Join(dir, "s.glb")},
		{"siege", "-scale", "-1", "-o", filepath.Join(dir, "s.glb")},
		{"siege", "-scale", "0", "-o", filepath.Join(dir, "s.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
