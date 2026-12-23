package meshtr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTrackCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRailroad := filepath.Join(dir, "curved_railroad.glb")

	// JSON curved railroad run with custom colors and dimensions.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "track",
		"-style", "railroad",
		"-length", "8.0",
		"-curve", "45",
		"-rail-color", "#90969e",
		"-tie-color", "#563e28",
		"-ballast-color", "#6e6961",
		"-json",
		"-o", outRailroad,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh track railroad exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRailroad ||
		doc.Style != "railroad" || doc.Length != 8.0 || doc.Curve != 45.0 ||
		!doc.Ballast || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outRailroad)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 4 {
		t.Fatalf("expected multi-material railroad GLB, got %d materials", len(g.Materials))
	}

	// Plain text minecart run (style default ballast=false, gauge=0.75).
	outMinecart := filepath.Join(dir, "minecart.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "track",
		"-style", "minecart",
		"-o", outMinecart,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh track minecart exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outMinecart) ||
		!strings.Contains(stdout.String(), "style=minecart") ||
		!strings.Contains(stdout.String(), "gauge=0.750") ||
		!strings.Contains(stdout.String(), "ballast=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Monorail with explicit -glow=false.
	outMonorail := filepath.Join(dir, "monorail_noglow.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "track",
		"-style", "monorail",
		"-glow=false",
		"-json",
		"-o", outMonorail,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh track monorail exit %d, stderr=%s", code, stderr.String())
	}
	var monoDoc mtrkResult
	if err := json.Unmarshal(stdout.Bytes(), &monoDoc); err != nil {
		t.Fatalf("unmarshal monorail json: %v", err)
	}
	if monoDoc.Style != "monorail" || monoDoc.Glow || monoDoc.HasEmissive {
		t.Fatalf("expected monorail glow=false, got %+v", monoDoc)
	}

	// Bumper and tram smoke runs.
	for _, st := range []string{"tram", "bumper"} {
		out := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{"gen", "mesh", "track", "-style", st, "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh track %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mtrkResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || stDoc.Triangles <= 0 {
			t.Fatalf("unexpected %s doc: %+v", st, stDoc)
		}
	}
}

func TestMeshTrackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "track", "-style", "railroad"}},
		{"positional arg", []string{"gen", "mesh", "track", "extra", "-o", out}},
		{"invalid style", []string{"gen", "mesh", "track", "-style", "maglev", "-o", out}},
		{"invalid length", []string{"gen", "mesh", "track", "-length", "0.2", "-o", out}},
		{"invalid gauge", []string{"gen", "mesh", "track", "-gauge", "0.1", "-o", out}},
		{"invalid curve", []string{"gen", "mesh", "track", "-curve", "120", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
