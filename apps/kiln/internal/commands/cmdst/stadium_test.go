package cmdst

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

func TestStadiumCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bleachers.glb")
	sceneOut := filepath.Join(dir, "bleachers.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"stadium", "-type", "bleachers", "-palette", "championship", "-tiers", "7",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc stadiumResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "stadium" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected stadiumResult: %+v", doc)
	}
	if doc.Type != "bleachers" || doc.Palette != "championship" || doc.Tiers != 7 || doc.Seed != 13 {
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

func TestStadiumCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	palettes := sceneobject.StadiumPalettes()
	for i, preset := range sceneobject.StadiumTypes() {
		pal := palettes[i%len(palettes)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"stadium", "-type", preset, "-palette", pal, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("stadium -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestStadiumCLIDimensionsAndTiers(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "mini.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"stadium", "-type", "mini-stadium", "-palette", "night-neon",
		"-tiers", "8", "-width", "25.0", "-depth", "17.5", "-height", "9.5",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc stadiumResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Tiers != 8 || doc.Palette != "night-neon" || doc.Width != 25.0 || doc.Depth != 17.5 || doc.Height != 9.5 {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestStadiumCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"stadium"}},
		{"positional arg", []string{"stadium", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"stadium", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"stadium", "-type", "hockey-rink", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown palette", []string{"stadium", "-palette", "monochrome", "-o", filepath.Join(dir, "a.glb")}},
		{"tiers zero", []string{"stadium", "-tiers", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"tiers too low", []string{"stadium", "-tiers", "1", "-o", filepath.Join(dir, "a.glb")}},
		{"tiers too high", []string{"stadium", "-tiers", "13", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"stadium", "-width", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative depth", []string{"stadium", "-depth", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"stadium", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json failure envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"stadium", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "stadium" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
