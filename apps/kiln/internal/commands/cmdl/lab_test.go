package cmdl

import (
	"bytes"
	"encoding/json"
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

func TestLabCLIAllPresetsAndSceneJSON(t *testing.T) {
	dir := t.TempDir()
	themes := scenebiome.LabThemes()
	for i, preset := range scenebiome.LabTypes() {
		theme := themes[i%len(themes)]
		outPath := filepath.Join(dir, preset+"_"+theme+".glb")
		scenePath := filepath.Join(dir, preset+"_"+theme+".scene.yaml")

		var out, errBuf bytes.Buffer
		code := Run([]string{
			"lab",
			"-type", preset,
			"-theme", theme,
			"-glow", "1.8",
			"-seed", "13",
			"-scene", scenePath,
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("lab %s/%s exited %d: stderr=%s stdout=%s", preset, theme, code, errBuf.String(), out.String())
		}

		var doc labResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json for %s: %v\n%s", preset, err, out.String())
		}
		if !doc.OK || doc.Command != "lab" || doc.Type != preset || doc.Theme != theme {
			t.Fatalf("unexpected envelope for %s: %+v", preset, doc)
		}
		if doc.Triangles <= 0 || doc.Vertices <= 0 || !doc.HasUVs || !doc.HasTangents || len(doc.Materials) == 0 {
			t.Fatalf("expected valid geometry & materials for %s: %+v", preset, doc)
		}
		if doc.SceneFile != scenePath {
			t.Fatalf("expected sceneFile %q, got %q", scenePath, doc.SceneFile)
		}

		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s: %v", outPath, err)
		}
		if len(raw) != doc.Bytes {
			t.Fatalf("bytes mismatch for %s: disk=%d json=%d", preset, len(raw), doc.Bytes)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load %s: %v", preset, err)
		}

		yamlBytes, err := os.ReadFile(scenePath)
		if err != nil {
			t.Fatalf("read scene %s: %v", scenePath, err)
		}
		sceneDoc, err := sceneformat.Parse(yamlBytes)
		if err != nil {
			t.Fatalf("sceneformat.Parse %s: %v", preset, err)
		}
		if err := sceneformat.Validate(sceneDoc); err != nil {
			t.Fatalf("sceneformat.Validate %s: %v", preset, err)
		}
	}
}

func TestLabCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "lab_a.glb")
	outB := filepath.Join(dir, "lab_b.glb")

	run := func(outPath string) {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"lab",
			"-type", "holo-table",
			"-theme", "clinical-teal",
			"-glow", "2.0",
			"-width", "2.4",
			"-depth", "2.4",
			"-height", "1.6",
			"-seed", "42",
			"-o", outPath,
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("lab exited %d: stderr=%s", code, errBuf.String())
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
		t.Fatalf("lab CLI outputs are not byte-identical")
	}
}

func TestLabCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"lab"},
		{"lab", "-o", filepath.Join(dir, "bad.obj")},
		{"lab", "extra.yaml", "-o", filepath.Join(dir, "l.glb")},
		{"lab", "-type", "unknown", "-o", filepath.Join(dir, "l.glb")},
		{"lab", "-theme", "unknown", "-o", filepath.Join(dir, "l.glb")},
		{"lab", "-glow", "-0.5", "-o", filepath.Join(dir, "l.glb")},
		{"lab", "-glow", "3.5", "-o", filepath.Join(dir, "l.glb")},
		{"lab", "-width", "-1", "-o", filepath.Join(dir, "l.glb")},
		{"lab", "-depth", "-1", "-o", filepath.Join(dir, "l.glb")},
		{"lab", "-height", "-1", "-o", filepath.Join(dir, "l.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
