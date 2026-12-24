package cmdb

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenebowlinggen"
)

func TestBowlingCLISingleJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "lane.glb")
	sceneOut := filepath.Join(dir, "lane.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"bowling", "-type", "bowling-lane", "-finish", "cosmic-neon",
		"-seed", "13", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc bwlgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "bowling" || doc.File != out || doc.SceneFile != sceneOut || doc.Bytes <= 0 {
		t.Fatalf("unexpected bwlgResult: %+v", doc)
	}
	if doc.Type != "bowling-lane" || doc.Style != "cosmic-neon" || doc.Seed != 13 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 5 || !doc.HasUVs || !doc.HasTangents || !doc.HasEmissive {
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

func TestBowlingCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	styles := scenebowlinggen.BowlingStyles()
	for i, preset := range scenebowlinggen.BowlingTypes() {
		style := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"bowling", "-type", preset, "-finish", style, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("bowling -type %s: exit=%d stderr=%s", preset, code, stderr.String())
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

func TestBowlingCLIDimensionOverrides(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "sofa.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"bowling", "-type", "lounge-sofa", "-finish", "dive-alley",
		"-width", "2.8", "-depth", "2.2", "-height", "1.15",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc bwlgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != "dive-alley" || doc.Width < 2.4 || doc.Height < 1.0 {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
}

func TestBowlingCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"bowling"}},
		{"positional arg", []string{"bowling", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"bowling", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"bowling", "-type", "air-hockey", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"bowling", "-finish", "steampunk", "-o", filepath.Join(dir, "a.glb")}},
		{"non-positive width", []string{"bowling", "-width", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"negative depth", []string{"bowling", "-depth", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"negative height", []string{"bowling", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
	code := Run([]string{"bowling", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "bowling" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
