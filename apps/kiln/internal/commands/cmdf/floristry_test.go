package cmdf

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefloristry"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestFloristryCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "floral-cooler.glb")
	sceneOut := filepath.Join(dir, "floral-cooler.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"floristry", "-type", "floral-cooler", "-finish", "parisian-pastel",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc flrsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "floristry" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected flrsResult: %+v", doc)
	}
	if doc.Type != "floral-cooler" || doc.Style != "parisian-pastel" || doc.Seed != 13 {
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

func TestFloristryCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenefloristry.FloristryStyles()
	for i, preset := range scenefloristry.FloristryTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"floristry", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("floristry -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestFloristryCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "flower-cart.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"floristry", "-type", "flower-cart", "-finish", "terracotta-bloom",
		"-width", "2.1", "-depth", "1.1", "-height", "2.3",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc flrsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "terracotta-bloom" || doc.Type != "flower-cart" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestFloristryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"floristry"}},
		{"positional arg", []string{"floristry", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"floristry", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"floristry", "-type", "greenhouse-dome", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"floristry", "-finish", "neon-cactus", "-o", filepath.Join(dir, "a.glb")}},
		{"negative width", []string{"floristry", "-width", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"zero depth", []string{"floristry", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"floristry", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
