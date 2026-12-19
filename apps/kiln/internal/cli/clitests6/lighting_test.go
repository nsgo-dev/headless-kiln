package clitests6

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestLightingListTextAndJSON(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "lighting", "-list")
	if code != clicore.ExitOK {
		t.Fatalf("lighting -list exit %d: %s", code, stderr)
	}
	for _, style := range []string{"three-point", "rembrandt", "product", "silhouette", "outdoor-sun", "cyber-dual"} {
		if !strings.Contains(stdout, style) {
			t.Errorf("lighting -list output missing %q:\n%s", style, stdout)
		}
	}

	code, stdout, stderr = clitest1.RunCapture(t, "lighting", "-list", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("lighting -list -json exit %d: %s", code, stderr)
	}
	var doc clicore.LightingListResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal lighting -list -json: %v\n%s", err, stdout)
	}
	if !doc.OK || doc.Command != "lighting" || len(doc.Styles) != 6 {
		t.Errorf("unexpected lighting list json: ok=%v cmd=%q count=%d", doc.OK, doc.Command, len(doc.Styles))
	}

	// Extra positional arg with -list is a usage error.
	code, _, _ = clitest1.RunCapture(t, "lighting", "-list", "extra.glb")
	if code != clicore.ExitUsage {
		t.Errorf("lighting -list with positional arg exited %d, want %d", code, clicore.ExitUsage)
	}
}

func TestLightingFromGLBAssetAndJSONReport(t *testing.T) {
	dir := t.TempDir()
	glbIn := filepath.Join("..", "..", "examples", "modelview", "assets", "goggles.glb")
	outPath := filepath.Join(dir, "goggles-three-point.scene.yaml")

	code, stdout, stderr := clitest1.RunCapture(t,
		"lighting", glbIn,
		"-style", "three-point",
		"-key-kelvin", "2700",
		"-fill-kelvin", "10000",
		"-rim-kelvin", "6500",
		"-contrast", "4.0",
		"-azimuth", "30",
		"-elevation", "5",
		"-intensity", "1.2",
		"-o", outPath,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("lighting glb exit %d: %s", code, stderr)
	}

	var res clicore.LightingApplyResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal lighting json: %v\n%s", err, stdout)
	}
	if !res.OK || res.Command != "lighting" || res.InputKind != "asset" || res.Output != outPath {
		t.Fatalf("unexpected lighting result: %+v", res)
	}
	if res.Report.Style != "three-point" || res.Report.ContrastRatio != 4.0 {
		t.Errorf("unexpected style/contrast: %+v", res.Report)
	}
	if res.Report.RecommendedEV100 <= 0 || !res.Report.Scene.Valid || res.Report.Scene.Cameras != 1 {
		t.Errorf("unexpected exposure or scene summary: %+v", res.Report)
	}
	if len(res.Report.Lights) != 3 {
		t.Fatalf("expected 3 lights, got %d", len(res.Report.Lights))
	}
	// Verify Kelvin-converted linear RGB colors: 2700K warm orange, 10000K cool blue, 6500K neutral white.
	keyRGB := res.Report.Lights[0].ColorLinear
	fillRGB := res.Report.Lights[1].ColorLinear
	rimRGB := res.Report.Lights[2].ColorLinear
	if !(keyRGB[0] > keyRGB[1] && keyRGB[1] > keyRGB[2]) {
		t.Errorf("2700K key linear RGB not warm orange: %v", keyRGB)
	}
	if !(fillRGB[2] > fillRGB[1] && fillRGB[1] > fillRGB[0]) {
		t.Errorf("10000K fill linear RGB not cool blue: %v", fillRGB)
	}
	if math.Abs(rimRGB[0]-rimRGB[2]) > 0.08 {
		t.Errorf("6500K rim linear RGB not neutral white: %v", rimRGB)
	}

	// Verify output YAML parses and passes sceneformat.Validate.
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	parsed, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatalf("parse output scene: %v", err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("validate output scene: %v", err)
	}
}

func TestLightingApplyToSceneYAMLPreservesContentAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	pelicanIn := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	outPath := filepath.Join(dir, "pelican-silhouette.scene.yaml")

	code, stdout, stderr := clitest1.RunCapture(t, "lighting", pelicanIn, "-style", "silhouette", "-contrast", "8.0", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("lighting pelican exit %d: %s", code, stderr)
	}
	var res clicore.LightingApplyResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal lighting json: %v\n%s", err, stdout)
	}
	if !res.OK || res.InputKind != "scene" || res.Report.Style != "silhouette" {
		t.Fatalf("unexpected result: %+v", res)
	}

	raw1, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sceneformat.Parse(raw1)
	if err != nil {
		t.Fatalf("parse output: %v", err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("validate output: %v", err)
	}
	ids := map[string]bool{}
	for _, o := range parsed.Layers[0].Objects {
		ids[o.ID] = true
	}
	for _, want := range []string{"cam", "ground", "bike", "pelican", "rig_rim_left", "rig_rim_right", "rig_fill_front"} {
		if !ids[want] {
			t.Errorf("output scene missing object %q", want)
		}
	}

	// Idempotent in-place re-application.
	code, _, stderr = clitest1.RunCapture(t, "lighting", outPath, "-style", "silhouette", "-contrast", "8.0", "-o", outPath)
	if code != clicore.ExitOK {
		t.Fatalf("re-apply lighting exit %d: %s", code, stderr)
	}
	raw2, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Errorf("in-place re-application was not byte-identical")
	}
}

func TestLightingStdoutAndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "minimal.scene.yaml")
	base := "version: 4\nname: Minimal\nlayers:\n  - name: main\n    objects:\n      - id: box\n        mesh: box\n"
	if err := os.WriteFile(inPath, []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}

	// Write YAML to stdout via -o -.
	code, stdout, stderr := clitest1.RunCapture(t, "lighting", inPath, "-style", "outdoor-sun", "-o", "-")
	if code != clicore.ExitOK {
		t.Fatalf("lighting -o - exit %d: %s", code, stderr)
	}
	parsed, err := sceneformat.Parse([]byte(stdout))
	if err != nil {
		t.Fatalf("parse stdout yaml: %v", err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("validate stdout yaml: %v", err)
	}

	// Usage errors.
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no args", []string{"lighting"}},
		{"unknown style", []string{"lighting", inPath, "-style", "neon-unicorn"}},
		{"low kelvin", []string{"lighting", inPath, "-key-kelvin", "500"}},
		{"negative contrast", []string{"lighting", inPath, "-contrast", "-2"}},
		{"negative intensity", []string{"lighting", inPath, "-intensity", "-1"}},
		{"stdout with json", []string{"lighting", inPath, "-o", "-", "-json"}},
		{"bad extension", []string{"lighting", filepath.Join(dir, "bad.txt")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage {
				t.Errorf("%s: exited %d, want %d", tc.name, code, clicore.ExitUsage)
			}
		})
	}
}
