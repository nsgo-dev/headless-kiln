package cmdg

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestGlassworksCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "furnace.glb")
	sceneOut := filepath.Join(dir, "furnace.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"glassworks", "-type", "glory-furnace", "-finish", "murano-amber",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc glswResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "glassworks" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected glswResult: %+v", doc)
	}
	if doc.Type != "glory-furnace" || doc.Style != "murano-amber" || doc.Seed != 13 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 4 || !doc.HasUVs || !doc.HasTangents {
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

func TestGlassworksCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenevfx.GlassworksStyles()
	for i, preset := range scenevfx.GlassworksTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"glassworks", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("glassworks -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestGlassworksCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "frame.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"glassworks", "-type", "stained-glass-frame", "-finish", "bohemian-cobalt",
		"-width", "1.40", "-depth", "0.58", "-height", "2.15",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc glswResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "bohemian-cobalt" || doc.Type != "stained-glass-frame" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestGlassworksCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"glassworks"}},
		{"positional arg", []string{"glassworks", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"glassworks", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"glassworks", "-type", "pottery-wheel", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"glassworks", "-finish", "neon-obsidian", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"glassworks", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"glassworks", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"glassworks", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("%s: exit=%d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
