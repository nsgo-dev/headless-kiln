package cmdb

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenecaravangen"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestCaravanCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "silk-pavilion.glb")
	sceneOut := filepath.Join(dir, "silk-pavilion.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"bazaar", "-type", "silk-pavilion", "-finish", "samarkand-crimson",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc crvnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "bazaar" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected crvnResult: %+v", doc)
	}
	if doc.Type != "silk-pavilion" || doc.Style != "samarkand-crimson" || doc.Seed != 13 {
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

func TestCaravanCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenecaravangen.CaravanStyles()
	for i, preset := range scenecaravangen.CaravanTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"bazaar", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("bazaar -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestCaravanCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "carpet-divan.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"bazaar", "-type", "carpet-divan", "-finish", "saffron-gold",
		"-width", "3.0", "-depth", "2.2", "-height", "1.05",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc crvnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "saffron-gold" || doc.Type != "carpet-divan" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestCaravanCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"bazaar", "-type", "silk-pavilion"}},
		{"positional arg", []string{"bazaar", "-type", "silk-pavilion", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"bazaar", "-type", "silk-pavilion", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"bazaar", "-type", "mirage-palace", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"bazaar", "-type", "silk-pavilion", "-finish", "neon-oasis", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"bazaar", "-type", "silk-pavilion", "-width", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative depth", []string{"bazaar", "-type", "silk-pavilion", "-depth", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"bazaar", "-type", "silk-pavilion", "-height", "-0.5", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("args=%v: exit=%d, want ExitUsage (%d), stderr=%s", tc.args, code, ExitUsage, stderr.String())
			}
		})
	}
}
