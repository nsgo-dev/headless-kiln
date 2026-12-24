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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
)

func TestCasinoCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "roulette.glb")
	sceneOut := filepath.Join(dir, "roulette.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"casino", "-type", "roulette-table", "-finish", "monte-carlo",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc csnoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "casino" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected csnoResult: %+v", doc)
	}
	if doc.Type != "roulette-table" || doc.Style != "monte-carlo" || doc.Seed != 13 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 5 || !doc.HasUVs || !doc.HasTangents || !doc.HasEmissive {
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

func TestCasinoCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenebiome.CasinoStyles()
	for i, preset := range scenebiome.CasinoTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"casino", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("casino -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestCasinoCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "poker.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"casino", "-type", "poker-table", "-finish", "vintage-noir",
		"-width", "3.0", "-depth", "2.0", "-height", "1.05",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc csnoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "vintage-noir" || doc.Width <= 0 || doc.Depth <= 0 || doc.Height <= 0 {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestCasinoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"casino"}},
		{"positional arg", []string{"casino", "-o", filepath.Join(dir, "c.glb"), "extra"}},
		{"bad ext", []string{"casino", "-o", filepath.Join(dir, "c.obj")}},
		{"unknown type", []string{"casino", "-type", "craps-table", "-o", filepath.Join(dir, "c.glb")}},
		{"unknown style", []string{"casino", "-finish", "retro", "-o", filepath.Join(dir, "c.glb")}},
		{"non-positive width", []string{"casino", "-width", "0", "-o", filepath.Join(dir, "c.glb")}},
		{"negative depth", []string{"casino", "-depth", "-1", "-o", filepath.Join(dir, "c.glb")}},
		{"negative height", []string{"casino", "-height", "-2", "-o", filepath.Join(dir, "c.glb")}},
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
	code := Run([]string{"casino", "-type", "unknown", "-o", filepath.Join(dir, "c.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "casino" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
