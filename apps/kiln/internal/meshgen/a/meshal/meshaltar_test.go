package meshal

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshAltarCLIJSON(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "temple.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"gen", "mesh", "altar", "-style", "temple", "-seed", "19", "-o", out, "-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc maltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.File != out || doc.Bytes <= 0 {
		t.Fatalf("unexpected maltResult: %+v", doc)
	}
	if doc.Style != authorcore.MeshAltarTemple || doc.Seed != 19 {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if !doc.Steps || !doc.Candles || !doc.Glow || !doc.HasEmissive {
		t.Fatalf("expected default toggles true: %+v", doc)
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

func TestMeshAltarCLIAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authorcore.MeshAltarStyles() {
		out := filepath.Join(dir, string(style)+".glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"gen", "mesh", "altar", "-style", string(style), "-seed", "5", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("gen mesh altar -style %s: exit=%d stderr=%s", style, code, stderr.String())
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

func TestMeshAltarCLITogglesAndColors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "enchant.glb")
	var stdout, stderr bytes.Buffer

	code := Run([]string{
		"gen", "mesh", "altar",
		"-style", "enchant",
		"-width", "2.2",
		"-depth", "1.1",
		"-height", "1.3",
		"-steps=false",
		"-candles=false",
		"-glow=false",
		"-stone-color", "#334155",
		"-cloth-color", "#1E3A8A",
		"-accent-color", "#38BDF8",
		"-o", out,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d, stderr=%s", code, stderr.String())
	}

	var doc maltResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	if doc.Style != authorcore.MeshAltarEnchant || doc.Width != 2.2 || doc.Depth != 1.1 || doc.Height != 1.3 {
		t.Fatalf("unexpected overrides: %+v", doc)
	}
	if doc.Steps || doc.Candles || doc.Glow || doc.HasEmissive {
		t.Fatalf("expected toggles false: steps=%v candles=%v glow=%v hasEmissive=%v", doc.Steps, doc.Candles, doc.Glow, doc.HasEmissive)
	}
	if doc.StoneColor != "#334155" || doc.ClothColor != "#1E3A8A" || doc.AccentColor != "#38BDF8" {
		t.Fatalf("unexpected colors: stone=%s cloth=%s accent=%s", doc.StoneColor, doc.ClothColor, doc.AccentColor)
	}
}

func TestMeshAltarCLIValidation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")
	cases := [][]string{
		{"gen", "mesh", "altar"},
		{"gen", "mesh", "altar", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "mesh", "altar", "-style", "unknown", "-o", out},
		{"gen", "mesh", "altar", "-width", "-1", "-o", out},
		{"gen", "mesh", "altar", "-depth", "0", "-o", out},
		{"gen", "mesh", "altar", "-height", "-0.5", "-o", out},
		{"gen", "mesh", "altar", "-stone-color", "zzzzzz", "-o", out},
		{"gen", "mesh", "altar", "-o", out, "extra-arg"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
