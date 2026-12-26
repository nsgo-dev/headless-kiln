package cmdr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

func TestRuinsCLISingleAndJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "pillar.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"ruins", "-type", "broken-pillar", "-era", "greek",
		"-damage", "0.6", "-moss", "0.7", "-moss-vcolor", "-height", "4.2", "-scale", "1.1",
		"-seed", "7", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc ruinsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "ruins" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected ruinsResult: %+v", doc)
	}
	if doc.Stats == nil || doc.Stats.Type != "broken-pillar" || doc.Stats.Era != "greek" || doc.Stats.Seed != 7 {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}
	if !doc.Stats.HasUVs || !doc.Stats.HasTangents || !doc.Stats.HasVertexColors {
		t.Fatalf("expected UVs, tangents, and vertex colors: %+v", doc.Stats)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(data) < 12 || string(data[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(data))
	}
}

func TestRuinsCLIAllTypesAndEras(t *testing.T) {
	dir := t.TempDir()
	eras := sceneperf.RuinEras()
	for i, rt := range sceneperf.RuinTypes() {
		era := eras[i%len(eras)]
		out := filepath.Join(dir, rt+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"ruins", "-type", rt, "-era", era, "-damage", "0.5", "-moss", "0.6", "-moss-vcolor", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("ruins -type %s -era %s: exit=%d stderr=%s", rt, era, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), rt) {
			t.Errorf("stdout missing ruin type %q: %q", rt, stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", rt, err)
		}
	}
}

func TestRuinsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"ruins"}},
		{"positional arg", []string{"ruins", "-o", filepath.Join(dir, "a.glb"), "extra"}},
		{"bad ext", []string{"ruins", "-o", filepath.Join(dir, "a.obj")}},
		{"unknown type", []string{"ruins", "-type", "pyramid", "-o", filepath.Join(dir, "a.glb")}},
		{"unknown era", []string{"ruins", "-era", "futuristic", "-o", filepath.Join(dir, "a.glb")}},
		{"bad damage", []string{"ruins", "-damage", "2.0", "-o", filepath.Join(dir, "a.glb")}},
		{"bad moss", []string{"ruins", "-moss", "-0.5", "-moss-vcolor", "-o", filepath.Join(dir, "a.glb")}},
		{"moss without its mask", []string{"ruins", "-moss", "0.5", "-o", filepath.Join(dir, "a.glb")}},
		{"bad scale", []string{"ruins", "-scale", "0", "-o", filepath.Join(dir, "a.glb")}},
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
	code := Run([]string{"ruins", "-type", "unknown", "-o", filepath.Join(dir, "a.glb"), "-json"},
		strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("json failure exit=%d, want %d", code, ExitUsage)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("json failure unmarshal: %v", err)
	}
	if env.OK || env.Command != "ruins" || env.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", env)
	}
}
