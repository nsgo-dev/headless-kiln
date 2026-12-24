package cmda

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestAquariumCLISingleAndJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "tunnel.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"aquarium", "-type", "glass-tunnel", "-finish", "deep-ocean",
		"-width", "4.0", "-depth", "6.0", "-height", "3.4",
		"-seed", "11", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc aqrmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "aquarium" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected aqrmResult: %+v", doc)
	}
	if doc.Type != "glass-tunnel" || doc.Style != "deep-ocean" || doc.Seed != 11 {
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

func TestAquariumCLIWithScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "hall.glb")
	sceneOut := filepath.Join(dir, "hall.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"aquarium", "-type", "aquarium-hall", "-finish", "bioluminescent",
		"-seed", "5", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc aqrmResult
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

func TestAquariumCLIAllTypesAndStyles(t *testing.T) {
	dir := t.TempDir()
	styles := sceneclinic.AquariumStyles()
	for i, preset := range sceneclinic.AquariumTypes() {
		st := styles[i%len(styles)]
		out := filepath.Join(dir, preset+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"aquarium", "-type", preset, "-finish", st, "-seed", "3", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("aquarium -type %s -finish %s: exit=%d stderr=%s", preset, st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), preset) || !strings.Contains(stdout.String(), st) {
			t.Errorf("stdout missing type/style: %q", stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", preset, err)
		}
	}
}

func TestAquariumCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"aquarium"}},
		{"positional arg", []string{"aquarium", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"aquarium", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"aquarium", "-type", "whale-tank", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"aquarium", "-finish", "desert", "-o", filepath.Join(dir, "a.glb")}},
		{"bad width", []string{"aquarium", "-width", "-1", "-o", filepath.Join(dir, "a.glb")}},
		{"bad depth", []string{"aquarium", "-depth", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"bad height", []string{"aquarium", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
	code := Run([]string{"aquarium", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "aquarium" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
