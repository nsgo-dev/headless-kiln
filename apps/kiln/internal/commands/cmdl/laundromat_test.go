package cmdl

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

func TestLaundromatCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "washers.glb")
	sceneOut := filepath.Join(dir, "washers.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"laundromat", "-type", "washer-bank", "-finish", "retro-mint",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc lndmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "laundromat" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected lndmResult: %+v", doc)
	}
	if doc.Type != "washer-bank" || doc.Style != "retro-mint" || doc.Seed != 13 {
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

func TestLaundromatCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenetemple.LaundromatStyles()
	for i, preset := range scenetemple.LaundromatTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"laundromat", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("laundromat -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestLaundromatCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "table.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"laundromat", "-type", "folding-table", "-finish", "midnight-neon",
		"-width", "2.6", "-depth", "1.1", "-height", "0.95",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc lndmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "midnight-neon" || doc.Type != "folding-table" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestLaundromatCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"laundromat"}},
		{"positional arg", []string{"laundromat", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"laundromat", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"laundromat", "-type", "ironing-board", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"laundromat", "-finish", "cyber-gold", "-o", filepath.Join(dir, "a.glb")}},
		{"negative width", []string{"laundromat", "-width", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"zero depth", []string{"laundromat", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"laundromat", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
