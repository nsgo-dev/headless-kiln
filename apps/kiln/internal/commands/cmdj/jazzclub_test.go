package cmdj

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestJazzclubCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "grand-piano.glb")
	sceneOut := filepath.Join(dir, "grand-piano.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"jazzclub", "-type", "grand-piano", "-finish", "blue-note-indigo",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc jzzcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "jazzclub" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected jzzcResult: %+v", doc)
	}
	if doc.Type != "grand-piano" || doc.Style != "blue-note-indigo" || doc.Seed != 13 {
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

func TestJazzclubCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenevertex.JazzclubStyles()
	for i, preset := range scenevertex.JazzclubTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"jazzclub", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("jazzclub -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestJazzclubCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "velvet-booth.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"jazzclub", "-type", "velvet-booth", "-finish", "harlem-amber",
		"-width", "2.4", "-depth", "1.6", "-height", "1.5",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc jzzcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "harlem-amber" || doc.Type != "velvet-booth" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestJazzclubCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"jazzclub"}},
		{"positional arg", []string{"jazzclub", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"jazzclub", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"jazzclub", "-type", "saxophone-closet", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"jazzclub", "-finish", "disco-chrome", "-o", filepath.Join(dir, "a.glb")}},
		{"negative width", []string{"jazzclub", "-width", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"zero depth", []string{"jazzclub", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"jazzclub", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
