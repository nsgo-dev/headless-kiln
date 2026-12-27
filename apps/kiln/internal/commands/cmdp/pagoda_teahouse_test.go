package cmdp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestTeahouseCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "tea-table.glb")
	sceneOut := filepath.Join(dir, "tea-table.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"pagoda", "-type", "tea-table", "-finish", "kyoto-cedar",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc teahResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "pagoda" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected teahResult: %+v", doc)
	}
	if doc.Type != "tea-table" || doc.Style != "kyoto-cedar" || doc.Seed != 13 {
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

func TestTeahouseCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenetemple.TeahouseStyles()
	for i, preset := range scenetemple.TeahouseTypes() {
		switch preset { // pagoda has these two of its own
		case "stone-lantern":
			preset = "tea-garden-lantern"
		case "bamboo-fountain":
			preset = "tea-garden-fountain"
		}
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"pagoda", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("pagoda -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestTeahouseCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bridge.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"pagoda", "-type", "garden-bridge", "-finish", "snow-hinoki",
		"-width", "5.2", "-depth", "2.1", "-height", "1.9",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc teahResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "snow-hinoki" || doc.Type != "garden-bridge" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestTeahouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"pagoda", "-type", "tea-table"}},
		{"positional arg", []string{"pagoda", "-type", "tea-table", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"pagoda", "-type", "tea-table", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"pagoda", "-type", "espresso-bar", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"pagoda", "-type", "tea-table", "-finish", "cyber-tea", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"pagoda", "-type", "tea-table", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"pagoda", "-type", "tea-table", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"pagoda", "-type", "tea-table", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
