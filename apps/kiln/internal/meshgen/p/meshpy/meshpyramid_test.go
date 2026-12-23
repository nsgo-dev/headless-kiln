package meshpy

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshrocket"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPyramidCLIJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "egyptian.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"gen", "mesh", "pyramid", "-style", "egyptian", "-base", "18", "-height", "12", "-seed", "11", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc mpyrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected mpyrResult: %+v", doc)
	}
	if doc.Style != authormeshrocket.MeshPyramidEgyptian || doc.Base != 18 || doc.Height != 12 || doc.Seed != 11 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if !doc.Capstone || doc.Glow || doc.HasEmissive {
		t.Fatalf("unexpected egyptian defaults: capstone=%v glow=%v hasEmissive=%v", doc.Capstone, doc.Glow, doc.HasEmissive)
	}
	if doc.Triangles <= 0 || len(doc.Materials) < 4 || !doc.HasUVs || !doc.HasTangents {
		t.Fatalf("unexpected geometry/material summary: %+v", doc)
	}

	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read %s: %v", out, err)
	}
	if len(raw) < 12 || string(raw[:4]) != "glTF" {
		t.Fatalf("invalid GLB header: len=%d", len(raw))
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load(%s): %v", out, err)
	}
}

func TestMeshPyramidCLIAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authormeshrocket.MeshPyramidStyles() {
		out := filepath.Join(dir, string(style)+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "pyramid", "-style", string(style), "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("gen mesh pyramid -style %s: exit=%d stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), string(style)) {
			t.Errorf("stdout missing style %q: %q", style, stdout.String())
		}
		info, err := os.Stat(out)
		if err != nil || info.Size() < 12 {
			t.Fatalf("missing or empty GLB for %s: err=%v", style, err)
		}
	}
}

func TestMeshPyramidCLIScifiGlowDefaultAndOverrides(t *testing.T) {
	dir := t.TempDir()

	// scifi should default glow=true when -glow is omitted.
	outDefault := filepath.Join(dir, "scifi_default.glb")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "mesh", "pyramid", "-style", "scifi", "-o", outDefault, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("scifi default exit=%d, stderr=%s", code, stderr.String())
	}
	var docDef mpyrResult
	if err := json.Unmarshal(stdout.Bytes(), &docDef); err != nil {
		t.Fatalf("unmarshal scifi default: %v", err)
	}
	if !docDef.Glow || !docDef.HasEmissive {
		t.Fatalf("expected scifi default glow=true and hasEmissive=true: %+v", docDef)
	}

	// Explicit -glow=false, -tiers, -capstone=false, and custom colors.
	outCustom := filepath.Join(dir, "mayan_custom.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "mesh", "pyramid",
		"-style", "mayan",
		"-base", "20",
		"-height", "14",
		"-tiers", "9",
		"-capstone=false",
		"-glow=true",
		"-stone-color", "#778899",
		"-trim-color", "#445566",
		"-accent-color", "#FFAA00",
		"-o", outCustom,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("mayan custom exit=%d, stderr=%s", code, stderr.String())
	}
	var docCustom mpyrResult
	if err := json.Unmarshal(stdout.Bytes(), &docCustom); err != nil {
		t.Fatalf("unmarshal mayan custom: %v", err)
	}
	if docCustom.Tiers != 9 || docCustom.Capstone || !docCustom.Glow || !docCustom.HasEmissive {
		t.Fatalf("unexpected custom toggles: %+v", docCustom)
	}
	if docCustom.StoneColor != "#778899" || docCustom.TrimColor != "#445566" || docCustom.AccentColor != "#FFAA00" {
		t.Fatalf("unexpected custom colors: stone=%s trim=%s accent=%s", docCustom.StoneColor, docCustom.TrimColor, docCustom.AccentColor)
	}
}

func TestMeshPyramidCLIValidation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")
	cases := [][]string{
		{"gen", "mesh", "pyramid"},
		{"gen", "mesh", "pyramid", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "pyramid", "-style", "unknown", "-o", out},
		{"gen", "mesh", "pyramid", "-base", "-1", "-o", out},
		{"gen", "mesh", "pyramid", "-height", "0", "-o", out},
		{"gen", "mesh", "pyramid", "-tiers", "2", "-o", out},
		{"gen", "mesh", "pyramid", "-tiers", "13", "-o", out},
		{"gen", "mesh", "pyramid", "-stone-color", "zzzzzz", "-o", out},
		{"gen", "mesh", "pyramid", "-o", out, "extra-arg"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
