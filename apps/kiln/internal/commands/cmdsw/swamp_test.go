package cmdsw

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestSwampCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	for _, preset := range scenetemple.SwampTypes() {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"swamp",
				"-type", preset,
				"-mood", "biolum",
				"-moss", "0.8",
				"-seed", "11",
				"-o", outPath,
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln swamp -type %s failed (exit %d): %s", preset, code, stderr.String())
			}

			var doc swampResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("decode json: %v\nraw: %s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "swamp" {
				t.Fatalf("unexpected envelope: %+v", doc)
			}
			if doc.Type != preset || doc.Mood != "biolum" {
				t.Fatalf("unexpected type/mood: got %s/%s", doc.Type, doc.Mood)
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

func TestSwampCLISceneExport(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bayou.glb")
	scenePath := filepath.Join(dir, "bayou.scene.yaml")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"swamp",
		"-type", "bayou-diorama",
		"-mood", "misty",
		"-moss", "0.75",
		"-scene", scenePath,
		"-seed", "7",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln swamp -scene failed (exit %d): %s", code, stderr.String())
	}

	var doc swampResult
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

func TestSwampCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"swamp", "-type", "stilt-shack", "-mood", "murky", "-moss", "0.6", "-seed", "99", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("kiln swamp failed: %s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "generated stilt-shack swamp prop") {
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
		t.Fatalf("kiln swamp outputs are not byte-for-byte deterministic")
	}
}

func TestSwampCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"swamp", "-type", "cypress-tree"}},
		{"bad ext", []string{"swamp", "-type", "cypress-tree", "-o", filepath.Join(dir, "out.obj")}},
		{"positional arg", []string{"swamp", "extra", "-o", outPath}},
		{"bad type", []string{"swamp", "-type", "desert-dune", "-o", outPath}},
		{"bad mood", []string{"swamp", "-mood", "neon", "-o", outPath}},
		{"bad moss", []string{"swamp", "-moss", "1.5", "-o", outPath}},
		{"non-positive width", []string{"swamp", "-width", "-1", "-o", outPath}},
		{"non-positive depth", []string{"swamp", "-depth", "0", "-o", outPath}},
		{"non-positive height", []string{"swamp", "-height", "-2", "-o", outPath}},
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
