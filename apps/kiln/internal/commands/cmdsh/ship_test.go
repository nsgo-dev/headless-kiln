package cmdsh

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestShipCLIAllTypes(t *testing.T) {
	dir := t.TempDir()
	for _, sType := range scenebiome.ShipTypes() {
		t.Run(sType, func(t *testing.T) {
			outPath := filepath.Join(dir, sType+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"ship",
				"-type", sType,
				"-palette", "royal",
				"-sails", "full",
				"-seed", "11",
				"-o", outPath,
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln ship -type %s failed (exit %d): %s", sType, code, stderr.String())
			}

			var doc shipResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "ship" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Type != sType || doc.Palette != "royal" || doc.Sails != "full" {
				t.Fatalf("unexpected type/palette/sails: got %s/%s/%s", doc.Type, doc.Palette, doc.Sails)
			}
			if doc.Triangles == 0 || doc.Vertices == 0 || doc.Bytes == 0 {
				t.Fatalf("empty output stats: %+v", doc)
			}
			if !doc.HasUVs || !doc.HasTangents {
				t.Fatalf("%s: expected hasUVs and hasTangents true", sType)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s: expected keel grounded at Y=0, got %.4f", sType, doc.Bounds.Min[1])
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			if len(raw) != doc.Bytes || !bytes.Equal(raw[:4], []byte("glTF")) {
				t.Fatalf("invalid GLB file written for %s", sType)
			}
		})
	}
}

func TestShipCLISceneAndWaterline(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "longship.glb")
	scenePath := filepath.Join(dir, "longship.scene.yaml")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"ship",
		"-type", "longship",
		"-length", "20",
		"-sails", "furled",
		"-palette", "nordic",
		"-waterline",
		"-scene", scenePath,
		"-seed", "23",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln ship with -scene failed (exit %d): %s", code, stderr.String())
	}

	var doc shipResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if !doc.Waterline || doc.Length != 20 || doc.Sails != "furled" || doc.SceneFile != scenePath {
		t.Fatalf("unexpected result fields: %+v", doc)
	}
	if doc.Bounds.Min[1] >= -0.05 {
		t.Errorf("expected waterline-aligned hull bottom below Y=0, got %.4f", doc.Bounds.Min[1])
	}

	sceneRaw, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatalf("read scene yaml: %v", err)
	}
	parsed, err := sceneformat.ParseWith(sceneRaw, sceneformat.ParseOptions{File: scenePath})
	if err != nil {
		t.Fatalf("parse scene yaml: %v", err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("validate scene yaml: %v", err)
	}
}

func TestShipCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"ship", "-type", "galleon", "-palette", "pirate", "-sails", "full", "-seed", "99", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("kiln ship failed: %s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "generated ship galleon") {
			t.Fatalf("unexpected human output: %s", stdout.String())
		}
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("kiln ship outputs are not byte-for-byte deterministic")
	}
}

func TestShipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"ship", "-type", "galleon"}},
		{"bad ext", []string{"ship", "-type", "galleon", "-o", filepath.Join(dir, "out.obj")}},
		{"positional arg", []string{"ship", "extra", "-o", outPath}},
		{"bad type", []string{"ship", "-type", "submarine", "-o", outPath}},
		{"bad sails", []string{"ship", "-sails", "shredded", "-o", outPath}},
		{"bad palette", []string{"ship", "-palette", "neon", "-o", outPath}},
		{"non-positive length", []string{"ship", "-length", "-5", "-o", outPath}},
		{"unknown flag", []string{"ship", "-bogus", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
