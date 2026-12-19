package cmdc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

func TestCyberCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "noodle.glb")
	sceneOut := filepath.Join(dir, "noodle.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"cyber", "-type", "noodle-bar", "-neon", "magenta", "-glow", "2.4",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc cyberResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "cyber" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected cyberResult: %+v", doc)
	}
	if doc.Type != "noodle-bar" || doc.Neon != "magenta" || doc.Glow != 2.4 || doc.Seed != 13 {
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

func TestCyberCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	neons := scenelighting.CyberNeons()
	for i, preset := range scenelighting.CyberTypes() {
		neon := neons[i%len(neons)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"cyber", "-type", preset, "-neon", neon, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("cyber -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestCyberCLIDimensionsAndZeroGlow(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dark_kiosk.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"cyber", "-type", "vending-kiosk", "-neon", "amber",
		"-width", "1.8", "-depth", "1.3", "-height", "2.7",
		"-glow", "0", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc cyberResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Glow != 0 || doc.Neon != "amber" || doc.Width != 1.8 || doc.Depth != 1.3 || doc.Height != 2.7 {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestCyberCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"cyber"}},
		{"positional arg", []string{"cyber", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"cyber", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"cyber", "-type", "hoverbike", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown neon", []string{"cyber", "-neon", "infrared", "-o", filepath.Join(dir, "a.glb")}},
		{"glow too high", []string{"cyber", "-glow", "4.5", "-o", filepath.Join(dir, "a.glb")}},
		{"glow negative", []string{"cyber", "-glow", "-0.2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"cyber", "-width", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative depth", []string{"cyber", "-depth", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"cyber", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
	code := Run([]string{"cyber", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "cyber" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
