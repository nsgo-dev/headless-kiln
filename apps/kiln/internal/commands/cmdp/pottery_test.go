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

func TestPotteryCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "ceramic-kiln.glb")
	sceneOut := filepath.Join(dir, "ceramic-kiln.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"pottery", "-type", "ceramic-kiln", "-finish", "terracotta-warm",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc ptryResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "pottery" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected ptryResult: %+v", doc)
	}
	if doc.Type != "ceramic-kiln" || doc.Style != "terracotta-warm" || doc.Seed != 13 {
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

func TestPotteryCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenetemple.PotteryStyles()
	for i, preset := range scenetemple.PotteryTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"pottery", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("pottery -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestPotteryCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "wedging.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"pottery", "-type", "wedging-table", "-finish", "cobalt-porcelain",
		"-width", "2.1", "-depth", "1.05", "-height", "1.7",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc ptryResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "cobalt-porcelain" || doc.Type != "wedging-table" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestPotteryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"pottery"}},
		{"positional arg", []string{"pottery", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"pottery", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"pottery", "-type", "glass-furnace", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"pottery", "-finish", "neon-clay", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"pottery", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"pottery", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"pottery", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
