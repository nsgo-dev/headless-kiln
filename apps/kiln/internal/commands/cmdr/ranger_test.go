package cmdr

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestRangerCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "lookout.glb")
	sceneOut := filepath.Join(dir, "lookout.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"ranger", "-type", "lookout-tower", "-finish", "cascade-cedar",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc rngrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "ranger" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected rngrResult: %+v", doc)
	}
	if doc.Type != "lookout-tower" || doc.Style != "cascade-cedar" || doc.Seed != 13 {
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

func TestRangerCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := sceneboids.RangerStyles()
	for i, preset := range sceneboids.RangerTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"ranger", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("ranger -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestRangerCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "cabin.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"ranger", "-type", "ranger-cabin", "-finish", "snowy-timber",
		"-width", "7.0", "-depth", "5.5", "-height", "4.2",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc rngrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "snowy-timber" || doc.Type != "ranger-cabin" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestRangerCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"ranger"}},
		{"positional arg", []string{"ranger", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"ranger", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"ranger", "-type", "space-station", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"ranger", "-finish", "neon-pink", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"ranger", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"ranger", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"ranger", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
