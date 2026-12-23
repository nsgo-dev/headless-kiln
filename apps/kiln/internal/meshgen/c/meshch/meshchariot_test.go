package meshch

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshChariotCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRoman := filepath.Join(dir, "roman_chariot.glb")

	// JSON roman run with scythes, custom spokes, colors, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "chariot",
		"-style", "roman",
		"-length", "1.9",
		"-spokes", "12",
		"-scythes",
		"-body-color", "#7d4a28",
		"-trim-color", "#d4a63a",
		"-wheel-color", "#5c3a21",
		"-seed", "7",
		"-json",
		"-o", outRoman,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chariot roman exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outRoman ||
		doc.Style != "roman" || doc.Length != 1.9 || doc.Spokes != 12 ||
		!doc.Scythes || doc.Seed != 7 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outRoman)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 4 {
		t.Fatalf("expected multi-material chariot GLB, got %d materials", len(g.Materials))
	}

	// Plain text carriage run with default length.
	outCarriage := filepath.Join(dir, "royal_carriage.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "chariot",
		"-style", "carriage",
		"-spokes", "14",
		"-o", outCarriage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chariot carriage exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCarriage) ||
		!strings.Contains(stdout.String(), "style=carriage") ||
		!strings.Contains(stdout.String(), "spokes=14") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Exercise remaining styles via CLI: stagecoach, sled, rickshaw.
	for _, st := range []string{"stagecoach", "sled", "rickshaw"} {
		outPath := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "chariot",
			"-style", st,
			"-json",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh chariot %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mchtResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || stDoc.Triangles <= 0 {
			t.Fatalf("unexpected %s doc: %+v", st, stDoc)
		}
	}
}

func TestMeshChariotCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_output", []string{"gen", "mesh", "chariot"}},
		{"positional_arg", []string{"gen", "mesh", "chariot", "-o", outPath, "extra"}},
		{"bad_style", []string{"gen", "mesh", "chariot", "-style", "hovercraft", "-o", outPath}},
		{"bad_length", []string{"gen", "mesh", "chariot", "-length", "0.2", "-o", outPath}},
		{"bad_spokes_low", []string{"gen", "mesh", "chariot", "-spokes", "4", "-o", outPath}},
		{"bad_spokes_high", []string{"gen", "mesh", "chariot", "-spokes", "24", "-o", outPath}},
		{"bad_color", []string{"gen", "mesh", "chariot", "-body-color", "invalid", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK", tc.name)
			}
		})
	}
}
