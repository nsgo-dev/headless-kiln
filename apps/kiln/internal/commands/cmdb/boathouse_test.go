package cmdb

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneboathousegen"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBoathouseCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "scull_rack.glb")
	sceneOut := filepath.Join(dir, "scull_rack.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"boathouse", "-type", "scull-rack", "-finish", "oxford-cedar",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc bthsBoatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "boathouse" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected bthsBoatResult: %+v", doc)
	}
	if doc.Type != "scull-rack" || doc.Style != "oxford-cedar" || doc.Seed != 13 {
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

func TestBoathouseCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := sceneboathousegen.BoathouseStyles()
	for i, preset := range sceneboathousegen.BoathouseTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"boathouse", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("boathouse -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestBoathouseCLIDimensions(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pier.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"boathouse", "-type", "timber-pier", "-finish", "nordic-pine",
		"-width", "5.2", "-depth", "3.4", "-height", "2.4",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc bthsBoatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "nordic-pine" || doc.Type != "timber-pier" {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestBoathouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"boathouse"}},
		{"positional arg", []string{"boathouse", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"boathouse", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"boathouse", "-type", "kayak-shed", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"boathouse", "-finish", "neon", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"boathouse", "-width", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive depth", []string{"boathouse", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive height", []string{"boathouse", "-height", "-0.5", "-o", filepath.Join(dir, "a.glb")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d (stderr=%s)", ExitUsage, code, stderr.String())
			}
		})
	}
}
