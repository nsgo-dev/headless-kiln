package cmdw

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestVineyardCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "trellis.glb")
	sceneOut := filepath.Join(dir, "trellis.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"winery", "-type", "grape-trellis", "-finish", "tuscan-sun",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc vnydResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "winery" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected vnydResult: %+v", doc)
	}
	if doc.Type != "grape-trellis" || doc.Style != "tuscan-sun" || doc.Seed != 13 {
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

func TestVineyardCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenewaterbody.VineyardStyles()
	for i, preset := range scenewaterbody.VineyardTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"winery", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("winery -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestVineyardCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "press.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"winery", "-type", "wine-press", "-finish", "bordeaux-stone",
		"-width", "2.6", "-depth", "2.6", "-height", "2.8",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc vnydResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "bordeaux-stone" || doc.Type != "wine-press" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestVineyardCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"winery", "-type", "grape-trellis"}},
		{"positional arg", []string{"winery", "-type", "grape-trellis", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"winery", "-type", "grape-trellis", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"winery", "-type", "olive-mill", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"winery", "-type", "grape-trellis", "-finish", "neon-grape", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"winery", "-type", "grape-trellis", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"winery", "-type", "grape-trellis", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"winery", "-type", "grape-trellis", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
