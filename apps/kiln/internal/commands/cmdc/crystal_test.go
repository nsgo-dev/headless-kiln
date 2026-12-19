package cmdc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestCrystalCLISingleAndJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "cluster.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"crystal", "-type", "cluster", "-color", "azure",
		"-glow", "1.8", "-shards", "9", "-height", "2.2", "-seed", "13",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc crystalResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "crystal" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected crystalResult: %+v", doc)
	}
	if doc.Type != "cluster" || doc.Color != "azure" || doc.Glow != 1.8 || doc.Shards != 9 || doc.Seed != 13 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 3 || !doc.HasUVs || !doc.HasTangents || doc.Bounds == nil {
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

func TestCrystalCLIWithScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "portal.glb")
	sceneOut := filepath.Join(dir, "portal.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"crystal", "-type", "magic-portal", "-color", "emerald",
		"-glow", "1.5", "-seed", "7", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc crystalResult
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

func TestCrystalCLIAllTypesAndColors(t *testing.T) {
	dir := t.TempDir()
	colors := scenebiome.CrystalColors()
	for i, ct := range scenebiome.CrystalTypes() {
		col := colors[i%len(colors)]
		out := filepath.Join(dir, ct+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"crystal", "-type", ct, "-color", col, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("crystal -type %s -color %s: exit=%d stderr=%s", ct, col, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), ct) || !strings.Contains(stdout.String(), col) {
			t.Errorf("stdout missing type/color: %q", stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", ct, err)
		}
	}
}

func TestCrystalCLIGlowZero(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dark_geode.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"crystal", "-type", "geode", "-color", "frost", "-glow", "0", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc crystalResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Glow != 0 {
		t.Fatalf("expected glow=0, got %v", doc.Glow)
	}
}

func TestCrystalCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"crystal"}},
		{"positional arg", []string{"crystal", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"crystal", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"crystal", "-type", "diamond", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown color", []string{"crystal", "-color", "rainbow", "-o", filepath.Join(dir, "a.glb")}},
		{"negative glow", []string{"crystal", "-glow", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"glow too high", []string{"crystal", "-glow", "5", "-o", filepath.Join(dir, "a.glb")}},
		{"bad shards", []string{"crystal", "-shards", "-3", "-o", filepath.Join(dir, "a.glb")}},
		{"bad height", []string{"crystal", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
	code := Run([]string{"crystal", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "crystal" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
