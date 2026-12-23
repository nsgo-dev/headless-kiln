package meshk

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshKeyCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "boss_key.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "key",
		"-style", "ornate",
		"-length", "0.18",
		"-teeth", "4",
		"-metal-color", "#d4af37",
		"-accent-color", "#e62e5c",
		"-seed", "77",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh key exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mkeyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPath {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.Style != "ornate" || doc.Teeth != 4 || !doc.Gem || doc.Seed != 77 || doc.Submeshes != 2 || doc.Triangles <= 50 {
		t.Fatalf("unexpected ornate report: %+v", doc)
	}
	spanX := doc.BoundsMax[0] - doc.BoundsMin[0]
	if math.Abs(spanX-0.18) > 1e-4 {
		t.Fatalf("unexpected X span: %g (min=%v max=%v)", spanX, doc.BoundsMin, doc.BoundsMax)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s) failed: %v", outPath, err)
	}
	if len(gdoc.Materials) != 2 {
		t.Fatalf("expected 2 materials in ornate GLB, got %d", len(gdoc.Materials))
	}

	// Explicit -gem=false on ornate disables the gem submesh.
	noGemPath := filepath.Join(dir, "ornate_nogem.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "key",
		"-style", "ornate",
		"-gem=false",
		"-json",
		"-o", noGemPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh key ornate -gem=false exit %d, stderr=%s", code, stderr.String())
	}
	var noGemDoc mkeyResult
	if err := json.Unmarshal(stdout.Bytes(), &noGemDoc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if noGemDoc.Gem || noGemDoc.Submeshes != 1 {
		t.Fatalf("expected ornate -gem=false to have gem=false and 1 submesh, got %+v", noGemDoc)
	}

	// Plain text output (non-JSON) for keycard style.
	cardOut := filepath.Join(dir, "keycard.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "key",
		"-style", "keycard",
		"-teeth", "5",
		"-o", cardOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh key keycard exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=keycard") || !strings.Contains(stdout.String(), "teeth=5") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshKeyCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "key", "-style", "skeleton"}},
		{"extra positional arg", []string{"gen", "mesh", "key", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "key", "-style", "latch", "-o", outPath}},
		{"non-positive length", []string{"gen", "mesh", "key", "-length", "0", "-o", outPath}},
		{"teeth too low", []string{"gen", "mesh", "key", "-teeth", "1", "-o", outPath}},
		{"teeth too high", []string{"gen", "mesh", "key", "-teeth", "7", "-o", outPath}},
		{"bad metal color", []string{"gen", "mesh", "key", "-metal-color", "iron", "-o", outPath}},
		{"bad accent color", []string{"gen", "mesh", "key", "-accent-color", "#zzzzzz", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
