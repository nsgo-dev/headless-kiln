package cmdn

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneoffice"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestNewsstandCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "kiosk.glb")
	sceneOut := filepath.Join(dir, "kiosk.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"newsstand", "-type", "corner-newsstand", "-finish", "manhattan-green",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc nwstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "newsstand" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected nwstResult: %+v", doc)
	}
	if doc.Type != "corner-newsstand" || doc.Style != "manhattan-green" || doc.Seed != 13 {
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

func TestNewsstandCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := sceneoffice.NewsstandStyles()
	for i, preset := range sceneoffice.NewsstandTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"newsstand", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("newsstand -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestNewsstandCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "booth.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"newsstand", "-type", "phone-booth", "-finish", "london-red",
		"-width", "1.15", "-depth", "1.15", "-height", "2.65",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc nwstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "london-red" || doc.Type != "phone-booth" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestNewsstandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"newsstand"}},
		{"positional arg", []string{"newsstand", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"newsstand", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"newsstand", "-type", "hotdog-cart", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"newsstand", "-finish", "cyber-pink", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"newsstand", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"newsstand", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"newsstand", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
