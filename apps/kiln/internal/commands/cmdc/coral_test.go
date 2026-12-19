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

func TestCoralCLISingleAndJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "staghorn.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"coral", "-type", "staghorn-coral", "-zone", "tropical",
		"-glow", "1.6", "-width", "3.2", "-depth", "3.0", "-height", "2.8",
		"-seed", "11", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc coralResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "coral" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected coralResult: %+v", doc)
	}
	if doc.Type != "staghorn-coral" || doc.Zone != "tropical" || doc.Glow != 1.6 || doc.Seed != 11 {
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

func TestCoralCLIWithScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "reef.glb")
	sceneOut := filepath.Join(dir, "reef.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"coral", "-type", "reef-diorama", "-zone", "abyssal",
		"-glow", "2.0", "-seed", "5", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc coralResult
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

func TestCoralCLIAllTypesAndZones(t *testing.T) {
	dir := t.TempDir()
	zones := scenebiome.CoralZones()
	for i, ct := range scenebiome.CoralTypes() {
		z := zones[i%len(zones)]
		out := filepath.Join(dir, ct+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"coral", "-type", ct, "-zone", z, "-seed", "3", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("coral -type %s -zone %s: exit=%d stderr=%s", ct, z, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), ct) || !strings.Contains(stdout.String(), z) {
			t.Errorf("stdout missing type/zone: %q", stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", ct, err)
		}
	}
}

func TestCoralCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"coral"}},
		{"positional arg", []string{"coral", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"coral", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"coral", "-type", "whale", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown zone", []string{"coral", "-zone", "desert", "-o", filepath.Join(dir, "a.glb")}},
		{"negative glow", []string{"coral", "-glow", "-0.2", "-o", filepath.Join(dir, "a.glb")}},
		{"glow too high", []string{"coral", "-glow", "4.0", "-o", filepath.Join(dir, "a.glb")}},
		{"bad width", []string{"coral", "-width", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"bad depth", []string{"coral", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"bad height", []string{"coral", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
	code := Run([]string{"coral", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "coral" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
