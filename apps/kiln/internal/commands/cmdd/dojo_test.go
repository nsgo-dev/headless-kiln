package cmdd

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestDojoCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	for _, preset := range sceneobject.DojoTypes() {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"dojo",
				"-type", preset,
				"-season", "autumn",
				"-seed", "11",
				"-o", outPath,
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln dojo -type %s failed (exit %d): %s", preset, code, stderr.String())
			}

			var doc dojoResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "dojo" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Type != preset || doc.Season != "autumn" {
				t.Fatalf("unexpected type/season: got %s/%s", doc.Type, doc.Season)
			}
			if doc.Triangles == 0 || doc.Vertices == 0 || doc.Bytes == 0 {
				t.Fatalf("empty output stats: %+v", doc)
			}
			if !doc.HasUVs || !doc.HasTangents {
				t.Fatalf("%s: expected hasUVs=true and hasTangents=true", preset)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: expected Bounds.Min[1] == 0, got %.6f", preset, doc.Bounds.Min[1])
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read %s: %v", outPath, err)
			}
			if len(raw) != doc.Bytes || !bytes.Equal(raw[:4], []byte("glTF")) {
				t.Fatalf("invalid GLB file written for %s", preset)
			}
		})
	}
}

func TestDojoCLISceneExport(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "courtyard.glb")
	scenePath := filepath.Join(dir, "courtyard.scene.yaml")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"dojo",
		"-type", "dojo-courtyard",
		"-season", "night",
		"-scene", scenePath,
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln dojo -scene failed (exit %d): %s", code, stderr.String())
	}

	var doc dojoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if doc.SceneFile != scenePath {
		t.Fatalf("SceneFile = %q, want %q", doc.SceneFile, scenePath)
	}

	raw, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatalf("read %s: %v", scenePath, err)
	}
	sceneDoc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatalf("parse scene.yaml: %v", err)
	}
	if err := sceneformat.Validate(sceneDoc); err != nil {
		t.Fatalf("validate scene.yaml: %v", err)
	}
}

func TestDojoCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"dojo", "-type", "dojo-hall", "-season", "winter", "-seed", "99", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("kiln dojo failed: %s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "generated dojo-hall dojo asset") {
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
		t.Fatalf("kiln dojo outputs are not byte-for-byte deterministic")
	}
}

func TestDojoCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"dojo", "-type", "dojo-hall"}},
		{"bad ext", []string{"dojo", "-type", "dojo-hall", "-o", filepath.Join(dir, "out.obj")}},
		{"positional arg", []string{"dojo", "extra", "-o", outPath}},
		{"bad type", []string{"dojo", "-type", "pagoda-castle", "-o", outPath}},
		{"bad season", []string{"dojo", "-season", "summer", "-o", outPath}},
		{"non-positive width", []string{"dojo", "-width", "-1", "-o", outPath}},
		{"non-positive depth", []string{"dojo", "-depth", "0", "-o", outPath}},
		{"non-positive height", []string{"dojo", "-height", "-2", "-o", outPath}},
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
