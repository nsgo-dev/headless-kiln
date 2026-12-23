package meshwa

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshWaterwheelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outOvershot := filepath.Join(dir, "overshot.glb")

	// JSON overshot run with stand, flume, angle, and custom colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "waterwheel",
		"-style", "overshot",
		"-radius", "2.0",
		"-width", "0.8",
		"-buckets", "20",
		"-angle", "18",
		"-stand",
		"-flume",
		"-wood-color", "#624328",
		"-metal-color", "#3b3e44",
		"-json",
		"-o", outOvershot,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh waterwheel overshot exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwwlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outOvershot ||
		doc.Style != "overshot" || doc.Buckets != 20 || doc.Angle != 18 ||
		!doc.Stand || !doc.Flume || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outOvershot)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 4 {
		t.Fatalf("expected multi-material waterwheel GLB, got %d materials", len(g.Materials))
	}

	// Plain text run for all remaining styles.
	for _, st := range []string{"undershot", "noria", "steampunk", "paddleboat"} {
		outPath := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "waterwheel",
			"-style", st,
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh waterwheel %s exit %d, stderr=%s", st, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) ||
			!strings.Contains(stdout.String(), "style="+st) ||
			!strings.Contains(stdout.String(), "stand=false") {
			t.Fatalf("unexpected plain stdout for %s: %q", st, stdout.String())
		}
	}
}

func TestMeshWaterwheelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "waterwheel"}},
		{"extra positional arg", []string{"gen", "mesh", "waterwheel", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "waterwheel", "-style", "turbine", "-o", out}},
		{"radius too small", []string{"gen", "mesh", "waterwheel", "-radius", "0.1", "-o", out}},
		{"width too large", []string{"gen", "mesh", "waterwheel", "-width", "9", "-o", out}},
		{"buckets too low", []string{"gen", "mesh", "waterwheel", "-buckets", "4", "-o", out}},
		{"buckets too high", []string{"gen", "mesh", "waterwheel", "-buckets", "48", "-o", out}},
		{"bad wood color", []string{"gen", "mesh", "waterwheel", "-wood-color", "nothex", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
