package cmdd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestDyehouseCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dye-vat.glb")
	sceneOut := filepath.Join(dir, "dye-vat.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"dyehouse", "-type", "dye-vat", "-finish", "fez-terracotta",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc dyhsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "dyehouse" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected dyhsResult: %+v", doc)
	}
	if doc.Type != "dye-vat" || doc.Style != "fez-terracotta" || doc.Seed != 13 {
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

func TestDyehouseCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := sceneobject.DyehouseStyles()
	for i, preset := range sceneobject.DyehouseTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"dyehouse", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("dyehouse -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestDyehouseCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "drying-rack.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"dyehouse", "-type", "drying-rack", "-finish", "venetian-crimson",
		"-width", "3.0", "-depth", "1.1", "-height", "2.9",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc dyhsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "venetian-crimson" || doc.Type != "drying-rack" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestDyehouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"dyehouse"}},
		{"positional arg", []string{"dyehouse", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"dyehouse", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"dyehouse", "-type", "loom-shuttle", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"dyehouse", "-finish", "neon-pink", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"dyehouse", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"dyehouse", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"dyehouse", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
