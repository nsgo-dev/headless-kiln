package meshcu

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshCurtainCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStage := filepath.Join(dir, "stage_curtain.glb")

	// JSON theater stage curtain run with custom dimensions, folds, open fraction, and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "curtain",
		"-style", "stage",
		"-width", "4.0",
		"-height", "3.2",
		"-open", "0.5",
		"-folds", "10",
		"-cloth-color", "#7a1220",
		"-rod-color", "#2b2622",
		"-trim-color", "#e0b844",
		"-seed", "99",
		"-json",
		"-o", outStage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh curtain exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mctnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStage ||
		doc.Style != "stage" || doc.Folds != 10 || doc.Open != 0.5 ||
		!doc.Rod || doc.Submeshes != 3 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outStage)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials (cloth, rod, trim), got %d", len(g.Materials))
	}

	// Plain text sheer curtain with -rod=false and -wind=0.8.
	outSheer := filepath.Join(dir, "sheer_curtain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "curtain",
		"-style", "sheer",
		"-open", "0.2",
		"-wind", "0.8",
		"-rod=false",
		"-o", outSheer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh curtain sheer exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSheer) ||
		!strings.Contains(stdout.String(), "style=sheer") ||
		!strings.Contains(stdout.String(), "rod=false") ||
		!strings.Contains(stdout.String(), "submeshes=1") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	dataSheer, err := os.ReadFile(outSheer)
	if err != nil {
		t.Fatalf("read sheer glb: %v", err)
	}
	gSheer, err := gltf.Load(dataSheer, nil)
	if err != nil {
		t.Fatalf("gltf.Load sheer failed: %v", err)
	}
	if len(gSheer.Materials) != 1 {
		t.Fatalf("expected 1 glTF material for sheer without rod, got %d", len(gSheer.Materials))
	}
}

func TestMeshCurtainCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "curtain"},
		{"gen", "mesh", "curtain", "extra.glb", "-o", outPath},
		{"gen", "mesh", "curtain", "-style", "unknown", "-o", outPath},
		{"gen", "mesh", "curtain", "-width", "0", "-o", outPath},
		{"gen", "mesh", "curtain", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "curtain", "-open", "-0.1", "-o", outPath},
		{"gen", "mesh", "curtain", "-open", "1.5", "-o", outPath},
		{"gen", "mesh", "curtain", "-folds", "2", "-o", outPath},
		{"gen", "mesh", "curtain", "-folds", "17", "-o", outPath},
		{"gen", "mesh", "curtain", "-wind", "-0.2", "-o", outPath},
		{"gen", "mesh", "curtain", "-wind", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, flagName := range []string{"-cloth-color", "-rod-color", "-trim-color"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "curtain", flagName, "bad", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("bad %s: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
