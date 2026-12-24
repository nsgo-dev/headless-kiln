package cmdc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
)

func TestCastleCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "throne.glb")
	sceneOut := filepath.Join(dir, "throne.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"castle", "-type", "royal-throne", "-finish", "royal-crimson",
		"-seed", "19", "-scene", sceneOut, "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc cstlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "castle" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected cstlResult: %+v", doc)
	}
	if doc.Type != "royal-throne" || doc.Style != "royal-crimson" || doc.Seed != 19 {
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

func TestCastleCLIAllTypesAndStyles(t *testing.T) {
	dir := t.TempDir()
	styles := scenebiome.CastleStyles()
	for i, preset := range scenebiome.CastleTypes() {
		st := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"castle", "-type", preset, "-finish", st, "-seed", "3", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("castle -type %s -finish %s: exit=%d stderr=%s", preset, st, code, stderr.String())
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

func TestCastleCLIDimensionOverrides(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "banquet.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"castle", "-type", "banquet-table", "-finish", "golden-sun",
		"-width", "6", "-depth", "2.6", "-height", "1.6",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc cstlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Width != 6 || doc.Depth != 2.6 || doc.Height != 1.6 {
		t.Fatalf("unexpected doc dims: %+v", doc)
	}
}

func TestCastleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "c.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"castle"}},
		{"positional arg", []string{"castle", "-o", out, "extra"}},
		{"bad ext", []string{"castle", "-o", filepath.Join(dir, "c.obj")}},
		{"unknown type", []string{"castle", "-type", "spaceship", "-o", out}},
		{"unknown style", []string{"castle", "-finish", "plastic", "-o", out}},
		{"width zero", []string{"castle", "-width", "0", "-o", out}},
		{"depth negative", []string{"castle", "-depth", "-2", "-o", out}},
		{"height negative", []string{"castle", "-height", "-3", "-o", out}},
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
	code := Run([]string{"castle", "-type", "unknown", "-o", out, "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "castle" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
