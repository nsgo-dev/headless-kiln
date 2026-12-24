package cmdb

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenebrewerygen"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBreweryCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "mash-tun.glb")
	sceneOut := filepath.Join(dir, "mash-tun.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"brewery", "-type", "mash-tun", "-finish", "copper-heritage",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc brwyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "brewery" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected brwyResult: %+v", doc)
	}
	if doc.Type != "mash-tun" || doc.Style != "copper-heritage" || doc.Seed != 13 {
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

func TestBreweryCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenebrewerygen.BreweryStyles()
	for i, preset := range scenebrewerygen.BreweryTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"brewery", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("brewery -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestBreweryCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "taproom-bar.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"brewery", "-type", "taproom-bar", "-finish", "bavarian-oak",
		"-width", "3.6", "-depth", "1.4", "-height", "2.6",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc brwyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "bavarian-oak" || doc.Type != "taproom-bar" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestBreweryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"brewery"}},
		{"positional arg", []string{"brewery", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"brewery", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"brewery", "-type", "espresso-machine", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"brewery", "-finish", "neon-lime", "-o", filepath.Join(dir, "a.glb")}},
		{"negative width", []string{"brewery", "-width", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"zero depth", []string{"brewery", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"brewery", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
