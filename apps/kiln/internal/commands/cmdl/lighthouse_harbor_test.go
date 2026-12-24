package cmdl

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestHarborCLIAllPresetsAndScene(t *testing.T) {
	dir := t.TempDir()
	styles := sceneprop.HarborStyles()

	for i, preset := range hrbrTypeNames {
		style := styles[i%len(styles)]
		t.Run(preset, func(t *testing.T) {
			outGLB := filepath.Join(dir, preset+".glb")
			outScene := filepath.Join(dir, preset+".scene.yaml")
			var stdout, stderr bytes.Buffer
			code := Run([]string{
				"lighthouse",
				"-type", preset,
				"-finish", style,
				"-seed", "7",
				"-scene", outScene,
				"-o", outGLB,
				"-json",
			}, strings.NewReader(""), &stdout, &stderr)
			if code != ExitOK {
				t.Fatalf("kiln lighthouse %s/%s failed (exit %d): %s", preset, style, code, stderr.String())
			}

			var doc hrbrResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("decode json (%s): %v\nraw: %s", preset, err, stdout.String())
			}
			if !doc.OK || doc.Command != "lighthouse" || doc.Type != hrbrTypes[preset] || doc.Style != style {
				t.Fatalf("unexpected envelope for %s: %+v", preset, doc)
			}
			if doc.SceneFile != outScene || doc.Vertices <= 0 || doc.Triangles <= 0 || !doc.HasUVs || !doc.HasTangents {
				t.Fatalf("incomplete geometry stats for %s: %+v", preset, doc)
			}
			if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: expected Bounds.Min[1] == 0, got %.6f", preset, doc.Bounds.Min[1])
			}

			rawGLB, err := os.ReadFile(outGLB)
			if err != nil {
				t.Fatalf("read %s: %v", outGLB, err)
			}
			if len(rawGLB) != doc.Bytes || !bytes.Equal(rawGLB[:4], []byte("glTF")) {
				t.Fatalf("invalid GLB file for %s", preset)
			}

			sceneBytes, err := os.ReadFile(outScene)
			if err != nil {
				t.Fatalf("read %s: %v", outScene, err)
			}
			parsed, err := sceneformat.Parse(sceneBytes)
			if err != nil {
				t.Fatalf("parse scene %s: %v", outScene, err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("validate scene %s: %v", outScene, err)
			}
		})
	}
}

func TestHarborCLIDeterminism(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "a.glb")
	out2 := filepath.Join(dir, "b.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"lighthouse", "-type", "lighthouse-tower", "-finish", "storm-beacon", "-seed", "29", "-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("kiln lighthouse failed: %s", stderr.String())
		}
		if !strings.Contains(stdout.String(), "generated lighthouse-tower lighthouse asset") {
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
		t.Fatalf("kiln lighthouse harbor-type outputs are not byte-for-byte deterministic")
	}
}

func TestHarborCLIInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	outGLB := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"lighthouse", "-type", "lighthouse-tower"}},
		{"bad ext", []string{"lighthouse", "-type", "lighthouse-tower", "-o", filepath.Join(dir, "out.obj")}},
		{"positional arg", []string{"lighthouse", "-type", "lighthouse-tower", "extra", "-o", outGLB}},
		{"bad type", []string{"lighthouse", "-type", "aircraft-carrier", "-o", outGLB}},
		{"bad style", []string{"lighthouse", "-type", "lighthouse-tower", "-finish", "neon", "-o", outGLB}},
		{"lighthouse style on harbor type", []string{"lighthouse", "-type", "sea-wall", "-finish", "maine-striped", "-o", outGLB}},
		{"harbor style on lighthouse type", []string{"lighthouse", "-type", "beacon-tower", "-finish", "nordic-stone", "-o", outGLB}},
		{"negative width", []string{"lighthouse", "-type", "lighthouse-tower", "-width", "-1", "-o", outGLB}},
		{"zero depth override", []string{"lighthouse", "-type", "lighthouse-tower", "-depth", "0", "-o", outGLB}},
		{"zero height override", []string{"lighthouse", "-type", "lighthouse-tower", "-height", "0", "-o", outGLB}},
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
