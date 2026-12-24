package cmdc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/scenecanyongen"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestCanyonCLISingleAndJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "mesa.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"canyon", "-type", "mesa-butte", "-finish", "utah-ochre",
		"-width", "14.0", "-depth", "11.0", "-height", "7.2", "-seed", "13",
		"-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc cnynResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "canyon" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected cnynResult: %+v", doc)
	}
	if doc.Type != "mesa-butte" || doc.Style != "utah-ochre" || doc.Seed != 13 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 4 || !doc.HasUVs || !doc.HasTangents {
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

func TestCanyonCLIWithScene(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "diorama.glb")
	sceneOut := filepath.Join(dir, "diorama.scene.yaml")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"canyon", "-type", "canyon-diorama", "-finish", "moonlit-slate",
		"-seed", "7", "-o", out, "-scene", sceneOut, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc cnynResult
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

func TestCanyonCLIAllTypesAndStyles(t *testing.T) {
	dir := t.TempDir()
	styles := scenecanyongen.CanyonStyles()
	for i, ct := range scenecanyongen.CanyonTypes() {
		st := styles[i%len(styles)]
		out := filepath.Join(dir, ct+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"canyon", "-type", ct, "-finish", st, "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("canyon -type %s -finish %s: exit=%d stderr=%s", ct, st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), ct) || !strings.Contains(stdout.String(), st) {
			t.Errorf("stdout missing type/style: %q", stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", ct, err)
		}
	}
}

func TestCanyonCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"canyon"}},
		{"positional arg", []string{"canyon", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"canyon", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"canyon", "-type", "glacier", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown style", []string{"canyon", "-finish", "neon", "-o", filepath.Join(dir, "a.glb")}},
		{"zero width", []string{"canyon", "-width", "0", "-o", filepath.Join(dir, "a.glb")}},
		{"bad width", []string{"canyon", "-width", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"bad depth", []string{"canyon", "-depth", "-2", "-o", filepath.Join(dir, "a.glb")}},
		{"bad height", []string{"canyon", "-height", "-2", "-o", filepath.Join(dir, "a.glb")}},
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
	code := Run([]string{"canyon", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "canyon" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
