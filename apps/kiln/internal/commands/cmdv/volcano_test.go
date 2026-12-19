package cmdv

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestVolcanoCLISingleAndJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "columns.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"volcano", "-type", "basalt-columns", "-palette", "blue-fire",
		"-glow", "2.5", "-width", "4.0", "-depth", "4.0", "-height", "3.2", "-seed", "13",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc volcanoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "volcano" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected volcanoResult: %+v", doc)
	}
	if doc.Type != "basalt-columns" || doc.Palette != "blue-fire" || doc.Glow != 2.5 || doc.Seed != 13 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 4 || !doc.HasUVs || !doc.HasTangents || doc.Bounds == nil {
		t.Fatalf("unexpected geometry summary: %+v", doc)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(data) < 12 || string(data[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(data))
	}
}

func TestVolcanoCLIWithScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "diorama.glb")
	sceneOut := filepath.Join(dir, "diorama.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"volcano", "-type", "volcano-diorama", "-palette", "sulfur",
		"-glow", "2.2", "-seed", "7", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc volcanoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.SceneFile != sceneOut {
		t.Fatalf("SceneFile = %q, want %q", doc.SceneFile, sceneOut)
	}

	rawScene, err := os.ReadFile(sceneOut)
	if err != nil {
		t.Fatalf("read scene %s: %v", sceneOut, err)
	}
	sdoc, err := sceneformat.Parse(rawScene)
	if err != nil {
		t.Fatalf("sceneformat.Parse: %v", err)
	}
	if err := sceneformat.Validate(sdoc); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
}

func TestVolcanoCLIAllTypesAndPalettes(t *testing.T) {
	dir := t.TempDir()
	palettes := scenewaterbody.VolcanoPalettes()
	for i, vt := range scenewaterbody.VolcanoTypes() {
		pal := palettes[i%len(palettes)]
		out := filepath.Join(dir, vt+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"volcano", "-type", vt, "-palette", pal, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("volcano -type %s -palette %s: exit=%d stderr=%s", vt, pal, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), vt) || !strings.Contains(stdout.String(), pal) {
			t.Errorf("stdout missing type/palette: %q", stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", vt, err)
		}
	}
}

func TestVolcanoCLIGlowZero(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "cooled_fissure.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"volcano", "-type", "magma-fissure", "-palette", "ash", "-glow", "0", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc volcanoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Glow != 0 {
		t.Fatalf("expected glow=0, got %v", doc.Glow)
	}
}

func TestVolcanoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"volcano"}},
		{"positional arg", []string{"volcano", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"volcano", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"volcano", "-type", "glacier", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown palette", []string{"volcano", "-palette", "rainbow", "-o", filepath.Join(dir, "a.glb")}},
		{"negative glow", []string{"volcano", "-glow", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"glow too high", []string{"volcano", "-glow", "5", "-o", filepath.Join(dir, "a.glb")}},
		{"bad width", []string{"volcano", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"bad depth", []string{"volcano", "-depth", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"bad height", []string{"volcano", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
	code := Run([]string{"volcano", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "volcano" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
