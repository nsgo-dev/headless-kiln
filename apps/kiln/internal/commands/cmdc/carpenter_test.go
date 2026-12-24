package cmdc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenecarpentergen"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestCarpenterCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "band-saw.glb")
	sceneOut := filepath.Join(dir, "band-saw.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"carpenter", "-type", "band-saw", "-finish", "heritage-maple",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc crpnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "carpenter" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected crpnResult: %+v", doc)
	}
	if doc.Type != "band-saw" || doc.Style != "heritage-maple" || doc.Seed != 13 {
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

func TestCarpenterCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenecarpentergen.CarpenterStyles()
	for i, preset := range scenecarpentergen.CarpenterTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"carpenter", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("carpenter -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestCarpenterCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "wood-lathe.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"carpenter", "-type", "wood-lathe", "-finish", "industrial-teal",
		"-width", "1.9", "-depth", "0.7", "-height", "1.4",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc crpnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "industrial-teal" || doc.Type != "wood-lathe" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestCarpenterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"carpenter"}},
		{"positional arg", []string{"carpenter", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"carpenter", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"carpenter", "-type", "table-router", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"carpenter", "-finish", "neon-plywood", "-o", filepath.Join(dir, "a.glb")}},
		{"negative width", []string{"carpenter", "-width", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"zero depth", []string{"carpenter", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"carpenter", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
