package cmda

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
)

func TestArcadeCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pinball.glb")
	sceneOut := filepath.Join(dir, "pinball.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"arcade", "-type", "pinball-table", "-theme", "classic-80s", "-glow", "2.2",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc arcadeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "arcade" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected arcadeResult: %+v", doc)
	}
	if doc.Type != "pinball-table" || doc.Theme != "classic-80s" || doc.Glow != 2.2 || doc.Seed != 13 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 5 || !doc.HasUVs || !doc.HasTangents {
		t.Fatalf("unexpected geometry/material summary: %+v", doc)
	}

	glbData, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(glbData) < 12 || string(glbData[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(glbData))
	}

	sceneRaw, err := os.ReadFile(sceneOut)
	if err != nil {
		t.Fatalf("read %s: %v", sceneOut, err)
	}
	parsed, err := sceneformat.ParseWith(sceneRaw, sceneformat.ParseOptions{File: sceneOut})
	if err != nil {
		t.Fatalf("ParseWith(%s): %v", sceneOut, err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("Validate(%s): %v", sceneOut, err)
	}
}

func TestArcadeCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	themes := scenebiome.ArcadeThemes()
	for i, preset := range scenebiome.ArcadeTypes() {
		theme := themes[i%len(themes)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"arcade", "-type", preset, "-theme", theme, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("arcade -type %s: exit=%d stderr=%s", preset, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), preset) {
			t.Errorf("stdout missing preset %q: %q", preset, stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", preset, err)
		}
	}
}

func TestArcadeCLIDimensionsAndZeroGlow(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "diner.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"arcade", "-type", "diner-booth", "-theme", "pastel-diner",
		"-width", "2.1", "-depth", "1.9", "-height", "1.45",
		"-glow", "0", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc arcadeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Glow != 0 || doc.Theme != "pastel-diner" || doc.Width != 2.1 || doc.Depth != 1.9 || doc.Height != 1.45 {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestArcadeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"arcade"}},
		{"positional arg", []string{"arcade", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"arcade", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"arcade", "-type", "air-hockey", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown theme", []string{"arcade", "-theme", "sepia", "-o", filepath.Join(dir, "a.glb")}},
		{"glow too high", []string{"arcade", "-glow", "3.5", "-o", filepath.Join(dir, "a.glb")}},
		{"glow negative", []string{"arcade", "-glow", "-0.2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"arcade", "-width", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative depth", []string{"arcade", "-depth", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"arcade", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json failure envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"arcade", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "arcade" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
