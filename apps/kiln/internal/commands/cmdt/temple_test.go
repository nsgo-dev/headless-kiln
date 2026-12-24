package cmdt

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
)

func TestTempleCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pyramid.glb")
	sceneOut := filepath.Join(dir, "pyramid.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"temple", "-type", "step-pyramid", "-finish", "jade-stone",
		"-tiers", "5", "-weathered", "0.4", "-seed", "19",
		"-scene", sceneOut, "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc templeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "temple" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected templeResult: %+v", doc)
	}
	if doc.Type != "step-pyramid" || doc.Style != "jade-stone" || doc.Tiers != 5 || doc.Seed != 19 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 4 || !doc.HasUVs || !doc.HasTangents {
		t.Fatalf("unexpected geometry/material summary: %+v", doc)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(data) < 12 || string(data[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(data))
	}

	sceneRaw, err := os.ReadFile(sceneOut)
	if err != nil {
		t.Fatalf("read %s: %v", sceneOut, err)
	}
	parsed, err := sceneformat.ParseWith(sceneRaw, sceneformat.ParseOptions{File: sceneOut})
	if err != nil {
		t.Fatalf("sceneformat.ParseWith: %v", err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
}

func TestTempleCLIAllTypesAndStyles(t *testing.T) {
	dir := t.TempDir()
	styles := scenetemple.TempleStyles()
	for i, preset := range scenetemple.TempleTypes() {
		st := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"temple", "-type", preset, "-finish", st, "-seed", "3", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("temple -type %s -finish %s: exit=%d stderr=%s", preset, st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), preset) || !strings.Contains(stdout.String(), st) {
			t.Errorf("stdout missing preset/style: %q", stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", preset, err)
		}
	}
}

func TestTempleCLIExplicitWeatheredZeroAndOverrides(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pagoda.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"temple", "-type", "pagoda", "-finish", "crimson-wood",
		"-tiers", "3", "-weathered", "0",
		"-width", "7", "-depth", "7", "-height", "12",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc templeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Weathered != 0 || doc.Tiers != 3 || doc.Width != 7 || doc.Height != 12 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
}

func TestTempleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "t.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"temple"}},
		{"positional arg", []string{"temple", "-o", out, "extra"}},
		{"bad ext", []string{"temple", "-o", filepath.Join(dir, "t.obj")}},
		{"unknown type", []string{"temple", "-type", "castle", "-o", out}},
		{"unknown style", []string{"temple", "-finish", "neon", "-o", out}},
		{"tiers zero", []string{"temple", "-tiers", "0", "-o", out}},
		{"tiers too high", []string{"temple", "-tiers", "20", "-o", out}},
		{"weathered negative", []string{"temple", "-weathered", "-0.2", "-o", out}},
		{"weathered over 1", []string{"temple", "-weathered", "1.5", "-o", out}},
		{"width zero", []string{"temple", "-width", "0", "-o", out}},
		{"depth negative", []string{"temple", "-depth", "-2", "-o", out}},
		{"height negative", []string{"temple", "-height", "-3", "-o", out}},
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
	code := Run([]string{"temple", "-type", "unknown", "-o", out, "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "temple" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
