package cmde

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenefactory"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestExcavationCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "trench.glb")
	sceneOut := filepath.Join(dir, "trench.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"excavation", "-type", "grid-trench", "-finish", "sahara-sand",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc excvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "excavation" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected excvResult: %+v", doc)
	}
	if doc.Type != "grid-trench" || doc.Style != "sahara-sand" || doc.Seed != 13 {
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

func TestExcavationCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenefactory.ExcavationStyles()
	for i, preset := range scenefactory.ExcavationTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"excavation", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("excavation -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestExcavationCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "canopy.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"excavation", "-type", "shade-canopy", "-finish", "jungle-clay",
		"-width", "4.8", "-depth", "4.0", "-height", "3.0",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc excvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "jungle-clay" || doc.Type != "shade-canopy" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestExcavationCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"excavation"}},
		{"positional arg", []string{"excavation", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"excavation", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"excavation", "-type", "submarine", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"excavation", "-finish", "neon-purple", "-o", filepath.Join(dir, "a.glb")}},
		{"negative width", []string{"excavation", "-width", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"zero depth", []string{"excavation", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"excavation", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
