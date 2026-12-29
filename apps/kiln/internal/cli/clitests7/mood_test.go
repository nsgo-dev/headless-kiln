package clitests7

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestMoodListTextAndJSON(t *testing.T) {
	code, stdout, stderr := clitest1.RunCapture(t, "mood", "-list")
	if code != clicore.ExitOK {
		t.Fatalf("mood -list exit %d: %s", code, stderr)
	}
	for _, preset := range []string{"dungeon", "forest", "desert", "cyberpunk", "snow", "sunset", "horror"} {
		if !strings.Contains(stdout, preset) {
			t.Errorf("mood -list output missing %q:\n%s", preset, stdout)
		}
	}

	code, stdout, stderr = clitest1.RunCapture(t, "mood", "-list", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mood -list -json exit %d: %s", code, stderr)
	}
	var doc clicore.MoodListResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal mood -list -json: %v\n%s", err, stdout)
	}
	if !doc.OK || doc.Command != "mood" || len(doc.Presets) < 7 {
		t.Errorf("unexpected mood list json: ok=%v cmd=%q count=%d", doc.OK, doc.Command, len(doc.Presets))
	}

	// Extra positional arg with -list is a usage error.
	code, _, _ = clitest1.RunCapture(t, "mood", "-list", "extra.scene.yaml")
	if code != clicore.ExitUsage {
		t.Errorf("mood -list with positional arg exited %d, want %d", code, clicore.ExitUsage)
	}
}

func TestMoodApplyToExampleScenes(t *testing.T) {
	dir := clitest1.CopyExample(t, "pelican")
	pelicanIn := filepath.Join(dir, "pelican.scene.yaml")
	outPath := filepath.Join(dir, "pelican-cyberpunk.scene.yaml")

	code, stdout, stderr := clitest1.RunCapture(t, "mood", pelicanIn, "-preset", "cyberpunk", "-intensity", "1.25", "-fog", "0.8", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("mood pelican exit %d: %s", code, stderr)
	}
	var res clicore.MoodApplyResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal mood json: %v\n%s", err, stdout)
	}
	if !res.OK || res.Report.Preset != "cyberpunk" || res.Output != outPath {
		t.Fatalf("unexpected mood result: %+v", res)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	parsed, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatalf("parse output scene: %v", err)
	}
	if parsed.Name != "Pelican on a bicycle" {
		t.Errorf("scene name = %q, want Pelican on a bicycle", parsed.Name)
	}
	if parsed.Environment == nil || parsed.Environment.Fog == nil || parsed.Environment.Fog.Mode != sceneformat.FogExp2 {
		t.Errorf("expected cyberpunk exp2 fog, got %+v", parsed.Environment)
	}

	// Verify pelican bike and ground objects are preserved.
	ids := map[string]bool{}
	for _, obj := range parsed.Layers[0].Objects {
		ids[obj.ID] = true
	}
	for _, want := range []string{"cam", "ground", "bike", "pelican", "mood_key", "mood_fill", "mood_rim"} {
		if !ids[want] {
			t.Errorf("output scene missing object %q", want)
		}
	}

	// Verify Deathwing practical point lights survive mood application.
	dwDir := clitest1.CopyExample(t, "deathwing")
	deathwingIn := filepath.Join(dwDir, "deathwing.scene.yaml")
	dwOut := filepath.Join(dwDir, "deathwing-horror.scene.yaml")
	code, _, stderr = clitest1.RunCapture(t, "mood", deathwingIn, "-preset", "horror", "-o", dwOut)
	if code != clicore.ExitOK {
		t.Fatalf("mood deathwing exit %d: %s", code, stderr)
	}
	dwRaw, err := os.ReadFile(dwOut)
	if err != nil {
		t.Fatal(err)
	}
	dwDoc, err := sceneformat.Parse(dwRaw)
	if err != nil {
		t.Fatal(err)
	}
	dwIDs := map[string]bool{}
	for _, obj := range dwDoc.Layers[0].Objects {
		dwIDs[obj.ID] = true
	}
	for _, want := range []string{"cam", "dragon_rig", "light_chest_fire", "light_mouth_fire", "mood_key", "mood_fill", "mood_rim"} {
		if !dwIDs[want] {
			t.Errorf("deathwing mood scene missing %q", want)
		}
	}
}

func TestMoodStdoutAndInPlace(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "level.scene.yaml")
	base := "version: 4\nname: Minimal\nlayers:\n  - name: main\n    objects:\n      - id: box\n        mesh: box\n"
	if err := os.WriteFile(inPath, []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}

	// Write YAML to stdout via -o -.
	code, stdout, stderr := clitest1.RunCapture(t, "mood", inPath, "-preset", "sunset", "-o", "-")
	if code != clicore.ExitOK {
		t.Fatalf("mood -o - exit %d: %s", code, stderr)
	}
	doc, err := sceneformat.Parse([]byte(stdout))
	if err != nil {
		t.Fatalf("parse stdout yaml: %v", err)
	}
	if doc.Environment == nil || doc.Environment.Sky == nil || doc.Environment.Sky.Horizon != "#f28c4b" {
		t.Errorf("unexpected sunset sky in stdout: %+v", doc.Environment)
	}

	// Atomic in-place rewrite (-o same as input).
	code, _, stderr = clitest1.RunCapture(t, "mood", inPath, "-preset", "snow", "-o", inPath)
	if code != clicore.ExitOK {
		t.Fatalf("mood in-place exit %d: %s", code, stderr)
	}
	updated, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatal(err)
	}
	inPlaceDoc, err := sceneformat.Parse(updated)
	if err != nil {
		t.Fatalf("parse in-place yaml: %v", err)
	}
	if inPlaceDoc.Environment == nil || inPlaceDoc.Environment.Sky.Horizon != "#dce8f2" {
		t.Errorf("expected snow sky after in-place rewrite, got %+v", inPlaceDoc.Environment)
	}
}

func TestMoodUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "level.scene.yaml")
	if err := os.WriteFile(inPath, []byte("version: 4\nname: Minimal\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"mood"}},
		{"missing preset", []string{"mood", inPath}},
		{"invalid preset", []string{"mood", inPath, "-preset", "underwater"}},
		{"negative intensity", []string{"mood", inPath, "-preset", "dungeon", "-intensity", "-1"}},
		{"negative fog", []string{"mood", inPath, "-preset", "dungeon", "-fog", "-0.5"}},
		{"stdout with json", []string{"mood", inPath, "-preset", "dungeon", "-o", "-", "-json"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage {
				t.Errorf("%s: exit %d, want %d", tc.name, code, clicore.ExitUsage)
			}
		})
	}
}
