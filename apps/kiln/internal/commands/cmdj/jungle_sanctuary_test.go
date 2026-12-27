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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculptgrid"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestSanctuaryCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "altar.glb")
	sceneOut := filepath.Join(dir, "altar.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"jungle", "-type", "idol-altar", "-finish", "mayan-jade",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc snctResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "jungle" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected snctResult: %+v", doc)
	}
	if doc.Type != "idol-altar" || doc.Style != "mayan-jade" || doc.Seed != 13 {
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

func TestSanctuaryCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenesculptgrid.SanctuaryStyles()
	for i, preset := range scenesculptgrid.SanctuaryTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"jungle", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("jungle -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestSanctuaryCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "basin.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"jungle", "-type", "offering-basin", "-finish", "sunken-coral",
		"-width", "2.8", "-depth", "2.8", "-height", "1.7",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc snctResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "sunken-coral" || doc.Type != "offering-basin" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestSanctuaryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"jungle", "-type", "idol-altar"}},
		{"positional arg", []string{"jungle", "-type", "idol-altar", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"jungle", "-type", "idol-altar", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"jungle", "-type", "floating-citadel", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"jungle", "-type", "idol-altar", "-finish", "cyber-chrome", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"jungle", "-type", "idol-altar", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"jungle", "-type", "idol-altar", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"jungle", "-type", "idol-altar", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
