package cmdb

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenebarbershopgen"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBarbershopCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "chair.glb")
	sceneOut := filepath.Join(dir, "chair.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"barbershop", "-type", "barber-chair", "-finish", "brooklyn-crimson",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc brbrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "barbershop" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected brbrResult: %+v", doc)
	}
	if doc.Type != "barber-chair" || doc.Style != "brooklyn-crimson" || doc.Seed != 13 {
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

func TestBarbershopCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenebarbershopgen.BarbershopStyles()
	for i, preset := range scenebarbershopgen.BarbershopTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"barbershop", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("barbershop -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestBarbershopCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pole.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"barbershop", "-type", "barber-pole", "-finish", "vintage-mint",
		"-width", "0.42", "-depth", "0.48", "-height", "1.25",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc brbrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "vintage-mint" || doc.Type != "barber-pole" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestBarbershopCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"barbershop"}},
		{"positional arg", []string{"barbershop", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"barbershop", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"barbershop", "-type", "sauna-bench", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"barbershop", "-finish", "neon-velvet", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"barbershop", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"barbershop", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"barbershop", "-height", "-1", "-o", filepath.Join(dir, "a.glb")}},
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
